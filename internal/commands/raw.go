package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// rawUpdate is the shared state of one raw API update: the parsed body, the client and the resolved organization
type rawUpdate struct {
	ctx    context.Context
	client *openobserve.Client
	org    string
	raw    []byte
	name   string
}

// addFileFlags adds the -f and --crd flags every update command takes
func addFileFlags(cmd *cobra.Command, file *string, crd *bool, kind string) {
	cmd.Flags().StringVarP(file, "file", "f", "", kind+" file: raw API JSON, or Kubernetes CRD YAML with --crd (required)")
	cmd.Flags().BoolVar(crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	_ = cmd.MarkFlagRequired("file")
}

// pick runs the CRD path when crd is set and the raw API path otherwise
func pick(crd bool, crdPath, rawPath func() error) error {
	if crd {
		return crdPath()
	}
	return rawPath()
}

// readRawJSON reads a raw API file, refusing a CRD in YAML or JSON locally so one passed without --crd gets a clear error
func readRawJSON(file string) ([]byte, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	var probe map[string]interface{}
	if err := json.Unmarshal(data, &probe); err != nil {
		if strings.Contains(string(data), "apiVersion:") {
			return nil, fmt.Errorf("%s is not JSON; it looks like a Kubernetes CRD, so pass --crd", file)
		}
		return nil, fmt.Errorf("%s is not a JSON object: %w", file, err)
	}
	if probe == nil {
		return nil, fmt.Errorf("%s is not a JSON object: it holds null", file)
	}
	if _, ok := probe["apiVersion"]; ok {
		return nil, fmt.Errorf("%s is a Kubernetes CRD, so pass --crd", file)
	}
	return data, nil
}

// rawField returns a top-level string field of a raw JSON body, or ""
func rawField(raw []byte, key string) string {
	var body map[string]interface{}
	if json.Unmarshal(raw, &body) != nil {
		return ""
	}
	s, _ := body[key].(string)
	return s
}

// startRawUpdate reads the file and resolves the organization: --org, then the body's org_id when useFileOrg, then the profile
func startRawUpdate(ctx context.Context, file, name string, useFileOrg bool) (*rawUpdate, error) {
	raw, err := readRawJSON(file)
	if err != nil {
		return nil, fail(err, err.Error())
	}
	return startRawUpdateOf(ctx, raw, name, useFileOrg)
}

// startRawUpdateOf is startRawUpdate for a body already read
func startRawUpdateOf(ctx context.Context, raw []byte, name string, useFileOrg bool) (*rawUpdate, error) {
	if name == "" {
		name = rawField(raw, "name")
	}
	prof, err := loadProfile()
	if err != nil {
		return nil, err
	}
	client := newClient(prof)
	orgName := prof.Organization
	if v := rawField(raw, "org_id"); useFileOrg && v != "" {
		orgName = v
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}
	return &rawUpdate{ctx: ctx, client: client, org: org, raw: raw, name: name}, nil
}

func requireRawName(u *rawUpdate, kind string) error {
	if u.name == "" {
		return fmt.Errorf("%s name not found in file and not provided as argument", kind)
	}
	return nil
}

func runTemplateUpdateRaw(name, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	u, err := startRawUpdate(ctx, file, name, false)
	if err != nil {
		return err
	}
	if err := requireRawName(u, "template"); err != nil {
		return err
	}
	if err := u.client.UpdateTemplateRaw(ctx, u.org, u.name, u.raw); err != nil {
		return fail(err, fmt.Sprintf("Failed to update template: %v", err))
	}
	output.PrintSuccess(fmt.Sprintf("Template '%s' updated successfully", u.name))
	return nil
}

func runDestinationUpdateRaw(name, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	raw, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
	}
	if err := writeHeadersFromJSONError(file, raw); err != nil {
		return err
	}
	u, err := startRawUpdateOf(ctx, raw, name, true)
	if err != nil {
		return err
	}
	if err := requireRawName(u, "destination"); err != nil {
		return err
	}
	pipeline := rawField(u.raw, "destination_type_name") != ""
	if err := u.client.UpdateDestinationRaw(ctx, u.org, u.name, pipeline, u.raw); err != nil {
		return fail(err, fmt.Sprintf("Failed to update destination: %v", err))
	}
	output.PrintSuccess(fmt.Sprintf("Destination '%s' updated successfully", u.name))
	return nil
}

