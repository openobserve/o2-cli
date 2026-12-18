package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
	"k8s.io/apimachinery/pkg/runtime"
)

func newPipelineCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pipeline",
		Short: "Manage OpenObserve pipelines",
		Long: `Create, update, delete, and manage OpenObserve data pipelines.

Examples:
  o2 pipeline list                    # List all pipelines
  o2 pipeline create -f pipeline.yaml # Create from file
  o2 pipeline pause my-pipeline       # Pause pipeline
  o2 pipeline resume my-pipeline      # Resume pipeline
  o2 pipeline delete my-pipeline      # Delete pipeline`,
	}

	cmd.AddCommand(newPipelineListCmd())
	cmd.AddCommand(newPipelineCreateCmd())
	cmd.AddCommand(newPipelineGetCmd())
	cmd.AddCommand(newPipelineUpdateCmd())
	cmd.AddCommand(newPipelineDeleteCmd())
	cmd.AddCommand(newPipelinePauseCmd())
	cmd.AddCommand(newPipelineResumeCmd())

	return cmd
}

func newPipelineListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List pipelines",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipelineList()
		},
	}
}

func runPipelineList() error {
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

	pipelinesResp, err := client.ListPipelines(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines: %v", err))
	}

	items := make([]output.PipelineItem, 0)
	if pipelinesResp != nil && pipelinesResp.List != nil {
		for _, p := range pipelinesResp.List {
			items = append(items, output.PipelineItem{
				Name:        p.Name,
				Description: p.Description,
				StreamType:  "", // PipelineListItem doesn't have this field
				Enabled:     p.Enabled,
			})
		}
	}

	if len(items) == 0 {
		output.PrintWarning("No pipelines found")
		return nil
	}

	return output.PrintPipelines(items, outputFormat)
}

func newPipelineCreateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new pipeline",
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runPipelineCreate(file)
			}
			return runPipelineCreateRaw(file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "pipeline file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runPipelineCreateRaw(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawJSON, err := os.ReadFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read file: %v", err))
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

	if err := client.CreatePipelineRaw(ctx, org, rawJSON); err != nil {
		return fail(err, fmt.Sprintf("Failed to create pipeline: %v", err))
	}

	name := meta.Name
	if name == "" {
		name = file
	}
	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' created successfully", name))
	return nil
}

func runPipelineCreate(file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	pipelineData, err := parsePipelineFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse pipeline file: %v", err))
	}

	// Set defaults for missing fields (Kubernetes sets these via kubebuilder)
	if pipelineData.Spec.Source.StreamType == "" {
		pipelineData.Spec.Source.StreamType = "logs"
	}
	if pipelineData.Spec.Source.SourceType == "" {
		pipelineData.Spec.Source.SourceType = "realtime"
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	orgName := prof.Organization
	if pipelineData.Spec.Org != "" {
		orgName = pipelineData.Spec.Org
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	_, err = client.CreatePipeline(ctx, org, pipelineData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create pipeline: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' created successfully", pipelineData.Spec.Name))
	return nil
}

func newPipelineGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <pipeline-name>",
		Short: "Get a pipeline by name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			pipelineName := args[0]
			return runPipelineGet(pipelineName)
		},
	}
}

func runPipelineGet(pipelineName string) error {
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

	// List pipelines and find by name
	pipelinesResp, err := client.ListPipelines(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines: %v", err))
	}

	var foundPipeline *openobserve.PipelineListItem
	if pipelinesResp != nil && pipelinesResp.List != nil {
		for _, p := range pipelinesResp.List {
			if strings.EqualFold(p.Name, pipelineName) {
				foundPipeline = &p
				break
			}
		}
	}

	if foundPipeline == nil {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf("Pipeline '%s' not found", pipelineName))
	}

	item := output.PipelineItem{
		Name:        foundPipeline.Name,
		Description: foundPipeline.Description,
		StreamType:  "",
		Enabled:     foundPipeline.Enabled,
	}

	items := []output.PipelineItem{item}
	return output.PrintPipelines(items, outputFormat)
}

func newPipelineUpdateCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "update [pipeline-name]",
		Short: "Update a pipeline (name optional if in file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var pipelineName string
			if len(args) > 0 {
				pipelineName = args[0]
			}

			return runPipelineUpdate(pipelineName, file)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "pipeline YAML file (required)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runPipelineUpdate(pipelineName, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	pipelineData, err := parsePipelineFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse pipeline file: %v", err))
	}

	if pipelineName == "" {
		pipelineName = pipelineData.Spec.Name
		if pipelineName == "" {
			return fmt.Errorf("pipeline name not found in file and not provided as argument")
		}
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	targetOrgName := prof.Organization
	if pipelineData.Spec.Org != "" {
		targetOrgName = pipelineData.Spec.Org
	}
	if orgOverride != "" {
		targetOrgName = orgOverride
	}
	targetOrg, err := resolveOrg(ctx, client, targetOrgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve target organization: %v", err))
	}

	// Get list of all organizations to search for the pipeline
	orgsResp, err := client.ListOrganizations(ctx)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get organizations: %v", err))
	}

	// Search for the pipeline across all orgs
	var existing *openobserve.PipelineListItem
	var currentOrg string
	var currentOrgName string

	for _, org := range orgsResp.Data {
		orgID, err := resolveOrg(ctx, client, org.Identifier)
		if err != nil {
			continue
		}

		// List pipelines in this org
		pipelinesResp, err := client.ListPipelines(ctx, orgID)
		if err != nil {
			continue
		}

		if pipelinesResp != nil && pipelinesResp.List != nil {
			for _, p := range pipelinesResp.List {
				if strings.EqualFold(p.Name, pipelineName) {
					existing = &p
					currentOrg = orgID
					currentOrgName = org.Name
					break
				}
			}
		}
		if existing != nil {
			break
		}
	}

	if existing == nil {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf("Pipeline '%s' not found in any organization", pipelineName))
	}

	// Check if user has access to the target organization
	hasAccess := false
	for _, org := range orgsResp.Data {
		if org.Identifier == targetOrgName || org.Name == targetOrgName {
			hasAccess = true
			break
		}
	}

	if !hasAccess {
		return fail(fmt.Errorf("access denied to organization '%s'", targetOrgName), fmt.Sprintf("You don't have access to organization '%s'", targetOrgName))
	}

	// Check if organization is changing
	orgChanging := currentOrg != targetOrg
	if orgChanging {
		output.PrintInfo(fmt.Sprintf("Pipeline organization is changing from '%s' to '%s'", currentOrgName, targetOrgName))

		// Check if a pipeline with the same name already exists in target org
		targetPipelines, _ := client.ListPipelines(ctx, targetOrg)
		if targetPipelines != nil && targetPipelines.List != nil {
			for _, p := range targetPipelines.List {
				if strings.EqualFold(p.Name, pipelineName) {
					return fail(fmt.Errorf("pipeline name conflict in target organization"), fmt.Sprintf("Pipeline with name '%s' already exists in organization '%s'", pipelineName, targetOrgName))
				}
			}
		}

		// Delete from current org
		output.PrintInfo(fmt.Sprintf("Deleting pipeline from organization '%s'", currentOrgName))
		err = client.DeletePipeline(ctx, currentOrg, existing.PipelineID)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to delete pipeline from current organization: %v", err))
		}

		// Create in target org
		output.PrintInfo(fmt.Sprintf("Creating pipeline in organization '%s'", targetOrgName))
		resp, err := client.CreatePipeline(ctx, targetOrg, pipelineData)
		if err != nil {
			output.PrintError(fmt.Sprintf("Failed to create pipeline in target organization: %v", err))
			// Try to restore in original org
			if _, restoreErr := client.CreatePipeline(ctx, currentOrg, pipelineData); restoreErr != nil {
				output.PrintError(fmt.Sprintf("Failed to restore pipeline in original organization: %v", restoreErr))
			}
			return err
		}

		output.PrintSuccess(fmt.Sprintf("Pipeline '%s' moved from organization '%s' to '%s' successfully", pipelineName, currentOrgName, targetOrgName))
		if resp != nil && resp.ID != "" {
			output.PrintInfo(fmt.Sprintf("New pipeline ID: %s", resp.ID))
		}
		return nil
	}

	// Same org, just update normally
	err = client.UpdatePipeline(ctx, targetOrg, existing.PipelineID, existing.Version, pipelineData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to update pipeline: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' updated successfully", pipelineName))
	return nil
}

func newPipelineDeleteCmd() *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "delete [pipeline-name]",
		Short: "Delete a pipeline (by name or from file)",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var pipelineName string
			if len(args) > 0 {
				pipelineName = args[0]
			} else if file != "" {
				pipelineData, err := parsePipelineFile(file)
				if err != nil {
					return fmt.Errorf("failed to parse pipeline file: %w", err)
				}
				pipelineName = pipelineData.Spec.Name
			} else {
				return fmt.Errorf("either pipeline name or --file must be provided")
			}

			return runPipelineDelete(pipelineName)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract pipeline name from file")

	return cmd
}

