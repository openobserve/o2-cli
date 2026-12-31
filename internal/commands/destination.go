package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

func newDestinationCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "destination",
		Aliases: []string{"dest"},
		Short:   "Manage OpenObserve destinations",
		Long: `Create, update, delete, and query OpenObserve destinations.

create and update do not resolve a Destination's headersFrom and refuse a file,
CRD YAML or raw API JSON, that has it in any spelling, or that mentions it and
has a document that does not parse; convert it to a Destination CRD with its
Secret documents, and 'o2 apply -f FILE --crd' resolves it.`,
		Example: `  o2 destination list                      # List all destinations
  o2 dest create -f destination.yaml       # Create from file
  o2 dest get my-destination               # Get specific destination
  o2 dest delete my-destination            # Delete destination`,
	}

	cmd.AddCommand(newDestinationListCmd())
	cmd.AddCommand(newDestinationCreateCmd())
	cmd.AddCommand(newDestinationGetCmd())
	cmd.AddCommand(newDestinationUpdateCmd())
	cmd.AddCommand(newDestinationDeleteCmd())

	return cmd
}

func newDestinationListCmd() *cobra.Command {
	var destType string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List destinations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDestinationList(destType)
		},
	}

	cmd.Flags().StringVar(&destType, "type", "", "filter by type (http|email|sns)")

	return cmd
}

func runDestinationList(filterType string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	// Resolve organization (use override if provided, otherwise use profile org)
	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	destinations, err := client.ListDestinationsWithContext(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list destinations: %v", err))
	}

	items := make([]output.DestinationItem, 0)
	for _, d := range destinations {
		if filterType != "" && d.Type != filterType {
			continue
		}

		category := "alert"
		if d.DestinationTypeName != "" {
			category = "pipeline"
		}

		items = append(items, output.DestinationItem{
			Name:     d.Name,
			Type:     d.Type,
			Category: category,
			Template: d.Template,
		})
	}

	if len(items) == 0 {
		output.PrintWarning("No destinations found")
		return nil
	}

	return output.PrintDestinations(items, outputFormat)
}

func newDestinationCreateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new destination",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runDestinationCreate(file)
			}
			return runDestinationCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "destination file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runDestinationCreateRaw(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawJSON, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
	}
	if err := writeHeadersFromJSONError(file, rawJSON); err != nil {
		return err
	}

	var meta struct {
		Name  string `json:"name"`
		OrgID string `json:"org_id"`
	}
	_ = json.Unmarshal(rawJSON, &meta)

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if meta.OrgID != "" {
		orgName = meta.OrgID
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	if err := client.CreateDestinationRaw(ctx, org, rawJSON); err != nil {
		return fail(err, fmt.Sprintf("Failed to create destination: %v", err))
	}

	name := meta.Name
	if name == "" {
		name = file
	}
	output.PrintSuccess(fmt.Sprintf("Destination '%s' created successfully", name))
	return nil
}

func runDestinationCreate(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	destData, err := parseDestinationFileForWrite(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse destination file: %v", err))
	}
	if path := placeholderPath(destData.Spec); path != "" {
		return fmt.Errorf("spec.%s still holds %s from an export; put the real value in the file", path, openobserve.SecretPlaceholder)
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	orgName := prof.Organization
	if destData.Spec.Org != "" {
		orgName = destData.Spec.Org
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	err = client.CreateDestination(ctx, org, destData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create destination: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Destination '%s' created successfully", destData.Spec.Name))
	return nil
}

func newDestinationGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <destination-name>",
		Short: "Get a destination by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			destName := args[0]
			return runDestinationGet(destName)
		},
	}
}

