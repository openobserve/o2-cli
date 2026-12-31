package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	k8syaml "sigs.k8s.io/yaml"
)

func newPipelineCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "pipeline",
		Short: "Manage OpenObserve pipelines",
		Long:  longPipeline,
		Example: `  o2 pipeline list                    # List all pipelines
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

	rawJSON, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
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
	if outputFormat == "crd" {
		return runGetCRD("pipeline", pipelineName, "", "")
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
	var crd bool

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

			return pick(crd, func() error { return runPipelineUpdate(pipelineName, file) }, func() error { return runPipelineUpdateRaw(pipelineName, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "pipeline")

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

	// Only the target organization is searched: a match elsewhere must never be deleted or moved by an update.
	pipelinesResp, err := client.ListPipelines(ctx, targetOrg)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines in organization '%s': %v", targetOrgName, err))
	}
	var existing *openobserve.PipelineListItem
	if pipelinesResp != nil {
		for i := range pipelinesResp.List {
			if strings.EqualFold(pipelinesResp.List[i].Name, pipelineName) {
				existing = &pipelinesResp.List[i]
				break
			}
		}
	}
	if existing == nil {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf("Pipeline '%s' not found in organization '%s'", pipelineName, targetOrgName))
	}

	id, err := pipelineItemID(existing)
	if err != nil {
		return fail(err, err.Error())
	}
	err = client.UpdatePipeline(ctx, targetOrg, id, existing.Version, pipelineData)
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
			target, err := pipelineDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runPipelineDelete(target)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract pipeline name and organization from file")

	return cmd
}

func runPipelineDelete(target deleteTarget) error {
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
	pipelineName := target.name

	// Get pipeline to get the ID
	pipelinesResp, err := client.ListPipelines(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines: %v", err))
	}

	var found *openobserve.PipelineListItem
	if pipelinesResp != nil {
		for i := range pipelinesResp.List {
			if strings.EqualFold(pipelinesResp.List[i].Name, pipelineName) {
				found = &pipelinesResp.List[i]
				break
			}
		}
	}

	if found == nil {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf("Pipeline '%s' not found", pipelineName))
	}
	pipelineID, err := pipelineItemID(found)
	if err != nil {
		return fail(err, err.Error())
	}

	// Delete using pipeline ID
	err = client.DeletePipeline(ctx, org, pipelineID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete pipeline: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' deleted successfully", pipelineName))
	return nil
}

// parsePipelineFile reads a Pipeline CRD manifest
func parsePipelineFile(file string) (*o2types.OpenObservePipeline, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	var pipeline o2types.OpenObservePipeline
	// The API types carry JSON tags only, so yaml.v3 would drop sourceType, queryCondition and the node configs.
	if err := k8syaml.Unmarshal(data, &pipeline); err != nil {
		return nil, fmt.Errorf("failed to parse pipeline YAML: %w", yamlKubernetesFileError(file, data, err))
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
	if strings.TrimSpace(ref) == "" {
		return errors.New("the pipeline name or ID is empty")
	}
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
	id, err := pipelineItemID(pipeline)
	if err != nil {
		return fail(err, err.Error())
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

// matchPipeline finds a pipeline by ID, or by name ignoring case because the server lowercases names; a blank ref matches nothing
func matchPipeline(resp *openobserve.PipelineListResponse, ref string) *openobserve.PipelineListItem {
	if resp == nil || strings.TrimSpace(ref) == "" {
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

// pipelineItemID is the ID a pipeline's update, pause and delete calls take: pipeline_id, or id on servers that send only that
func pipelineItemID(p *openobserve.PipelineListItem) (string, error) {
	if p.PipelineID != "" {
		return p.PipelineID, nil
	}
	if p.ID != "" {
		return p.ID, nil
	}
	return "", noPipelineID(p.Name)
}

// noPipelineID is the error for a listed pipeline with neither pipeline_id nor id, which no call could address
func noPipelineID(name string) error {
	return fmt.Errorf("the server listed pipeline '%s' without an ID, so it cannot be changed", name)
}
