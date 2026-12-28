package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/promrule"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// regexp vars for Prometheus import helpers
var (
	promAlertNameRe = regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	promDurationRe  = regexp.MustCompile(`^(?:(\d+)y)?(?:(\d+)w)?(?:(\d+)d)?(?:(\d+)h)?(?:(\d+)m)?(?:(\d+)s)?(?:(\d+)ms)?$`)
)

// --- Prometheus import types ---

type prometheusRuleFile struct {
	Groups []prometheusRuleGroup `yaml:"groups"`
}

type prometheusRuleGroup struct {
	Name  string           `yaml:"name"`
	Rules []prometheusRule `yaml:"rules"`
}

type prometheusRule struct {
	Alert       string            `yaml:"alert,omitempty"`
	Record      string            `yaml:"record,omitempty"`
	Expr        string            `yaml:"expr"`
	For         string            `yaml:"for,omitempty"`
	Labels      map[string]string `yaml:"labels,omitempty"`
	Annotations map[string]string `yaml:"annotations,omitempty"`
}

type prometheusAPIResponse struct {
	Status string            `json:"status"`
	Data   prometheusAPIData `json:"data"`
}

type prometheusAPIData struct {
	Groups []prometheusAPIGroup `json:"groups"`
}

type prometheusAPIGroup struct {
	Name  string              `json:"name"`
	Rules []prometheusAPIRule `json:"rules"`
}

type prometheusAPIRule struct {
	Type        string            `json:"type"`
	Name        string            `json:"name"`
	Query       string            `json:"query"`
	Duration    float64           `json:"duration"` // seconds
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
}

// importableRule is the unified internal representation of a Prometheus alerting rule.
type importableRule struct {
	Name        string
	Expr        string
	ForDuration time.Duration
	Labels      map[string]string
	Annotations map[string]string
	GroupName   string
}

func newAlertCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "alert",
		Short: "Manage OpenObserve alerts",
		Long:  `Create, update, delete, and query OpenObserve alerts.`,
		Example: `  o2 alert list                      # List all alerts
  o2 alert create -f alert.yaml      # Create from file
  o2 alert get my-alert              # Get specific alert
  o2 alert enable my-alert           # Enable alert
  o2 alert disable my-alert          # Disable alert
  o2 alert delete my-alert           # Delete alert`,
	}

	cmd.AddCommand(newAlertListCmd())
	cmd.AddCommand(newAlertCreateCmd())
	cmd.AddCommand(newAlertGetCmd())
	cmd.AddCommand(newAlertUpdateCmd())
	cmd.AddCommand(newAlertDeleteCmd())
	cmd.AddCommand(newAlertEnableCmd())
	cmd.AddCommand(newAlertDisableCmd())
	cmd.AddCommand(newAlertImportPrometheusCmd())
	cmd.AddCommand(newAlertExportPrometheusCmd())
	cmd.AddCommand(newAlertGenerateK8sCmd())
	cmd.AddCommand(newAlertMoveCmd())
	cmd.AddCommand(newAlertValidateCompositeCmd())
	cmd.AddCommand(newAlertReferencesCmd())
	cmd.AddCommand(newAlertCompositeCmd())

	return cmd
}

func newAlertListCmd() *cobra.Command {
	var folder string
	var enabledOnly bool

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List alerts",
		Long:  longListAlert,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertList(folder, enabledOnly)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "", "filter by folder (if not specified, shows all)")
	cmd.Flags().BoolVar(&enabledOnly, "enabled-only", false, "show only enabled alerts")

	return cmd
}

func runAlertList(filterFolder string, enabledOnly bool) error {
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

	var alertsResp *openobserve.AlertListResponse
	if filterFolder != "" {
		folderID, folderErr := requireFolderID(ctx, client, org, "alerts", filterFolder)
		if folderErr != nil {
			return fail(folderErr, fmt.Sprintf("Failed to get folder: %v", folderErr))
		}
		alertsResp, err = client.ListAlertsWithFolder(org, folderID)
	} else {
		var all []openobserve.AlertListItem
		all, err = listAllAlerts(ctx, client, org)
		alertsResp = &openobserve.AlertListResponse{List: all}
	}
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list alerts: %v", err))
	}

	items := make([]output.AlertItem, 0)
	if alertsResp != nil && alertsResp.List != nil {
		for _, a := range alertsResp.List {
			// No need to filter by folder here since API already filters

			// Filter by enabled status if requested
			if enabledOnly && !a.Enabled {
				continue
			}
			items = append(items, alertItem(a))
		}
	}

	if len(items) == 0 {
		output.PrintWarning("No alerts found")
		return nil
	}
	if err := addAlertLive(ctx, client, org, items); err != nil {
		return fail(err, fmt.Sprintf("Failed to read the alerts' state: %v", err))
	}

	return output.PrintAlerts(items, outputFormat)
}

// addAlertLive fills the state and last trigger of items from one list of the organization's alerts, whatever their number
func addAlertLive(ctx context.Context, client *openobserve.Client, org string, items []output.AlertItem) error {
	live, err := liveAlertStates(ctx, client, org)
	if err != nil {
		return err
	}
	for i := range items {
		if l, ok := live[items[i].AlertID]; ok {
			items[i].State = l.state
			if l.lastTriggered != "" {
				items[i].LastTriggered = l.lastTriggered
			}
		}
	}
	return nil
}

