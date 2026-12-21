package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/cobra"
)

// newOrganizationCmd creates the organization command
func newOrganizationCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "organization",
		Aliases: []string{"organizations", "org", "orgs"},
		Short:   "Manage OpenObserve organizations",
		Long:    `Manage organizations - list, create, and get summary.`,
		Example: `  o2 organization list
  o2 organization create myorg --identifier myorg
  o2 organization get myorg --summary`,
	}

	cmd.AddCommand(newOrganizationListCmd())
	cmd.AddCommand(newOrganizationCreateCmd())
	cmd.AddCommand(newOrganizationGetCmd())

	return cmd
}

func newOrganizationListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all organizations",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runOrganizationList()
		},
	}
}

func newOrganizationCreateCmd() *cobra.Command {
	var identifier string

	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a new organization",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := args[0]
			if identifier == "" {
				identifier = name
			}
			return runOrganizationCreate(name, identifier)
		},
	}

	cmd.Flags().StringVar(&identifier, "identifier", "", "organization identifier (defaults to name)")

	return cmd
}

func newOrganizationGetCmd() *cobra.Command {
	var showSummary bool

	cmd := &cobra.Command{
		Use:   "get <org-name>",
		Short: "Get organization details or summary",
		Long:  longOrganizationGet,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			orgName := args[0]
			if showSummary {
				return runOrganizationSummary(orgName)
			}
			return runOrganizationGet(orgName)
		},
	}

	cmd.Flags().BoolVar(&showSummary, "summary", false, "show organization summary statistics")

	return cmd
}

func runOrganizationList() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgsResp, err := client.ListOrganizations(ctx)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list organizations: %v", err))
	}

	items := make([]output.OrganizationItem, 0)
	if orgsResp != nil && orgsResp.Data != nil {
		for _, org := range orgsResp.Data {
			items = append(items, output.OrganizationItem{
				ID:          int64(org.ID),
				Identifier:  org.Identifier,
				Name:        org.Name,
				Type:        org.Type,
				UserEmail:   org.UserEmail,
				IngestToken: "", // Not in Organization struct
			})
		}
	}

	if len(items) == 0 {
		output.PrintWarning("No organizations found")
		return nil
	}

	return output.PrintOrganizations(items, outputFormat)
}

func runOrganizationCreate(name, identifier string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	org, err := client.CreateOrganization(ctx, name, identifier)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create organization: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Organization '%s' created successfully (identifier: %s)", org.Name, org.Identifier))
	return nil
}

func runOrganizationGet(orgName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	orgsResp, err := client.ListOrganizations(ctx)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list organizations: %v", err))
	}

	// Find the organization
	for _, org := range orgsResp.Data {
		if org.Name == orgName || org.Identifier == orgName {
			item := output.OrganizationItem{
				ID:         int64(org.ID),
				Identifier: org.Identifier,
				Name:       org.Name,
				Type:       org.Type,
				UserEmail:  org.UserEmail,
			}
			return output.PrintOrganizations([]output.OrganizationItem{item}, outputFormat)
		}
	}

	return fail(fmt.Errorf("organization not found"), fmt.Sprintf("Organization '%s' not found", orgName))
}

func runOrganizationSummary(orgName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	// Resolve org name to identifier
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	summary, err := client.GetOrganizationSummary(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get organization summary: %v", err))
	}

	printed, err := output.PrintObject(summary, outputFormat)
	if printed || err != nil {
		return err
	}
	w := output.Stdout
	fmt.Fprintf(w, "\nOrganization Summary: %s\n", org)
	fmt.Fprintf(w, "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")
	fmt.Fprintf(w, "Streams:    %d (records: %d, storage: %.2f MB, compressed: %.2f MB)\n", summary.Streams.NumStreams,
		summary.Streams.TotalRecords, summary.Streams.TotalStorageSize, summary.Streams.TotalCompressedSize)
	fmt.Fprintf(w, "Functions:  %d\n", summary.TotalFunctions)
	fmt.Fprintf(w, "Dashboards: %d\n", summary.TotalDashboards)
	fmt.Fprintf(w, "Alerts:     %d realtime, %d scheduled (failed: %d)\n", summary.Alerts.NumRealtime,
		summary.Alerts.NumScheduled, summary.Alerts.TriggerStatus.Failed)
	fmt.Fprintf(w, "Pipelines:  %d realtime, %d scheduled (failed: %d)\n", summary.Pipelines.NumRealtime,
		summary.Pipelines.NumScheduled, summary.Pipelines.TriggerStatus.Failed)
	fmt.Fprintf(w, "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\n")

	return nil
}