func runFunctionUpdateRaw(name, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	u, err := startRawUpdate(ctx, file, name, true)
	if err != nil {
		return err
	}
	if err := requireRawName(u, "function"); err != nil {
		return err
	}
	if err := u.client.UpdateFunctionRaw(ctx, u.org, u.name, u.raw); err != nil {
		return fail(err, fmt.Sprintf("Failed to update function: %v", err))
	}
	output.PrintSuccess(fmt.Sprintf("Function '%s' updated successfully", u.name))
	return nil
}

func runPipelineUpdateRaw(name, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	u, err := startRawUpdate(ctx, file, name, true)
	if err != nil {
		return err
	}
	if err := requireRawName(u, "pipeline"); err != nil {
		return err
	}
	list, err := u.client.ListPipelines(ctx, u.org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list pipelines: %v", err))
	}
	existing := matchPipeline(list, u.name)
	if existing == nil {
		return fail(fmt.Errorf("pipeline not found"), fmt.Sprintf(
			"Pipeline '%s' not found in organization '%s' (use 'o2 pipeline create' to create it)", u.name, u.org))
	}
	id, err := pipelineItemID(existing)
	if err != nil {
		return fail(err, err.Error())
	}
	if err := u.client.UpdatePipelineRaw(ctx, u.org, id, existing.Version, u.raw); err != nil {
		return fail(err, fmt.Sprintf("Failed to update pipeline: %v", err))
	}
	output.PrintSuccess(fmt.Sprintf("Pipeline '%s' updated successfully", existing.Name))
	return nil
}

func runAlertUpdateRaw(ref, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	u, err := startRawUpdate(ctx, file, ref, true)
	if err != nil {
		return err
	}
	if err := requireRawName(u, "alert"); err != nil {
		return err
	}
	existing, err := lookupAlert(ctx, u.client, u.org, u.name, "")
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find alert: %v", err))
	}
	if existing == nil {
		return fail(fmt.Errorf("alert not found"), fmt.Sprintf(
			"Alert '%s' not found in organization '%s' (use 'o2 alert create' to create it there)", u.name, u.org))
	}
	folderID, err := u.client.FindAlertFolder(ctx, u.org, existing.AlertID, existing.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find the alert's folder: %v", err))
	}
	if folderID == "" {
		folderID = "default"
	}
	// The update endpoint keeps the folder, so the body's folder_id must agree with it.
	body, err := setAlertFolderID(u.raw, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read alert file: %v", err))
	}
	if err := u.client.UpdateAlertRaw(ctx, u.org, existing.AlertID, folderID, body); err != nil {
		return fail(err, fmt.Sprintf("Failed to update alert: %v", err))
	}
	output.PrintSuccess(fmt.Sprintf("Alert '%s' updated successfully", existing.Name))
	return nil
}

func runDashboardUpdateRaw(dashboardID, file, folderRef string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	u, err := startRawUpdate(ctx, file, dashboardID, false)
	if err != nil {
		return err
	}
	existing, err := u.client.GetDashboard(ctx, u.org, dashboardID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get existing dashboard: %v", err))
	}
	if existing == nil {
		return fail(fmt.Errorf("dashboard not found"), fmt.Sprintf(
			"Dashboard '%s' not found in organization '%s' (use 'o2 dashboard create' to create it there)", dashboardID, u.org))
	}
	currentFolderID, err := u.client.FindDashboardFolder(ctx, u.org, dashboardID, existing.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find the dashboard's folder: %v", err))
	}
	targetFolderID := currentFolderID
	if folderRef != "" {
		if targetFolderID, err = requireFolderID(ctx, u.client, u.org, "dashboards", folderRef); err != nil {
			return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
		}
	}
	if err := u.client.UpdateDashboardRaw(ctx, u.org, dashboardID, currentFolderID, existing.Hash, u.raw); err != nil {
		return fail(err, fmt.Sprintf("Failed to update dashboard: %v", err))
	}
	title := rawField(u.raw, "title")
	if currentFolderID != "" && targetFolderID != currentFolderID {
		if err := u.client.MoveDashboard(ctx, u.org, dashboardID, currentFolderID, targetFolderID); err != nil {
			return fail(err, fmt.Sprintf("Dashboard updated but failed to move it from folder '%s' to '%s': %v",
				currentFolderID, targetFolderID, err))
		}
		output.PrintSuccess(fmt.Sprintf("Dashboard '%s' updated and moved to folder '%s'", title, targetFolderID))
		return nil
	}
	output.PrintSuccess(fmt.Sprintf("Dashboard '%s' updated successfully", title))
	return nil
}