// alertItem is the one row conversion list and get share, so both report the same trigger timing
func alertItem(a openobserve.AlertListItem) output.AlertItem {
	queryType := "custom"
	if condType, ok := a.Condition["type"].(string); ok {
		queryType = condType
	}
	var frequency, period int64
	if freq, ok := a.TriggerCondition["frequency"].(float64); ok {
		frequency = int64(freq)
	}
	if per, ok := a.TriggerCondition["period"].(float64); ok {
		period = int64(per)
	}
	return output.AlertItem{
		AlertID:       a.AlertID,
		Name:          a.Name,
		FolderID:      a.FolderID,
		FolderName:    a.FolderName,
		Owner:         a.Owner,
		Description:   a.Description,
		QueryType:     queryType,
		Enabled:       a.Enabled,
		IsRealTime:    a.IsRealTime,
		Frequency:     frequency,
		Period:        period,
		LastTriggered: microsRFC3339(a.LastTriggeredAt),
	}
}

func newAlertCreateCmd() *cobra.Command {
	var file string
	var crd bool
	var folder string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new alert",
		Long:  longCreateAlert,
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}
			if crd {
				return runAlertCreate(file, folder)
			}
			return runAlertCreateRaw(file, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "alert file (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "parse file as Kubernetes CRD format instead of raw API format")
	cmd.Flags().StringVar(&folder, "folder", "", "folder name or ID (overrides folder_id in file)")
	_ = cmd.MarkFlagRequired("file")

	return cmd
}

func runAlertCreate(file, folderOverride string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	alertData, err := parseAlertFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse alert file: %v", err))
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	orgName := prof.Organization
	if alertData.Spec.Org != "" {
		orgName = alertData.Spec.Org
	}
	if orgOverride != "" {
		orgName = orgOverride
	}
	org, err := resolveOrg(ctx, client, orgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}

	// --folder flag overrides the folder from the file
	if folderOverride != "" {
		folderID, err := ensureFolderID(ctx, client, org, "alerts", folderOverride)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
		}
		alertData.Spec.FolderID, alertData.Spec.FolderName = folderID, ""
	}

	_, err = client.CreateAlert(ctx, org, alertData)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create alert: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Alert '%s' created successfully", alertData.Spec.Name))
	return nil
}

func runAlertCreateRaw(file, folderOverride string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rawJSON, err := readRawJSON(file)
	if err != nil {
		return fail(err, err.Error())
	}

	// Parse just enough to extract org_id, folder_id, and name for resolution/reporting
	var meta struct {
		Name     string `json:"name"`
		OrgID    string `json:"org_id"`
		FolderID string `json:"folder_id"`
	}
	_ = json.Unmarshal(rawJSON, &meta)

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	client := newClient(prof)

	// Priority: --org flag > org_id in file > profile org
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

	// Priority: --folder flag > folder_id in file > "default"
	folderID := meta.FolderID
	if folderOverride != "" {
		folderID, err = ensureFolderID(ctx, client, org, "alerts", folderOverride)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
		}
		if rawJSON, err = setAlertFolderID(rawJSON, folderID); err != nil {
			return fail(err, fmt.Sprintf("Failed to read alert file: %v", err))
		}
	}

	_, err = client.CreateAlertRaw(ctx, org, folderID, rawJSON)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to create alert: %v", err))
	}

	alertName := meta.Name
	if alertName == "" {
		alertName = file
	}
	output.PrintSuccess(fmt.Sprintf("Alert '%s' created successfully", alertName))
	return nil
}

func newAlertGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <alert-name>",
		Short: "Get an alert by name",
		Long:  longAlertGet,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			alertName := args[0]
			return runAlertGet(alertName, folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "folder to search for the alert (service accounts may need this)")
	return cmd
}

func runAlertGet(alertName string, folder string) error {
	if outputFormat == "crd" {
		return runGetCRD("alert", alertName, folder, "")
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

	alert, err := lookupAlert(ctx, client, org, alertName, folder)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get alert: %v", err))
	}
	if alert == nil {
		return fail(fmt.Errorf("alert not found"), alertNotFoundMessage(alertName, folder))
	}

	items := []output.AlertItem{alertItem(*alert)}
	if err := addAlertLive(ctx, client, org, items); err != nil {
		return fail(err, fmt.Sprintf("Failed to read the alert's state: %v", err))
	}
	return output.PrintAlerts(items, outputFormat)
}

func newAlertUpdateCmd() *cobra.Command {
	var file string
	var crd bool

	cmd := &cobra.Command{
		Use:   "update [alert-name-or-id]",
		Short: "Update an alert by name or ID (optional if name is in file)",
		Long:  longUpdateAlert,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
			}

			var alertNameOrID string
			if len(args) > 0 {
				alertNameOrID = args[0]
			}

			return pick(crd, func() error { return runAlertUpdate(alertNameOrID, file) }, func() error { return runAlertUpdateRaw(alertNameOrID, file) })
		},
	}

	addFileFlags(cmd, &file, &crd, "alert")

	return cmd
}

func newAlertDeleteCmd() *cobra.Command {
	var file string
	var folder string

	cmd := &cobra.Command{
		Use:   "delete [alert-name]",
		Short: "Delete an alert (by name or from file)",
		Long:  longAlertLookup,
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := alertDeleteTarget(args, file)
			if err != nil {
				return err
			}
			return runAlertDeleteWithFolder(target, folder)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "extract alert name, organization and folder from file")
	cmd.Flags().StringVar(&folder, "folder", "", "folder to search for the alert (service accounts may need this; with --file, default the file's folderName or folderId, and another folder is refused)")

	return cmd
}

func newAlertEnableCmd() *cobra.Command {
	var folder string

	cmd := &cobra.Command{
		Use:   "enable <alert-name>",
		Short: "Enable an alert",
		Long:  longAlertLookup,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			alertName := args[0]
			return runAlertToggle(alertName, true, folder)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "", "folder to search for the alert (service accounts may need this)")

	return cmd
}

func newAlertDisableCmd() *cobra.Command {
	var folder string

	cmd := &cobra.Command{
		Use:   "disable <alert-name>",
		Short: "Disable an alert",
		Long:  longAlertLookup,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			alertName := args[0]
			return runAlertToggle(alertName, false, folder)
		},
	}

	cmd.Flags().StringVar(&folder, "folder", "", "folder to search for the alert (service accounts may need this)")

	return cmd
}

