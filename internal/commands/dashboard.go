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
)

func newDashboardCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dashboard",
		Short: "Manage OpenObserve dashboards",
		Long:  longDashboard,
		Example: `  o2 dashboard list                       # List all dashboards
  o2 dashboard create -f dashboard.yaml   # Create from file
  o2 dashboard get 123456789              # Get specific dashboard
  o2 dashboard delete 123456789           # Delete dashboard`,
	}

	// Add subcommands
	cmd.AddCommand(newDashboardListCmd())
	cmd.AddCommand(newDashboardCreateCmd())
	cmd.AddCommand(newDashboardGetCmd())
	cmd.AddCommand(newDashboardDeleteCmd())
	cmd.AddCommand(newDashboardUpdateCmd())

	return cmd
}

func newDashboardListCmd() *cobra.Command {
	var folder string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List dashboards",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDashboardList(folder)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "default", "filter by folder name")

	return cmd
}

func newDashboardCreateCmd() *cobra.Command {
	var file string
	var crd bool
	var folder string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new dashboard",
		Long:  longCreateDashboard,
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runDashboardCreate(file, folder)
			}
			return runDashboardCreateRaw(file, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "dashboard file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID (overrides folder in file)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runDashboardCreate(file, folderOverride string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	dashboardData, err := parseDashboardFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse dashboard file: %v", err))
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	orgName := prof.Organization
	if dashboardData.Spec.Org != "" {
		orgName = dashboardData.Spec.Org
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	// --folder flag overrides folderName from the file
	if folderOverride != "" {
		dashboardData.Spec.FolderName = folderOverride
	}

	// Get folder name from spec or use default
	folderName := dashboardData.Spec.FolderName
	if folderName == "" {
		folderName = "default"
	}

	folderID, err := ensureFolderID(ctx, client, org, "dashboards", folderName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}

	resp, err := client.CreateDashboard(ctx, org, folderID, dashboardData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create dashboard: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Dashboard '%s' created successfully (ID: %s)", dashboardData.Spec.Title, resp.DashboardID))
	return nil
}

func newDashboardGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get <dashboard-id>",
		Short: "Get a dashboard by ID",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDashboardGet(args[0])
		},
	}

	return cmd
}

func newDashboardDeleteCmd() *cobra.Command {
	var folder string

	cmd := &cobra.Command{
		Use:   "delete <dashboard-id>",
		Short: "Delete a dashboard",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dashboardID := args[0]
			return runDashboardDelete(dashboardID, folder)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID holding the dashboard (default: found by searching)")

	return cmd
}

func runDashboardDelete(dashboardID, folderName string) error {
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

	existing, err := client.GetDashboard(ctx, org, dashboardID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to check dashboard: %v", err))
	}

	if existing == nil {
		output.PrintWarning(fmt.Sprintf("Dashboard '%s' not found (may already be deleted)", dashboardID))
		return nil
	}

	var folderID string
	if folderName != "" {
		folderID, err = requireFolderID(ctx, client, org, "dashboards", folderName)
	} else {
		folderID, err = client.FindDashboardFolder(ctx, org, dashboardID, existing.FolderID)
	}
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}
	if folderID == "" {
		folderID = "default"
	}

	err = client.DeleteDashboard(ctx, org, dashboardID, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete dashboard: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Dashboard '%s' deleted successfully", dashboardID))
	return nil
}

func runDashboardCreateRaw(file, folderOverride string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawJSON, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
	}

	// Parse just enough to extract folder_id/folderId and title for resolution/reporting
	var meta struct {
		Title    string `json:"title"`
		FolderID string `json:"folder_id"`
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

	// Priority: --folder flag > folder_id in file > "default"
	folderID := meta.FolderID
	if folderOverride != "" {
		folderID, err = ensureFolderID(ctx, client, org, "dashboards", folderOverride)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
		}
	}

	resp, err := client.CreateDashboardRaw(ctx, org, folderID, rawJSON)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create dashboard: %v", err))
	}

	title := meta.Title
	if title == "" {
		title = file
	}
	dashID := ""
	if resp != nil {
		dashID = resp.DashboardID
	}
	if dashID != "" {
		output.PrintSuccess(fmt.Sprintf("Dashboard '%s' created successfully (ID: %s)", title, dashID))
	} else {
		output.PrintSuccess(fmt.Sprintf("Dashboard '%s' created successfully", title))
	}
	return nil
}

