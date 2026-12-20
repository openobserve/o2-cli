package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

func newTemplateCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "template",
		Short: "Manage OpenObserve alert templates",
		Long:  `Create, update, delete, and query OpenObserve alert templates.`,
		Example: `  o2 template list                      # List all templates
  o2 template create -f template.yaml   # Create from file
  o2 template get my-template           # Get specific template
  o2 template delete my-template        # Delete template`,
	}

	cmd.AddCommand(newTemplateListCmd())
	cmd.AddCommand(newTemplateCreateCmd())
	cmd.AddCommand(newTemplateGetCmd())
	cmd.AddCommand(newTemplateUpdateCmd())
	cmd.AddCommand(newTemplateDeleteCmd())

	return cmd
}

func newTemplateListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List alert templates",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTemplateList()
		},
	}
}

func runTemplateList() error {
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

	templates, err := client.ListAlertTemplates(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list templates: %v", err))
	}

	items := make([]output.TemplateItem, len(templates))
	for i, t := range templates {
		items[i] = output.TemplateItem{
			Name:   t.Name,
			IsBody: t.Body != "",
		}
	}

	if len(items) == 0 {
		output.PrintWarning("No alert templates found")
		return nil
	}

	return output.PrintTemplates(items, outputFormat)
}

func newTemplateCreateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new alert template",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runTemplateCreate(file)
			}
			return runTemplateCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "template file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runTemplateCreateRaw(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawJSON, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
	}

	var meta struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(rawJSON, &meta)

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

	if err := client.CreateTemplateRaw(ctx, org, rawJSON); err != nil {
		return fail(err, fmt.Sprintf("Failed to create template: %v", err))
	}

	name := meta.Name
	if name == "" {
		name = file
	}
	output.PrintSuccess(fmt.Sprintf("Template '%s' created successfully", name))
	return nil
}

func runTemplateCreate(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	// Parse template file
	templateData, err := parseTemplateFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse template file: %v", err))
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

	_, err = client.CreateAlertTemplate(ctx, org, templateData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create template: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Template '%s' created successfully", templateData.Spec.Name))
	return nil
}

func newTemplateGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <template-name>",
		Short: "Get a template by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			templateName := args[0]
			return runTemplateGet(templateName)
		},
	}
}

func runTemplateGet(templateName string) error {
	if outputFormat == "crd" {
		return runGetCRD("template", templateName, "", "")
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

	template, err := client.GetAlertTemplateByName(ctx, org, templateName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get template: %v", err))
	}

	// Convert to output format
	item := output.TemplateItem{
		Name:   template.Name,
		IsBody: template.Body != "",
	}

	// Print as single item array for consistent output
	items := []output.TemplateItem{item}
	return output.PrintTemplates(items, outputFormat)
}

func newTemplateUpdateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "update [template-name]",
		Short: "Update a template (name is optional if in file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			// Template name can be in args OR extracted from file
			var templateName string
			if len(args) > 0 {
				templateName = args[0]
			}

			return pick(crd, func() error { return runTemplateUpdate(templateName, file) }, func() error { return runTemplateUpdateRaw(templateName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "template")

	return cmd
}

func runTemplateUpdate(templateName, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	templateData, err := parseTemplateFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse template file: %v", err))
	}

	// If template name not provided in args, extract from file
	if templateName == "" {
		templateName = templateData.Spec.Name
		if templateName == "" {
			return fmt.Errorf("template name not found in file and not provided as argument")
		}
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

	// Templates are organization-specific, just update in the current org
	err = client.UpdateAlertTemplate(ctx, org, templateName, templateData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to update template: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Template '%s' updated successfully", templateName))
	return nil
}

func newTemplateDeleteCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "delete [template-name]",
		Short: "Delete a template (by name or from file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// Template name can be provided as arg OR extracted from file
			var templateName string
			if len(args) > 0 {
				templateName = args[0]
			} else if file != "" {
				// Extract name from file
				templateData, err := parseTemplateFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse template file: %w", err)
				}
				templateName = templateData.Spec.Name
			} else {
				return fmt.Errorf("either template name or --file must be provided")
			}

			return runTemplateDelete(templateName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract template name from file")

	return cmd
}

func runTemplateDelete(templateName string) error {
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

	err = client.DeleteAlertTemplate(ctx, org, templateName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete template: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Template '%s' deleted successfully", templateName))
	return nil
}

// parseTemplateFile parses a template YAML file
// Supports both simple CLI format and full Kubernetes resource format
func parseTemplateFile(file string) (*o2types.OpenObserveAlertTemplate, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Try parsing as simple format first
	var simpleTemplate struct {
		Name   string `yaml:"name"`
		Type   string `yaml:"type"`
		Body   string `yaml:"body"`
		Title  string `yaml:"title"`
		IsBody bool   `yaml:"isBody"`
	}

	if err := yaml.Unmarshal(data, &simpleTemplate); err == nil && simpleTemplate.Name != "" {
		// Simple format detected
		template := &o2types.OpenObserveAlertTemplate{}
		template.Spec.Name = simpleTemplate.Name
		template.Spec.Type = simpleTemplate.Type
		if simpleTemplate.IsBody {
			template.Spec.Body = simpleTemplate.Body
		}
		if simpleTemplate.Title != "" {
			template.Spec.Title = simpleTemplate.Title
		}
		return template, nil
	}

	// Try full Kubernetes resource format
	var template o2types.OpenObserveAlertTemplate
	// The API types carry JSON tags only, so yaml.v3 would drop camelCase fields such as isDefault.
	if err := k8syaml.Unmarshal(data, &template); err != nil {
		return nil, fmt.Errorf("failed to parse YAML (tried both simple and K8s formats): %w", err)
	}

	return &template, nil
}