// parseAlertFile parses an alert YAML file
func parseAlertFile(file string) (*o2types.OpenObserveAlert, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// First parse as generic map to handle RawExtension fields
	var rawData map[string]interface{}
	if err := yaml.Unmarshal(data, &rawData); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", yamlFileError(file, data, err))
	}

	// Convert YAML map to JSON for proper RawExtension handling
	jsonData, err := json.Marshal(rawData)
	if err != nil {
		return nil, fmt.Errorf("failed to convert to JSON: %w", err)
	}

	// Now unmarshal from JSON which properly handles RawExtension
	var alert o2types.OpenObserveAlert
	if err := json.Unmarshal(jsonData, &alert); err != nil {
		return nil, fmt.Errorf("failed to parse alert: %w", err)
	}

	return &alert, nil
}

// runAlertUpdate updates an alert in place, moving it between folders with the move endpoint
func runAlertUpdate(alertNameOrID string, file string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}

	alertData, err := parseAlertFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to parse alert file: %v", err))
	}

	if alertNameOrID == "" {
		alertNameOrID = alertData.Spec.Name
	}

	client := newClient(prof)

	// Priority: 1) --org flag, 2) org from YAML, 3) profile org
	targetOrgName := prof.Organization
	if alertData.Spec.Org != "" {
		targetOrgName = alertData.Spec.Org
	}
	if orgOverride != "" {
		targetOrgName = orgOverride
	}
	targetOrg, err := resolveOrg(ctx, client, targetOrgName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve target organization: %v", err))
	}

	folderRef := alertData.Spec.FolderName
	if folderRef == "" {
		folderRef = alertData.Spec.FolderID
	}
	targetFolderID, err := requireFolderID(ctx, client, targetOrg, "alerts", folderRef)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}
	// The folder is resolved here so building the payload never creates one.
	alertData.Spec.FolderID, alertData.Spec.FolderName = targetFolderID, ""

	existing, err := lookupAlert(ctx, client, targetOrg, alertNameOrID, "")
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find alert: %v", err))
	}
	if existing == nil {
		return fail(fmt.Errorf("alert not found"), fmt.Sprintf(
			"Alert '%s' not found in organization '%s' (use 'o2 alert create' to create it there)", alertNameOrID, targetOrg))
	}

	currentFolderID, err := client.FindAlertFolder(ctx, targetOrg, existing.AlertID, existing.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find the alert's folder: %v", err))
	}
	if currentFolderID != "" && currentFolderID != targetFolderID {
		if err := client.MoveAlerts(ctx, targetOrg, currentFolderID, targetFolderID, []string{existing.AlertID}); err != nil {
			return fail(err, fmt.Sprintf("Failed to move alert from folder '%s' to '%s': %v", currentFolderID, targetFolderID, err))
		}
		output.PrintInfo(fmt.Sprintf("Alert moved from folder '%s' to '%s'", currentFolderID, targetFolderID))
	}

	if err := client.UpdateAlert(ctx, targetOrg, existing.AlertID, alertData); err != nil {
		return fail(err, fmt.Sprintf("Failed to update alert: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Alert '%s' updated successfully", existing.Name))
	return nil
}

// runAlertToggle enables or disables an alert
func runAlertToggle(alertName string, enabled bool, folderName string) error {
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

	alert, err := lookupAlert(ctx, client, org, alertName, folderName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get alert: %v", err))
	}
	if alert == nil {
		return fail(fmt.Errorf("alert not found"), alertNotFoundMessage(alertName, folderName))
	}

	err = client.ToggleAlertEnabled(ctx, org, alert.AlertID, enabled, alert.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to update alert: %v", err))
	}

	action := "disabled"
	if enabled {
		action = "enabled"
	}
	output.PrintSuccess(fmt.Sprintf("Alert '%s' %s successfully", alert.Name, action))
	return nil
}

func newAlertImportPrometheusCmd() *cobra.Command {
	var file string
	var prometheusURL string
	var destinations []string
	var folder string
	var stream string
	var streamType string
	var dryRun bool
	var disabled bool

	cmd := &cobra.Command{
		Use:   "import-prometheus",
		Short: "Import Prometheus alerting rules as OpenObserve PromQL alerts",
		Long: `Import Prometheus alerting rules from a local rule file or a live Prometheus instance.

Rules are converted to OpenObserve PromQL alerts using the rule name, expression,
duration (for), labels, and annotations. At least one of --file or --prometheus-url
must be provided. Both may be combined to merge rules from multiple sources.

Recording rules are skipped, and alert names are changed to match
^[a-zA-Z0-9_-]+$. The translation is the one the operator's PrometheusRuleBinding
uses; see 'o2 promrule render'. Use --dry-run to check a rules file first.`,
		Example: `  o2 alert import-prometheus -f rules.yaml --destination my-slack
  o2 alert import-prometheus --prometheus-url http://prometheus:9090 --destination my-slack
  o2 alert import-prometheus -f rules.yaml --destination my-slack --folder imported --dry-run`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" && prometheusURL == "" {
				return fmt.Errorf("at least one of --file or --prometheus-url is required")
			}
			return runAlertImportPrometheus(file, prometheusURL, destinations, folder, stream, streamType, dryRun, disabled)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "Prometheus rules YAML file")
	cmd.Flags().StringVar(&prometheusURL, "prometheus-url", "", "Prometheus base URL (e.g. http://prometheus:9090)")
	cmd.Flags().StringArrayVar(&destinations, "destination", nil, "destination name for notifications (required, repeatable)")
	cmd.Flags().StringVar(&folder, "folder", "default", "folder to place imported alerts in")
	cmd.Flags().StringVar(&stream, "stream", "", "stream name to monitor (optional for PromQL alerts)")
	cmd.Flags().StringVar(&streamType, "stream-type", "metrics", "stream type: metrics, logs, or traces")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "print what would be created without making any changes")
	cmd.Flags().BoolVar(&disabled, "disabled", false, "create the alerts disabled, to review them before they notify anyone")
	_ = cmd.MarkFlagRequired("destination")

	return cmd
}