func runDestinationGet(destName string) error {
	if outputFormat == "crd" {
		return runGetCRD("destination", destName, "", "")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgName := prof.Organization
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	dest, err := client.GetDestinationByName(ctx, org, destName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get destination: %v", err))
	}

	category := "alert"
	if dest.DestinationTypeName != "" {
		category = "pipeline"
	}

	item := output.DestinationItem{
		Name:     dest.Name,
		Type:     dest.Type,
		Category: category,
		Template: dest.Template,
	}

	items := []output.DestinationItem{item}
	return output.PrintDestinations(items, outputFormat)
}

func newDestinationUpdateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "update [destination-name]",
		Short: "Update a destination (name optional if in file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var destName string
			if len(args) > 0 {
				destName = args[0]
			}

			return pick(crd, func() error { return runDestinationUpdate(destName, file) }, func() error { return runDestinationUpdateRaw(destName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "destination")

	return cmd
}

func runDestinationUpdate(destName, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	destData, err := parseDestinationFileForWrite(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse destination file: %v", err))
	}

	if destName == "" {
		destName = destData.Spec.Name
		if destName == "" {
			return fmt.Errorf("destination name not found in file and not provided as argument")
		}
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	targetOrgName := prof.Organization
	if destData.Spec.Org != "" {
		targetOrgName = destData.Spec.Org
	}
	if orgOverride != "" {
		targetOrgName = orgOverride
	}
	targetOrg, err := resolveOrg(ctx, client, targetOrgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve target organization: %v", err))
	}

	// Only the target organization is searched: a match elsewhere must never be deleted or moved by an update.
	existingDest, err := client.GetDestinationByName(ctx, targetOrg, destName)
	if err != nil {
		return fail(err, fmt.Sprintf("Destination '%s' not found in organization '%s': %v", destName, targetOrgName, err))
	}
	if existingDest == nil {
		return fail(fmt.Errorf("destination not found"), fmt.Sprintf("Destination '%s' not found in organization '%s'", destName, targetOrgName))
	}
	server := o2types.OpenObserveDestinationSpec{URL: existingDest.URL, Headers: existingDest.Headers, Metadata: existingDest.Metadata,
		SkipTLSVerify: existingDest.SkipTLSVerify, SNSTopicArn: existingDest.SNSTopicArn, AWSRegion: existingDest.AWSRegion}
	if err := openobserve.KeepDestinationSecrets(&destData.Spec, server); err != nil {
		return err
	}
	if path := placeholderPath(destData.Spec); path != "" {
		return fmt.Errorf("spec.%s still holds %s from an export; put the real value in the file", path, openobserve.SecretPlaceholder)
	}

	err = client.UpdateDestination(ctx, targetOrg, destName, destData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to update destination: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Destination '%s' updated successfully", destName))
	return nil
}

func newDestinationDeleteCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "delete [destination-name]",
		Short: "Delete a destination (by name or from file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := destinationDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runDestinationDelete(target)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract destination name and organization from file")

	return cmd
}

func runDestinationDelete(target deleteTarget) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	org, err := resolveOrg(ctx, client, target.orgName(prof))
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}
	destName := target.name

	err = client.DeleteDestination(ctx, org, destName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete destination: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Destination '%s' deleted successfully", destName))
	return nil
}

// parseDestinationFile parses a destination YAML file
// Supports both simple CLI format and full Kubernetes resource format
func parseDestinationFile(file string) (*o2types.OpenObserveDestination, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	return parseDestinationData(file, data)
}

// parseDestinationFileForWrite is parseDestinationFile for create and update, which refuse headersFrom in any spelling, since
// only apply and diff resolve it; the file is read once
func parseDestinationFileForWrite(file string) (*o2types.OpenObserveDestination, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	if err := writeHeadersFromError(file, data); err != nil {
		return nil, err
	}
	return parseDestinationData(file, data)
}

// parseDestinationData parses the destination file data read from file
func parseDestinationData(file string, data []byte) (*o2types.OpenObserveDestination, error) {
	// Try parsing as simple format first
	var simpleDestination struct {
		Name                string            `yaml:"name"`
		Type                string            `yaml:"type"`
		DestinationTypeName string            `yaml:"destinationTypeName"`
		URL                 string            `yaml:"url"`
		Method              string            `yaml:"method"`
		Headers             map[string]string `yaml:"headers"`
		Template            string            `yaml:"template"`
		Emails              []string          `yaml:"emails"`
		SkipTLSVerify       bool              `yaml:"skipTlsVerify"`
	}

	if err := yaml.Unmarshal(data, &simpleDestination); err == nil && simpleDestination.Name != "" {
		// Simple format detected
		destination := &o2types.OpenObserveDestination{}
		destination.Spec.Name = simpleDestination.Name
		destination.Spec.Type = simpleDestination.Type
		destination.Spec.DestinationTypeName = simpleDestination.DestinationTypeName
		destination.Spec.URL = simpleDestination.URL
		destination.Spec.Method = simpleDestination.Method
		destination.Spec.Headers = simpleDestination.Headers
		destination.Spec.Template = simpleDestination.Template
		destination.Spec.Emails = simpleDestination.Emails
		destination.Spec.SkipTLSVerify = simpleDestination.SkipTLSVerify
		return destination, nil
	}

	// Try full Kubernetes resource format
	var destination o2types.OpenObserveDestination
	// The API types carry JSON tags only, so yaml.v3 would drop camelCase fields such as skipTlsVerify.
	if err := k8syaml.Unmarshal(data, &destination); err != nil {
		return nil, fmt.Errorf("failed to parse YAML (tried both simple and K8s formats): %w", yamlKubernetesFileError(file, data, err))
	}

	return &destination, nil
}