// parseDashboardFile parses a dashboard YAML file
// For now, only supports full Kubernetes format (dashboards are complex)
func parseDashboardFile(file string) (*o2types.OpenObserveDashboard, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Parse YAML to map first to handle runtime.RawExtension
	var yamlData map[string]interface{}
	if err := yaml.Unmarshal(data, &yamlData); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", yamlFileError(file, data, err))
	}

	// Extract spec
	spec, ok := yamlData["spec"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("spec section not found in YAML")
	}

	// Extract dashboard data
	dashboardData, ok := spec["dashboard"]
	if !ok {
		return nil, fmt.Errorf("dashboard section not found in spec")
	}

	// Convert dashboard data to JSON for RawExtension
	dashboardJSON, err := json.Marshal(dashboardData)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal dashboard to JSON: %w", err)
	}

	// Now parse the full structure
	var dashboard o2types.OpenObserveDashboard
	if err := yaml.Unmarshal(data, &dashboard); err != nil {
		return nil, fmt.Errorf("failed to parse dashboard YAML: %w", yamlFileError(file, data, err))
	}

	// Set the Raw field manually
	dashboard.Spec.Dashboard.Raw = dashboardJSON

	return &dashboard, nil
}

func newDashboardUpdateCmd() *cobra.Command {
	var file string
	var crd bool
	var folder string

	cmd := &cobra.Command{
		Use:   "update <dashboard-id>",
		Short: "Update a dashboard",
		Long:  longUpdateDashboard,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			dashboardID := args[0]
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			return pick(crd, func() error { return runDashboardUpdate(dashboardID, file, folder) }, func() error { return runDashboardUpdateRaw(dashboardID, file, folder) })
		},
	}

	addFileFlags(cmd, &file, &crd, "dashboard")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID to move the dashboard to (with --crd, overrides folderName in the file)")

	return cmd
}

func runDashboardUpdate(dashboardID, file, folderOverride string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	dashboardData, err := parseDashboardFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse dashboard file: %v", err))
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	targetOrgName := prof.Organization
	if dashboardData.Spec.Org != "" {
		targetOrgName = dashboardData.Spec.Org
	}
	if orgOverride != "" {
		targetOrgName = orgOverride
	}
	targetOrg, err := resolveOrg(ctx, client, targetOrgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve target organization: %v", err))
	}

	folderRef := dashboardData.Spec.FolderName
	if folderOverride != "" {
		folderRef = folderOverride
	}
	targetFolderID, err := requireFolderID(ctx, client, targetOrg, "dashboards", folderRef)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}

	existing, err := client.GetDashboard(ctx, targetOrg, dashboardID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get existing dashboard: %v", err))
	}
	if existing == nil {
		return fail(fmt.Errorf("dashboard not found"), fmt.Sprintf(
			"Dashboard '%s' not found in organization '%s' (use 'o2 dashboard create' to create it there)", dashboardID, targetOrg))
	}

	currentFolderID, err := client.FindDashboardFolder(ctx, targetOrg, dashboardID, existing.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find the dashboard's folder: %v", err))
	}
	if currentFolderID == "" {
		currentFolderID = targetFolderID
	}

	// Update in place first so the hash just read still matches, then move; the ID and history survive.
	if err := client.UpdateDashboard(ctx, targetOrg, dashboardID, currentFolderID, existing.Hash, dashboardData); err != nil {
		return fail(err, fmt.Sprintf("Failed to update dashboard: %v", err))
	}
	if currentFolderID != targetFolderID {
		if err := client.MoveDashboard(ctx, targetOrg, dashboardID, currentFolderID, targetFolderID); err != nil {
			return fail(err, fmt.Sprintf("Dashboard updated but failed to move it from folder '%s' to '%s': %v",
				currentFolderID, targetFolderID, err))
		}
		output.PrintSuccess(fmt.Sprintf("Dashboard '%s' updated and moved to folder '%s'", dashboardData.Spec.Title, targetFolderID))
		return nil
	}

	output.PrintSuccess(fmt.Sprintf("Dashboard '%s' updated successfully", dashboardData.Spec.Title))
	return nil
}