func runAlertImportPrometheus(file, prometheusURL string, destinations []string, folder, stream, streamType string, dryRun, disabled bool) error {
	var rules []importableRule

	if file != "" {
		fileRules, err := loadPrometheusRulesFromFile(file)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to load rules from file: %v", err))
		}
		output.PrintInfo(fmt.Sprintf("Loaded %d alerting rule(s) from '%s'", len(fileRules), file))
		rules = append(rules, fileRules...)
	}

	if prometheusURL != "" {
		apiRules, err := loadPrometheusRulesFromAPI(prometheusURL)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to load rules from Prometheus API: %v", err))
		}
		output.PrintInfo(fmt.Sprintf("Loaded %d alerting rule(s) from Prometheus at '%s'", len(apiRules), prometheusURL))
		rules = append(rules, apiRules...)
	}

	if len(rules) == 0 {
		output.PrintWarning("No alerting rules found to import")
		return nil
	}

	if dryRun {
		output.PrintInfo(fmt.Sprintf("Dry run: would import %d alert(s)", len(rules)))
		for _, r := range rules {
			forStr := ""
			if r.ForDuration > 0 {
				forStr = fmt.Sprintf(", for: %s", r.ForDuration)
			}
			fmt.Printf("  - %s (group: %s%s)\n    expr: %s\n", sanitizeAlertName(r.Name), r.GroupName, forStr, r.Expr)
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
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

	folderID, err := ensureFolderID(ctx, client, org, "alerts", folder)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to resolve folder '%s': %v", folder, err))
	}

	var streams []string
	if stream == "" {
		if streams, err = client.ListMetricStreamNames(ctx, org); err != nil {
			return fail(err, fmt.Sprintf("Failed to list metrics streams: %v", err))
		}
	}

	created, failed, skipped := 0, 0, 0
	for _, r := range rules {
		name := sanitizeAlertName(r.Name)

		ruleStream := stream
		if ruleStream == "" {
			ruleStream = promrule.ResolveStream(promrule.MetricCandidates(r.Expr), streams)
		}
		if ruleStream == "" {
			output.PrintWarning(fmt.Sprintf("Skipping '%s': org %s has no metrics stream yet (use --stream to override)", name, org))
			skipped++
			continue
		}

		payload, err := buildPrometheusAlertJSON(ruleStream, streamType, destinations, r, !disabled)
		if err != nil {
			output.PrintError(fmt.Sprintf("Failed to build payload for '%s': %v", name, err))
			failed++
			continue
		}

		if _, err = client.CreateAlertRaw(ctx, org, folderID, payload); err != nil {
			output.PrintError(fmt.Sprintf("Failed to create alert '%s': %v", name, err))
			failed++
			continue
		}

		output.PrintSuccess(fmt.Sprintf("Created alert '%s'", name))
		created++
	}

	output.PrintInfo(fmt.Sprintf("Import complete: %d created, %d failed, %d skipped", created, failed, skipped))
	if failed > 0 {
		return fmt.Errorf("%d alert(s) failed to import", failed)
	}
	return nil
}

func newAlertExportPrometheusCmd() *cobra.Command {
	var prometheusURL string
	var outFile string

	cmd := &cobra.Command{
		Use:   "export-prometheus",
		Short: "Export Prometheus alerting rules to a local rules YAML file",
		Long: `Fetch alerting rules from a live Prometheus instance and write them as a
standard Prometheus rules YAML file that can be reviewed, edited, and then
imported with 'o2 alert import-prometheus -f <file>'.

Reads <url>/api/v1/rules?type=alert, without authentication.`,
		Example: `  o2 alert export-prometheus --prometheus-url http://prometheus:9090 -f rules.yaml
  o2 alert export-prometheus --prometheus-url http://prometheus:9090`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if prometheusURL == "" {
				return fmt.Errorf("--prometheus-url is required")
			}
			return runAlertExportPrometheus(prometheusURL, outFile)
		},
	}

	cmd.Flags().StringVar(&prometheusURL, "prometheus-url", "", "Prometheus base URL (e.g. http://prometheus:9090)")
	cmd.Flags().StringVarP(&outFile, "output-file", "f", "prometheus-rules.yaml", "output file path")
	_ = cmd.MarkFlagRequired("prometheus-url")

	return cmd
}

func runAlertExportPrometheus(prometheusURL, outFile string) error {
	rules, err := loadPrometheusRulesFromAPI(prometheusURL)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to load rules from Prometheus: %v", err))
	}

	if len(rules) == 0 {
		output.PrintWarning("No alerting rules found")
		return nil
	}

	// Group rules back by their Prometheus group name.
	groupMap := make(map[string][]prometheusRule)
	groupOrder := []string{}
	for _, r := range rules {
		if _, seen := groupMap[r.GroupName]; !seen {
			groupOrder = append(groupOrder, r.GroupName)
		}
		forStr := formatPrometheusDuration(r.ForDuration)
		groupMap[r.GroupName] = append(groupMap[r.GroupName], prometheusRule{
			Alert:       r.Name,
			Expr:        r.Expr,
			For:         forStr,
			Labels:      r.Labels,
			Annotations: r.Annotations,
		})
	}

	var rf prometheusRuleFile
	for _, name := range groupOrder {
		rf.Groups = append(rf.Groups, prometheusRuleGroup{
			Name:  name,
			Rules: groupMap[name],
		})
	}

	data, err := yaml.Marshal(rf)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to marshal rules: %v", err))
	}

	if err := os.WriteFile(outFile, data, 0644); err != nil {
		return fail(err, fmt.Sprintf("Failed to write file: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Exported %d alerting rules to '%s'", len(rules), outFile))
	output.PrintInfo(fmt.Sprintf("Import with: o2 alert import-prometheus -f %s --destination <dest>", outFile))
	return nil
}

