package output

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"gopkg.in/yaml.v3"
)

// Stdout receives command results and Stderr receives messages, so -o json|yaml output stays machine-readable.
var (
	Stdout io.Writer = os.Stdout
	Stderr io.Writer = os.Stderr
)

// MessageFilter rewrites every message line before it is printed, so server replies are guarded at the one place they leave
var MessageFilter func(string) string

// PrintDashboards formats and prints dashboard list
func PrintDashboards(dashboards interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(dashboards)
	case "yaml":
		return printYAML(dashboards)
	case "table", "wide":
		return printDashboardTable(dashboards, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintAlerts formats and prints alert list
func PrintAlerts(alerts interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(alerts)
	case "yaml":
		return printYAML(alerts)
	case "table", "wide":
		return printAlertTable(alerts, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintPipelines formats and prints pipeline list
func PrintPipelines(pipelines interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(pipelines)
	case "yaml":
		return printYAML(pipelines)
	case "table", "wide":
		return printPipelineTable(pipelines, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintFunctions formats and prints function list
func PrintFunctions(functions interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(functions)
	case "yaml":
		return printYAML(functions)
	case "table", "wide":
		return printFunctionTable(functions, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintDestinations formats and prints destination list
func PrintDestinations(destinations interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(destinations)
	case "yaml":
		return printYAML(destinations)
	case "table", "wide":
		return printDestinationTable(destinations, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintTemplates formats and prints template list
func PrintTemplates(templates interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(templates)
	case "yaml":
		return printYAML(templates)
	case "table", "wide":
		return printTemplateTable(templates, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintOrganizations formats and prints organization list
func PrintOrganizations(orgs interface{}, format string) error {
	switch format {
	case "json":
		return printJSON(orgs)
	case "yaml":
		return printYAML(orgs)
	case "table", "wide":
		return printOrganizationTable(orgs, format == "wide")
	default:
		return fmt.Errorf("unsupported output format: %s", format)
	}
}

// PrintObject prints data for -o json|yaml and returns false for table formats, which the caller renders
func PrintObject(data interface{}, format string) (bool, error) {
	switch format {
	case "json":
		return true, printJSON(data)
	case "yaml":
		return true, printYAML(data)
	default:
		return false, nil
	}
}

// PrintSuccess prints a success message
func PrintSuccess(message string) {
	fmt.Fprintf(Stderr, "✅ %s\n", filtered(message))
}

// PrintError prints an error message
func PrintError(message string) {
	fmt.Fprintf(Stderr, "❌ Error: %s\n", filtered(message))
}

// PrintWarning prints a warning message
func PrintWarning(message string) {
	fmt.Fprintf(Stderr, "⚠️  Warning: %s\n", filtered(message))
}

// PrintInfo prints an informational message
func PrintInfo(message string) {
	fmt.Fprintf(Stderr, "ℹ️  %s\n", filtered(message))
}

// Internal helpers

// orDash is a table cell for a value the server may not report
func orDash(v string) string {
	if v == "" {
		return "-"
	}
	return v
}

func filtered(message string) string {
	if MessageFilter == nil {
		return message
	}
	return MessageFilter(message)
}

func printJSON(data interface{}) error {
	encoder := json.NewEncoder(Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(data)
}

func printYAML(data interface{}) error {
	encoder := yaml.NewEncoder(Stdout)
	defer encoder.Close()
	return encoder.Encode(yamlNumbers(data))
}

// yamlNumbers turns each json.Number into a YAML number node, since yaml.v3 would print it as a quoted string
func yamlNumbers(v interface{}) interface{} {
	switch t := v.(type) {
	case json.Number:
		tag := "!!int"
		if strings.ContainsAny(t.String(), ".eE") {
			tag = "!!float"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: t.String()}
	case map[string]interface{}:
		out := make(map[string]interface{}, len(t))
		for k, e := range t {
			out[k] = yamlNumbers(e)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(t))
		for i, e := range t {
			out[i] = yamlNumbers(e)
		}
		return out
	default:
		return v
	}
}

func printDashboardTable(data interface{}, wide bool) error {
	dashboards, ok := data.([]DashboardItem)
	if !ok {
		return fmt.Errorf("invalid data type for dashboard table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "ID\tTITLE\tFOLDER\tORG\tCREATED\tOWNER")
		for _, d := range dashboards {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
				d.DashboardID, d.Title, d.FolderName, d.Org, d.Created, d.Owner)
		}
	} else {
		fmt.Fprintln(w, "ID\tTITLE\tFOLDER\tCREATED")
		for _, d := range dashboards {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				d.DashboardID, d.Title, d.FolderName, d.Created)
		}
	}

	return nil
}

func printAlertTable(data interface{}, wide bool) error {
	alerts, ok := data.([]AlertItem)
	if !ok {
		return fmt.Errorf("invalid data type for alert table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "ALERT_ID\tNAME\tFOLDER\tQUERY_TYPE\tENABLED\tREALTIME\tFREQ\tPERIOD\tOWNER\tSTATE\tLAST_TRIGGERED")
		for _, a := range alerts {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%v\t%v\t%dm\t%dm\t%s\t%s\t%s\n",
				a.AlertID, a.Name, a.FolderName, a.QueryType, a.Enabled, a.IsRealTime,
				a.Frequency, a.Period, a.Owner, orDash(a.State), orDash(a.LastTriggered))
		}
	} else {
		fmt.Fprintln(w, "ALERT_ID\tNAME\tFOLDER\tQUERY_TYPE\tENABLED\tSTATE\tLAST_TRIGGERED")
		for _, a := range alerts {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%v\t%s\t%s\n",
				a.AlertID, a.Name, a.FolderName, a.QueryType, a.Enabled, orDash(a.State), orDash(a.LastTriggered))
		}
	}

	return nil
}

func printPipelineTable(data interface{}, wide bool) error {
	pipelines, ok := data.([]PipelineItem)
	if !ok {
		return fmt.Errorf("invalid data type for pipeline table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "NAME\tSTREAM_TYPE\tENABLED\tDESCRIPTION\tCREATED")
		for _, p := range pipelines {
			fmt.Fprintf(w, "%s\t%s\t%v\t%s\t%s\n",
				p.Name, p.StreamType, p.Enabled, p.Description, p.Created)
		}
	} else {
		fmt.Fprintln(w, "NAME\tSTREAM_TYPE\tENABLED")
		for _, p := range pipelines {
			fmt.Fprintf(w, "%s\t%s\t%v\n", p.Name, p.StreamType, p.Enabled)
		}
	}

	return nil
}

func printFunctionTable(data interface{}, wide bool) error {
	functions, ok := data.([]FunctionItem)
	if !ok {
		return fmt.Errorf("invalid data type for function table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "NAME\tSTREAM_TYPE\tDESCRIPTION\tCREATED")
		for _, f := range functions {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				f.Name, f.StreamType, f.Description, f.Created)
		}
	} else {
		fmt.Fprintln(w, "NAME\tSTREAM_TYPE")
		for _, f := range functions {
			fmt.Fprintf(w, "%s\t%s\n", f.Name, f.StreamType)
		}
	}

	return nil
}

func printDestinationTable(data interface{}, wide bool) error {
	destinations, ok := data.([]DestinationItem)
	if !ok {
		return fmt.Errorf("invalid data type for destination table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "NAME\tTYPE\tCATEGORY\tTEMPLATE")
		for _, d := range destinations {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
				d.Name, d.Type, d.Category, d.Template)
		}
	} else {
		fmt.Fprintln(w, "NAME\tTYPE\tCATEGORY")
		for _, d := range destinations {
			fmt.Fprintf(w, "%s\t%s\t%s\n", d.Name, d.Type, d.Category)
		}
	}

	return nil
}

func printTemplateTable(data interface{}, wide bool) error {
	templates, ok := data.([]TemplateItem)
	if !ok {
		return fmt.Errorf("invalid data type for template table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "NAME\tIS_BODY\tCATEGORY")
		for _, t := range templates {
			fmt.Fprintf(w, "%s\t%v\t%s\n", t.Name, t.IsBody, t.Category)
		}
	} else {
		fmt.Fprintln(w, "NAME\tIS_BODY")
		for _, t := range templates {
			fmt.Fprintf(w, "%s\t%v\n", t.Name, t.IsBody)
		}
	}

	return nil
}

func printOrganizationTable(data interface{}, wide bool) error {
	orgs, ok := data.([]OrganizationItem)
	if !ok {
		return fmt.Errorf("invalid data type for organization table")
	}

	w := tabwriter.NewWriter(Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()

	if wide {
		fmt.Fprintln(w, "ID\tIDENTIFIER\tNAME\tTYPE\tUSER_EMAIL")
		for _, o := range orgs {
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n",
				o.ID, o.Identifier, o.Name, o.Type, o.UserEmail)
		}
	} else {
		fmt.Fprintln(w, "ID\tIDENTIFIER\tNAME\tTYPE")
		for _, o := range orgs {
			fmt.Fprintf(w, "%d\t%s\t%s\t%s\n",
				o.ID, o.Identifier, o.Name, o.Type)
		}
	}

	return nil
}

// Data types for output formatting

type DashboardItem struct {
	DashboardID string `json:"dashboard_id" yaml:"dashboard_id"`
	Title       string `json:"title" yaml:"title"`
	FolderName  string `json:"folder_name" yaml:"folder_name"`
	Org         string `json:"org,omitempty" yaml:"org,omitempty"`
	Created     string `json:"created" yaml:"created"`
	Owner       string `json:"owner,omitempty" yaml:"owner,omitempty"`
}

type AlertItem struct {
	AlertID     string `json:"alert_id" yaml:"alert_id"`
	Name        string `json:"name" yaml:"name"`
	FolderID    string `json:"folder_id" yaml:"folder_id"`
	FolderName  string `json:"folder_name" yaml:"folder_name"`
	Owner       string `json:"owner,omitempty" yaml:"owner,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	QueryType   string `json:"query_type" yaml:"query_type"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	IsRealTime  bool   `json:"is_realtime" yaml:"is_realtime"`
	Frequency   int64  `json:"frequency,omitempty" yaml:"frequency,omitempty"`
	Period      int64  `json:"period,omitempty" yaml:"period,omitempty"`
	// State is the outcome of the alert's last evaluation as the operator reads it back; empty when unknown
	State string `json:"state,omitempty" yaml:"state,omitempty"`
	// LastTriggered is when the alert last fired, RFC 3339 in UTC
	LastTriggered string `json:"last_triggered,omitempty" yaml:"last_triggered,omitempty"`
}

type PipelineItem struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	StreamType  string `json:"stream_type" yaml:"stream_type"`
	Enabled     bool   `json:"enabled" yaml:"enabled"`
	Created     string `json:"created,omitempty" yaml:"created,omitempty"`
}

type FunctionItem struct {
	Name        string `json:"name" yaml:"name"`
	StreamType  string `json:"stream_type,omitempty" yaml:"stream_type,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
	Created     string `json:"created,omitempty" yaml:"created,omitempty"`
}

type DestinationItem struct {
	Name     string `json:"name" yaml:"name"`
	Type     string `json:"type" yaml:"type"`
	Category string `json:"category,omitempty" yaml:"category,omitempty"`
	Template string `json:"template,omitempty" yaml:"template,omitempty"`
}

type TemplateItem struct {
	Name     string `json:"name" yaml:"name"`
	IsBody   bool   `json:"is_body" yaml:"is_body"`
	Category string `json:"category,omitempty" yaml:"category,omitempty"`
}

type OrganizationItem struct {
	ID          int64  `json:"id" yaml:"id"`
	Identifier  string `json:"identifier" yaml:"identifier"`
	Name        string `json:"name" yaml:"name"`
	Type        string `json:"type" yaml:"type"`
	UserEmail   string `json:"user_email,omitempty" yaml:"user_email,omitempty"`
	IngestToken string `json:"ingest_token,omitempty" yaml:"ingest_token,omitempty"`
}