// Actual implementation functions

func runDashboardList(folderName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Load profile
	prof, err := loadProfile()
	if err != nil {
		return err
	}

	// Create OpenObserve client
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

	folderID, err := requireFolderID(ctx, client, org, "dashboards", folderName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}

	// Fetch dashboards using the list API directly
	// We need ALL dashboards in the folder, not filtered by title
	dashboards, err := listAllDashboardsInFolder(ctx, client, org, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list dashboards: %v", err))
	}

	// Convert to output format
	items := make([]output.DashboardItem, len(dashboards))
	for i, d := range dashboards {
		items[i] = output.DashboardItem{
			DashboardID: d.DashboardID,
			Title:       d.Title,
			FolderName:  d.FolderID,
			Org:         org,
			Created:     d.Created,
			Owner:       d.Owner,
		}
	}

	// Print results
	if len(items) == 0 {
		output.PrintWarning(fmt.Sprintf("No dashboards found in folder '%s'", folderName))
		return nil
	}

	return output.PrintDashboards(items, outputFormat)
}

// listAllDashboardsInFolder fetches all dashboards in a folder
func listAllDashboardsInFolder(ctx context.Context, client *openobserve.Client, org, folderID string) ([]openobserve.DashboardListItem, error) {
	return client.ListDashboards(ctx, org, folderID)
}

func runDashboardGet(dashboardID string) error {
	if outputFormat == "crd" {
		return runGetCRD("dashboard", dashboardID, "", "")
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

	dashboard, err := client.GetDashboard(ctx, org, dashboardID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get dashboard: %v", err))
	}

	if dashboard == nil {
		return fail(fmt.Errorf("dashboard not found"), fmt.Sprintf("Dashboard '%s' not found", dashboardID))
	}

	folderID, err := client.FindDashboardFolder(ctx, org, dashboardID, dashboard.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find the dashboard's folder: %v", err))
	}
	if dashboard.DashboardID == "" {
		dashboard.DashboardID = dashboardID
	}

	item := output.DashboardItem{
		DashboardID: dashboard.DashboardID,
		Title:       dashboard.Title,
		FolderName:  folderID,
		Org:         org,
		Owner:       dashboard.Owner,
	}

	items := []output.DashboardItem{item}
	return output.PrintDashboards(items, outputFormat)
}

func runDashboardDeleteByTitle(target deleteTarget, flagFolder string) error {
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

	title := target.name
	folderName, err := fileFolderRef(ctx, client, org, "dashboards", flagFolder, target.folders...)
	if err != nil {
		return fail(err, err.Error())
	}

	folderID, err := requireFolderID(ctx, client, org, "dashboards", folderName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}

	// Find dashboard by title
	dashboards, err := client.GetDashboardsByTitle(ctx, org, folderID, title)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find dashboard: %v", err))
	}

	if len(dashboards) == 0 {
		return fail(fmt.Errorf("dashboard not found"), fmt.Sprintf("Dashboard '%s' not found in folder '%s'", title, folderName))
	}

	// Delete all matching dashboards (in case of duplicates)
	for _, dash := range dashboards {
		err = client.DeleteDashboard(ctx, org, dash.DashboardID, folderID)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to delete dashboard %s: %v", dash.DashboardID, err))
		}
		output.PrintSuccess(fmt.Sprintf("Dashboard '%s' (ID: %s) deleted successfully", title, dash.DashboardID))
	}

	return nil
}