// --- K8s CRD output types (yaml-tagged for kubectl-compatible output) ---

type k8sAlertCRD struct {
	APIVersion string       `yaml:"apiVersion"`
	Kind       string       `yaml:"kind"`
	Metadata   k8sMetadata  `yaml:"metadata"`
	Spec       k8sAlertSpec `yaml:"spec"`
}

type k8sMetadata struct {
	Name      string `yaml:"name"`
	Namespace string `yaml:"namespace"`
}

type k8sAlertSpec struct {
	ConfigRef         k8sConfigRef        `yaml:"configRef"`
	Name              string              `yaml:"name"`
	Org               string              `yaml:"org,omitempty"`
	StreamName        string              `yaml:"streamName,omitempty"`
	StreamType        string              `yaml:"streamType,omitempty"`
	Enabled           bool                `yaml:"enabled"`
	Description       string              `yaml:"description,omitempty"`
	IsRealTime        bool                `yaml:"isRealTime"`
	FolderName        string              `yaml:"folderName,omitempty"`
	QueryCondition    k8sQueryCondition   `yaml:"queryCondition"`
	TriggerCondition  k8sTriggerCondition `yaml:"triggerCondition"`
	Destinations      []string            `yaml:"destinations"`
	ContextAttributes []k8sContextAttr    `yaml:"contextAttributes,omitempty"`
}

type k8sConfigRef struct {
	Name      string `yaml:"name"`
	Namespace string `yaml:"namespace,omitempty"`
}

type k8sQueryCondition struct {
	Type            string         `yaml:"type"`
	PromQL          string         `yaml:"promql,omitempty"`
	PromQLCondition *k8sPromQLCond `yaml:"promqlCondition,omitempty"`
}

type k8sPromQLCond struct {
	Column     string  `yaml:"column"`
	Operator   string  `yaml:"operator"`
	Value      float64 `yaml:"value"`
	IgnoreCase bool    `yaml:"ignore_case"`
}

type k8sTriggerCondition struct {
	Frequency     int64  `yaml:"frequency"`
	FrequencyType string `yaml:"frequencyType"`
	Period        int64  `yaml:"period"`
	Threshold     int64  `yaml:"threshold"`
	Operator      string `yaml:"operator"`
	Silence       int64  `yaml:"silence"`
	Timezone      string `yaml:"timezone"`
	AlignTime     bool   `yaml:"alignTime"`
}

type k8sContextAttr struct {
	Name  string `yaml:"name"`
	Key   string `yaml:"key"`
	Value string `yaml:"value"`
}

func newAlertGenerateK8sCmd() *cobra.Command {
	var file string
	var prometheusURL string
	var destinations []string
	var folder string
	var stream string
	var configRef string
	var namespace string
	var org string
	var outFile string

	cmd := &cobra.Command{
		Use:   "generate-k8s",
		Short: "Generate OpenObserveAlert CRD manifests from Prometheus alerting rules",
		Long: `Convert Prometheus alerting rules into Kubernetes OpenObserveAlert CRD YAML
manifests that can be applied with kubectl. Reads rules from a local file,
a live Prometheus instance, or both.

Recording rules are skipped. The stream is the first metric name in the
expression, or --stream; a rule with neither is skipped with a warning.
Resource names are lower-cased, with other characters replaced by '-' and cut
to 63 characters; rules whose names still collide (Disk_Full and disk_full)
get -2, -3, ... suffixes. A rule name used more than once is one OpenObserve
alert, so its documents share a resource name and a warning says so. The
output is multi-document YAML.`,
		Example: `  o2 alert generate-k8s -f rules.yaml --destination my-slack --config-ref openobserve-account
  o2 alert generate-k8s --prometheus-url http://prometheus:9090 --destination my-slack --config-ref openobserve-account
  o2 alert generate-k8s -f rules.yaml --destination my-slack --config-ref openobserve-account | kubectl apply -f -`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" && prometheusURL == "" {
				return fmt.Errorf("at least one of --file or --prometheus-url is required")
			}
			return runAlertGenerateK8s(file, prometheusURL, destinations, folder, stream, configRef, namespace, org, outFile)
		},
	}

	cmd.Flags().StringVarP(&file, "file", "f", "", "Prometheus rules YAML file")
	cmd.Flags().StringVar(&prometheusURL, "prometheus-url", "", "Prometheus base URL (e.g. http://prometheus:9090)")
	cmd.Flags().StringArrayVar(&destinations, "destination", nil, "destination name for notifications (required, repeatable)")
	cmd.Flags().StringVar(&folder, "folder", "default", "folderName in the CRD spec")
	cmd.Flags().StringVar(&stream, "stream", "", "stream name (auto-detected from PromQL if not set)")
	cmd.Flags().StringVar(&configRef, "config-ref", "openobserve-account", "name of the OpenObserveConfig resource to reference")
	cmd.Flags().StringVar(&namespace, "namespace", "o2operator", "Kubernetes namespace for the generated resources")
	cmd.Flags().StringVar(&org, "org", "", "OpenObserve organization (uses ConfigRef default if not set)")
	cmd.Flags().StringVar(&outFile, "output-file", "", "write output to file instead of stdout")
	_ = cmd.MarkFlagRequired("destination")

	return cmd
}