func runPipelineDelete(pipelineName string) error {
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

	// Get pipeline to get the ID
	pipelinesResp, err := client.ListPipelines(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines: %v", err))
	}

	var pipelineID string
	if pipelinesResp != nil && pipelinesResp.List != nil {
		for _, p := range pipelinesResp.List {
			if strings.EqualFold(p.Name, pipelineName) {
				pipelineID = p.PipelineID
				break
			}
		}
	}

	if pipelineID == "" {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf("Pipeline '%s' not found", pipelineName))
	}

	// Delete using pipeline ID
	err = client.DeletePipeline(ctx, org, pipelineID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete pipeline: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' deleted successfully", pipelineName))
	return nil
}

// parsePipelineFile parses a pipeline YAML file
// Supports both simple CLI format and full Kubernetes resource format
func parsePipelineFile(file string) (*o2types.OpenObservePipeline, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// For now, only support full Kubernetes format for pipelines
	// Pipelines are complex and simple format would be difficult to define
	var pipeline o2types.OpenObservePipeline
	if err := yaml.Unmarshal(data, &pipeline); err != nil {
		return nil, fmt.Errorf("failed to parse pipeline YAML: %w", err)
	}

	// Fix RawExtension fields - YAML unmarshal doesn't populate Raw field correctly
	// We need to re-marshal the config fields to ensure Raw is populated

	// First, unmarshal to a generic structure to get the config data
	var genericPipeline map[string]interface{}
	if err := yaml.Unmarshal(data, &genericPipeline); err == nil {
		if spec, ok := genericPipeline["spec"].(map[string]interface{}); ok {
			// Ensure source fields are correctly set
			if source, ok := spec["source"].(map[string]interface{}); ok {
				if streamName, ok := source["streamName"].(string); ok {
					// Ensure it's set in the parsed pipeline
					pipeline.Spec.Source.StreamName = streamName
				}
			}

			if nodes, ok := spec["nodes"].([]interface{}); ok {
				for i, n := range nodes {
					if nodeMap, ok := n.(map[string]interface{}); ok {
						// Process config field
						if config, hasConfig := nodeMap["config"]; hasConfig && i < len(pipeline.Spec.Nodes) {
							configBytes, err := json.Marshal(config)
							if err == nil {
								pipeline.Spec.Nodes[i].Config = &runtime.RawExtension{Raw: configBytes}
							}
						}
						// Process data field
						if data, hasData := nodeMap["data"]; hasData && i < len(pipeline.Spec.Nodes) {
							dataBytes, err := json.Marshal(data)
							if err == nil {
								pipeline.Spec.Nodes[i].Data = &runtime.RawExtension{Raw: dataBytes}
							}
						}
					}
				}
			}
		}
	}

	return &pipeline, nil
}

func newPipelinePauseCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "pause <pipeline-name-or-id>",
		Short: "Pause a pipeline",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipelineSetEnabled(args[0], false)
		},
	}
}

func newPipelineResumeCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "resume <pipeline-name-or-id>",
		Short: "Resume a paused pipeline",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPipelineSetEnabled(args[0], true)
		},
	}
}

func runPipelineSetEnabled(ref string, enabled bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	org, err := resolveOrg(ctx, client, prof.Organization)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	pipelinesResp, err := client.ListPipelines(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines: %v", err))
	}
	pipeline := matchPipeline(pipelinesResp, ref)
	if pipeline == nil {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf("Pipeline '%s' not found", ref))
	}
	id := pipeline.PipelineID
	if id == "" {
		id = pipeline.ID
	}

	if err := client.SetPipelineEnabled(ctx, org, id, enabled); err != nil {
		return fail(err, fmt.Sprintf("Failed to update pipeline: %v", err))
	}

	action := "paused"
	if enabled {
		action = "resumed"
	}
	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' %s", pipeline.Name, action))
	return nil
}

// matchPipeline finds a pipeline by ID, or by name ignoring case because the server lowercases names
func matchPipeline(resp *openobserve.PipelineListResponse, ref string) *openobserve.PipelineListItem {
	if resp == nil {
		return nil
	}
	for i := range resp.List {
		if resp.List[i].PipelineID == ref || resp.List[i].ID == ref {
			return &resp.List[i]
		}
	}
	for i := range resp.List {
		if strings.EqualFold(resp.List[i].Name, ref) {
			return &resp.List[i]
		}
	}
	return nil
}