func runAlertGenerateK8s(file, prometheusURL string, destinations []string, folder, stream, configRef, namespace, org, outFile string) error {
	var rules []importableRule

	if file != "" {
		r, err := loadPrometheusRulesFromFile(file)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to load rules from file: %v", err))
		}
		output.PrintInfo(fmt.Sprintf("Loaded %d alerting rule(s) from '%s'", len(r), file))
		rules = append(rules, r...)
	}

	if prometheusURL != "" {
		r, err := loadPrometheusRulesFromAPI(prometheusURL)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to load rules from Prometheus: %v", err))
		}
		output.PrintInfo(fmt.Sprintf("Loaded %d alerting rule(s) from '%s'", len(r), prometheusURL))
		rules = append(rules, r...)
	}

	if len(rules) == 0 {
		output.PrintWarning("No alerting rules found")
		return nil
	}

	var docs [][]byte
	skipped := 0
	names := newResourceNames()
	generated := map[string]bool{}
	for _, r := range rules {
		streamName := stream
		if streamName == "" {
			streamName = extractStreamFromExpr(r.Expr)
		}
		if streamName == "" {
			output.PrintWarning(fmt.Sprintf("Skipping '%s': cannot detect stream name from expr (use --stream to override)", r.Name))
			skipped++
			continue
		}

		crd := buildK8sAlertCRD(r, streamName, folder, configRef, namespace, org, destinations)
		// Keyed by the server alert name, so only rules that are one OpenObserve alert share a resource name.
		crd.Metadata.Name = names.named(kindOf("alert"), crd.Spec.Name)
		if generated[crd.Spec.Name] {
			output.PrintWarning(fmt.Sprintf("alert '%s' is generated more than once; its documents share metadata.name %s, so the last one applied wins",
				crd.Spec.Name, crd.Metadata.Name))
		}
		generated[crd.Spec.Name] = true
		data, err := yaml.Marshal(crd)
		if err != nil {
			output.PrintError(fmt.Sprintf("Failed to marshal '%s': %v", r.Name, err))
			skipped++
			continue
		}
		docs = append(docs, data)
	}

	if len(docs) == 0 {
		output.PrintWarning("No manifests generated")
		return nil
	}

	// Join documents with --- separator
	var out []byte
	for _, d := range docs {
		out = append(out, []byte("---\n")...)
		out = append(out, d...)
	}

	if outFile != "" {
		if err := os.WriteFile(outFile, out, 0644); err != nil {
			return fail(err, fmt.Sprintf("Failed to write file: %v", err))
		}
		output.PrintSuccess(fmt.Sprintf("Generated %d manifest(s) → %s  (%d skipped)", len(docs), outFile, skipped))
		output.PrintInfo(fmt.Sprintf("Apply with: kubectl apply -f %s", outFile))
	} else {
		fmt.Print(string(out))
		if skipped > 0 {
			output.PrintWarning(fmt.Sprintf("%d rule(s) skipped (stream name could not be detected)", skipped))
		}
	}
	return nil
}

func buildK8sAlertCRD(r importableRule, streamName, folder, configRef, namespace, org string, destinations []string) k8sAlertCRD {
	alertName := sanitizeAlertName(r.Name)
	k8sName := crdResourceName(kindOf("alert"), r.Name)

	// The Alert CRD has no pending-period field, so `for` cannot be carried; it is never misused as the look-back.
	if r.ForDuration > 0 {
		output.PrintWarning(fmt.Sprintf("'%s': for: %s cannot be expressed on the Alert CRD; use a PrometheusRuleBinding to keep it", r.Name, r.ForDuration))
	}

	description := r.Annotations["summary"]
	if description == "" {
		description = r.Annotations["description"]
	}

	spec := k8sAlertSpec{
		ConfigRef: k8sConfigRef{
			Name:      configRef,
			Namespace: namespace,
		},
		Name:         alertName,
		Org:          org,
		StreamName:   streamName,
		StreamType:   "metrics",
		Enabled:      true,
		IsRealTime:   false,
		FolderName:   folder,
		Description:  description,
		Destinations: destinations,
		QueryCondition: k8sQueryCondition{
			Type:   "promql",
			PromQL: r.Expr,
			PromQLCondition: &k8sPromQLCond{
				Column:     "value",
				Operator:   ">=",
				Value:      promrule.FireForEverySeries,
				IgnoreCase: false,
			},
		},
		TriggerCondition: k8sTriggerCondition{
			Frequency:     5,
			FrequencyType: "minutes",
			Period:        1,
			Threshold:     1,
			Operator:      ">=",
			Silence:       30,
			Timezone:      "UTC",
			AlignTime:     false,
		},
	}

	for k, v := range r.Labels {
		spec.ContextAttributes = append(spec.ContextAttributes, k8sContextAttr{
			Name:  k,
			Key:   k,
			Value: v,
		})
	}

	return k8sAlertCRD{
		APIVersion: "openobserve.ai/v1alpha1",
		Kind:       "Alert",
		Metadata: k8sMetadata{
			Name:      k8sName,
			Namespace: namespace,
		},
		Spec: spec,
	}
}

// toK8sName converts a name to a Kubernetes resource name: lowercase letters, digits and inner hyphens, at most 63 characters
func toK8sName(name string) string {
	re := regexp.MustCompile(`[^a-z0-9-]`)
	k8s := re.ReplaceAllString(strings.ToLower(name), "-")
	k8s = regexp.MustCompile(`-+`).ReplaceAllString(k8s, "-")
	k8s = strings.Trim(k8s, "-")
	if len(k8s) > 63 {
		// A cut can end on a hyphen, which a Kubernetes name may not.
		k8s = strings.TrimRight(k8s[:63], "-")
	}
	return k8s
}

func loadPrometheusRulesFromFile(file string) ([]importableRule, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	var rf prometheusRuleFile
	if err := yaml.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("failed to parse YAML: %w", yamlFileError(file, data, err))
	}

	var rules []importableRule
	for _, group := range rf.Groups {
		for _, r := range group.Rules {
			if r.Alert == "" {
				continue // skip recording rules
			}
			forDuration, err := parsePrometheusDuration(r.For)
			if err != nil {
				return nil, fmt.Errorf("alert rule %q in group %q: for: %w", r.Alert, group.Name, err)
			}
			rules = append(rules, importableRule{
				Name:        r.Alert,
				Expr:        r.Expr,
				ForDuration: forDuration,
				Labels:      r.Labels,
				Annotations: r.Annotations,
				GroupName:   group.Name,
			})
		}
	}
	return rules, nil
}

func loadPrometheusRulesFromAPI(baseURL string) ([]importableRule, error) {
	url := strings.TrimRight(baseURL, "/") + "/api/v1/rules?type=alert"

	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Get(url) //nolint:noctx
	if err != nil {
		return nil, fmt.Errorf("failed to fetch rules from %s: %w", url, err)
	}
	defer resp.Body.Close()

	// It sends no credentials, so redirects are followed, but the body is bounded like the OpenObserve client's.
	const maxRulesResponse = 64 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRulesResponse+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}
	if len(body) > maxRulesResponse {
		return nil, fmt.Errorf("the Prometheus rules response from %s is larger than %d bytes", url, maxRulesResponse)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the Prometheus API returned status %d: %s", resp.StatusCode, string(body))
	}

	var apiResp prometheusAPIResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode Prometheus API response: %w", err)
	}
	if apiResp.Status != "success" {
		return nil, fmt.Errorf("the Prometheus API returned status %s", apiResp.Status)
	}

	var rules []importableRule
	for _, group := range apiResp.Data.Groups {
		for _, r := range group.Rules {
			if r.Type != "alerting" {
				continue
			}
			rules = append(rules, importableRule{
				Name:        r.Name,
				Expr:        r.Query,
				ForDuration: time.Duration(math.Round(r.Duration * float64(time.Second))),
				Labels:      r.Labels,
				Annotations: r.Annotations,
				GroupName:   group.Name,
			})
		}
	}
	return rules, nil
}

// buildPrometheusAlertJSON translates one rule through pkg/promrule, the same path the operator uses.
func buildPrometheusAlertJSON(stream, streamType string, destinations []string, r importableRule, enabled bool) ([]byte, error) {
	res := promrule.Translate(promrule.Source{Name: r.GroupName}, []promrule.RuleGroup{{
		Name: r.GroupName,
		Rules: []promrule.Rule{{
			Alert:       r.Name,
			Expr:        promrule.Expr(r.Expr),
			For:         formatPrometheusDuration(r.ForDuration),
			Labels:      r.Labels,
			Annotations: r.Annotations,
		}},
	}}, promrule.Options{Destinations: destinations, Enabled: enabled, PerSeries: true})
	for _, w := range res.Warnings {
		output.PrintWarning(w.String())
	}
	if len(res.Failures) > 0 {
		return nil, fmt.Errorf("%s", res.Failures[0].Message)
	}
	payload := res.Alerts[0].Payload
	payload.Name = sanitizeAlertName(r.Name)
	payload.StreamName = stream
	payload.StreamType = streamType
	return json.Marshal(payload)
}

// extractStreamFromExpr returns the first metric name a PromQL expression selects.
func extractStreamFromExpr(expr string) string {
	if c := promrule.MetricCandidates(expr); len(c) > 0 {
		return c[0]
	}
	return ""
}

// sanitizeAlertName replaces characters not allowed in OpenObserve alert names with underscores.
func sanitizeAlertName(name string) string {
	return promAlertNameRe.ReplaceAllString(name, "_")
}

// formatPrometheusDuration formats a duration into a compact Prometheus-style string (e.g. 10m, 1h30m, 1s500ms).
func formatPrometheusDuration(d time.Duration) string {
	if d == 0 {
		return ""
	}
	var b strings.Builder
	for _, u := range []struct {
		unit   time.Duration
		suffix string
	}{{time.Hour, "h"}, {time.Minute, "m"}, {time.Second, "s"}, {time.Millisecond, "ms"}} {
		if n := d / u.unit; n > 0 {
			fmt.Fprintf(&b, "%d%s", n, u.suffix)
			d -= n * u.unit
		}
	}
	if b.Len() == 0 {
		return "0s"
	}
	return b.String()
}

// parsePrometheusDuration parses a Prometheus duration such as "10m", "1h30m" or "1d"; empty means none
func parsePrometheusDuration(s string) (time.Duration, error) {
	if s == "" || s == "0" {
		return 0, nil
	}
	// Prometheus's grammar: each unit at most once, largest first, with nothing left over.
	m := promDurationRe.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("not a valid duration string: %q", s)
	}
	units := []time.Duration{365 * 24 * time.Hour, 7 * 24 * time.Hour, 24 * time.Hour, time.Hour, time.Minute, time.Second, time.Millisecond}
	var total time.Duration
	for i, unit := range units {
		if m[i+1] == "" {
			continue
		}
		n, err := strconv.ParseInt(m[i+1], 10, 64)
		if err != nil || n > math.MaxInt64/int64(unit) || total > math.MaxInt64-time.Duration(n)*unit {
			return 0, fmt.Errorf("duration out of range: %q", s)
		}
		total += time.Duration(n) * unit
	}
	return total, nil
}

// runAlertDeleteWithFolder deletes the target alert by name or ID, confined to folderFlag or else the file's folder when either is set
func runAlertDeleteWithFolder(target deleteTarget, folderFlag string) error {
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
	alertName := target.name
	folderName, err := fileFolderRef(ctx, client, org, "alerts", folderFlag, target.folders...)
	if err != nil {
		return fail(err, err.Error())
	}

	alert, err := lookupAlert(ctx, client, org, alertName, folderName)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get alert: %v", err))
	}
	if alert == nil {
		return fail(fmt.Errorf("alert not found"), alertNotFoundMessage(alertName, folderName))
	}

	err = client.DeleteAlertWithFolder(ctx, org, alert.AlertID, alert.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to delete alert: %v", err))
	}

	output.PrintSuccess(fmt.Sprintf("Alert '%s' (ID: %s) deleted successfully", alert.Name, alert.AlertID))
	return nil
}

// lookupAlert finds the alert whose ID or name is ref, in folderRef when given, else anywhere in org; nil if absent
func lookupAlert(ctx context.Context, client *openobserve.Client, org, ref, folderRef string) (*openobserve.AlertListItem, error) {
	if folderRef != "" {
		folderID, err := requireFolderID(ctx, client, org, "alerts", folderRef)
		if err != nil {
			return nil, err
		}
		list, err := client.ListAlertsWithFolder(org, folderID)
		if err != nil {
			return nil, fmt.Errorf("failed to list alerts in folder '%s': %w", folderID, err)
		}
		return matchAlert(list.List, ref, folderID)
	}

	var all []openobserve.AlertListItem
	list, err := client.ListAlerts(org)
	switch {
	case err == nil:
		for _, a := range list.List {
			if a.AlertID == ref {
				found := a
				return &found, nil
			}
		}
		all = list.List
	case !strings.Contains(err.Error(), "status 403"):
		return nil, fmt.Errorf("failed to list alerts: %w", err)
	}

	// The org-wide list omits alerts reachable only through a folder grant, so a name is never judged absent or unique without every folder.
	folderAlerts, err := listAlertsByFolder(ctx, client, org)
	if err != nil {
		return nil, err
	}
	return matchAlert(mergeAlertLists(all, folderAlerts), ref, "")
}

// listAlertsByFolder lists the alerts of every alert folder the caller can see; any listing error is returned
func listAlertsByFolder(ctx context.Context, client *openobserve.Client, org string) ([]openobserve.AlertListItem, error) {
	folders, err := client.ListFolders(ctx, org, "alerts")
	if err != nil {
		return nil, fmt.Errorf("failed to list alert folders: %w", err)
	}
	if !hasFolder(folders, "default") {
		folders = append(folders, openobserve.FolderResponse{FolderID: "default", Name: "default"})
	}
	var all []openobserve.AlertListItem
	for _, f := range folders {
		folderList, err := client.ListAlertsWithFolder(org, f.FolderID)
		if err != nil {
			return nil, fmt.Errorf("failed to list alerts in folder '%s': %w", f.FolderID, err)
		}
		for _, a := range folderList.List {
			if a.FolderID == "" {
				a.FolderID = f.FolderID
			}
			all = append(all, a)
		}
	}
	return all, nil
}

// listAllAlerts lists the organization's alerts: the organization-wide list, unless refused, merged with every folder's
func listAllAlerts(ctx context.Context, client *openobserve.Client, org string) ([]openobserve.AlertListItem, error) {
	var all []openobserve.AlertListItem
	list, err := client.ListAlerts(org)
	switch {
	case err == nil:
		all = list.List
	case !strings.Contains(err.Error(), "status 403"):
		return nil, err
	}
	// The organization-wide list omits alerts reachable only through a folder grant.
	byFolder, err := listAlertsByFolder(ctx, client, org)
	if err != nil {
		return nil, err
	}
	return mergeAlertLists(all, byFolder), nil
}

// mergeAlertLists joins alert lists, keeping one entry per alert ID and preferring the one that knows its folder
func mergeAlertLists(lists ...[]openobserve.AlertListItem) []openobserve.AlertListItem {
	index := map[string]int{}
	var out []openobserve.AlertListItem
	for _, list := range lists {
		for _, a := range list {
			i, seen := index[a.AlertID]
			switch {
			case !seen:
				index[a.AlertID] = len(out)
				out = append(out, a)
			case out[i].FolderID == "" && a.FolderID != "":
				out[i] = a
			}
		}
	}
	return out
}

// matchAlert prefers an ID match, then a unique name match; a name found in several folders is an error
func matchAlert(alerts []openobserve.AlertListItem, ref, folderID string) (*openobserve.AlertListItem, error) {
	var byName []openobserve.AlertListItem
	for _, a := range alerts {
		if a.FolderID == "" {
			a.FolderID = folderID
		}
		if a.AlertID == ref {
			found := a
			return &found, nil
		}
		if a.Name == ref {
			byName = append(byName, a)
		}
	}
	switch len(byName) {
	case 0:
		return nil, nil
	case 1:
		return &byName[0], nil
	default:
		folders := make([]string, 0, len(byName))
		for _, a := range byName {
			folders = append(folders, a.FolderID)
		}
		return nil, fmt.Errorf("alert name '%s' exists in folders %v; pass --folder or the alert ID", ref, folders)
	}
}

func hasFolder(folders []openobserve.FolderResponse, folderID string) bool {
	for _, f := range folders {
		if f.FolderID == folderID {
			return true
		}
	}
	return false
}

// alertNotFoundMessage explains a failed alert lookup
func alertNotFoundMessage(ref, folderRef string) string {
	if folderRef != "" {
		return fmt.Sprintf("Alert '%s' not found in folder '%s'", ref, folderRef)
	}
	return fmt.Sprintf("Alert '%s' not found (if it is in a folder you can only reach through a folder grant, pass --folder)", ref)
}

// setAlertFolderID makes the body's folder_id match the ?folder= query, which the server requires
func setAlertFolderID(rawJSON []byte, folderID string) ([]byte, error) {
	var body map[string]interface{}
	dec := json.NewDecoder(bytes.NewReader(rawJSON))
	// UseNumber keeps large integers such as timestamps exact through the round trip.
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		return nil, fmt.Errorf("alert file is not a JSON object: %w", err)
	}
	if body == nil {
		return nil, fmt.Errorf("alert file is not a JSON object: it holds null")
	}
	body["folder_id"] = folderID
	return json.Marshal(body)
}
