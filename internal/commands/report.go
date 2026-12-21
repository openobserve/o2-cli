package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// reportServerKeys are fields a report read from the server carries but a write does not take
var reportServerKeys = []string{"last_run_at", "last_run_status", "last_run_error", "next_run_at", "createdAt", "updatedAt", "lastEditedBy"}

func newReportCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "report",
		Short: "Manage scheduled dashboard reports",
		Long:  longReport,
	}
	cmd.AddCommand(newReportListCmd())
	cmd.AddCommand(newReportGetCmd())
	cmd.AddCommand(newReportCreateCmd())
	cmd.AddCommand(newReportUpdateCmd())
	cmd.AddCommand(newReportDeleteCmd())
	return cmd
}

func newReportListCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List reports",
		Example: `  o2 report list --folder weekly -o json`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReportList(folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "only reports in this reports folder (name or ID); default: every folder")
	return cmd
}

func newReportGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <report-id-or-name>",
		Short: "Show a report",
		Long: `Show a report, given by ID or by name. Names are unique only within a folder,
so pass --folder when the name is used in several.`,
		Example: `  o2 report get weekly-errors -o json
  o2 report get 3NipTm7LklT8mNL4RAgBKdbRhaI`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReportGet(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "reports folder (name or ID) to look for the report in")
	return cmd
}

func newReportCreateCmd() *cobra.Command {
	var file, folder string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a report from raw API JSON",
		Long:  longReportCreate,
		Example: `  o2 report create -f report.json
  o2 report create -f report.json --folder weekly`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReportCreate(file, folder)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "report as raw API JSON (required)")
	cmd.Flags().StringVar(&folder, "folder", "", "reports folder (name or ID) to create it in, created when missing; default: default")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newReportUpdateCmd() *cobra.Command {
	var file, folder, toFolder string
	cmd := &cobra.Command{
		Use:   "update <report-id-or-name>",
		Short: "Replace a report from raw API JSON, keeping its ID",
		Long: `Replace a report with the file's definition. The report keeps its ID; give the
whole report, as 'o2 report get -o json' prints it, not only the fields to
change. --to-folder moves it to another reports folder, which must exist.`,
		Example: `  o2 report update weekly-errors -f report.json
  o2 report update 3NipTm7LklT8mNL4RAgBKdbRhaI -f report.json --to-folder archive`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReportUpdate(args[0], folder, toFolder, file)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "report as raw API JSON (required)")
	cmd.Flags().StringVar(&folder, "folder", "", "reports folder (name or ID) to look for the report in")
	cmd.Flags().StringVar(&toFolder, "to-folder", "", "reports folder (name or ID) to move the report to")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newReportDeleteCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:     "delete <report-id-or-name>",
		Short:   "Delete a report",
		Example: `  o2 report delete weekly-errors --folder weekly`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runReportDelete(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "reports folder (name or ID) to look for the report in")
	return cmd
}

func runReportList(folder string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	folderID, err := reportFolderID(ctx, s, folder)
	if err != nil {
		return err
	}
	reports, err := s.client.ListReports(ctx, s.org, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list reports: %v", err))
	}
	if len(reports) == 0 {
		output.PrintWarning("No reports found")
		return nil
	}
	if printed, err := printAPIObject(reports); printed || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "REPORT_ID\tNAME\tFOLDER\tENABLED\tCACHE_ONLY")
	for _, r := range reports {
		fmt.Fprintf(w, "%s\t%s\t%s\t%t\t%t\n", r.ReportID, r.Name, r.FolderName, r.Enabled, r.IsCached)
	}
	return nil
}

func runReportGet(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupReport(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	report, err := s.client.GetReportRaw(ctx, s.org, item.ReportID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get report: %v", err))
	}
	if report == nil {
		return fail(errors.New("not found"), fmt.Sprintf("report '%s' not found", ref))
	}
	if printed, err := output.PrintObject(report, outputFormat); printed || err != nil {
		return err
	}
	dashboards, _ := report["dashboards"].([]interface{})
	destinations, _ := report["destinations"].([]interface{})
	fmt.Fprintf(output.Stdout, "ID:            %s\nName:          %s\nFolder:        %s\nEnabled:       %v\nDashboards:    %d\nRecipients:    %d\n",
		item.ReportID, item.Name, item.FolderName, report["enabled"], len(dashboards), len(destinations))
	if freq, ok := report["frequency"].(map[string]interface{}); ok {
		fmt.Fprintf(output.Stdout, "Frequency:     every %v %v\n", freq["interval"], freq["type"])
	}
	return nil
}

func runReportCreate(file, folder string) error {
	body, name, err := readReportFile(file)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	folderID := "default"
	if folder != "" {
		if folderID, err = ensureFolderID(ctx, s.client, s.org, "reports", folder); err != nil {
			return fail(err, fmt.Sprintf("Failed to resolve folder: %v", err))
		}
	}
	payload, err := reportPayload(body, s.org, true)
	if err != nil {
		return err
	}
	if err := s.client.CreateReportRaw(ctx, s.org, folderID, payload); err != nil {
		return fail(err, fmt.Sprintf("Failed to create report '%s': %v", name, err))
	}
	// The server answers a create without the new report's ID.
	msg := fmt.Sprintf("Report '%s' created in folder '%s'", name, folderID)
	if list, err := s.client.ListReports(ctx, s.org, folderID); err == nil {
		for _, r := range list {
			if r.Name == name {
				msg += " with ID " + r.ReportID
			}
		}
	}
	output.PrintSuccess(msg)
	return nil
}

func runReportUpdate(ref, folder, toFolder, file string) error {
	body, name, err := readReportFile(file)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupReport(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	moveTo := ""
	if toFolder != "" {
		if moveTo, err = requireFolderID(ctx, s.client, s.org, "reports", toFolder); err != nil {
			return fail(err, fmt.Sprintf("Failed to resolve folder: %v", err))
		}
		if moveTo == item.FolderID {
			moveTo = ""
		}
	}
	payload, err := reportPayload(body, s.org, false)
	if err != nil {
		return err
	}
	if err := s.client.UpdateReportRaw(ctx, s.org, item.ReportID, moveTo, payload); err != nil {
		return fail(err, fmt.Sprintf("Failed to update report '%s': %v", item.Name, err))
	}
	msg := fmt.Sprintf("Report '%s' (ID %s) updated", name, item.ReportID)
	if moveTo != "" {
		msg += " and moved to folder '" + moveTo + "'"
	}
	output.PrintSuccess(msg)
	return nil
}

func runReportDelete(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	item, err := lookupReport(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.DeleteReport(ctx, s.org, item.ReportID); err != nil {
		return fail(err, fmt.Sprintf("Failed to delete report '%s': %v", item.Name, err))
	}
	output.PrintSuccess(fmt.Sprintf("Report '%s' (ID %s) deleted", item.Name, item.ReportID))
	return nil
}

// reportFolderID resolves a reports folder name or ID, "" for every folder
func reportFolderID(ctx context.Context, s *session, folder string) (string, error) {
	if folder == "" {
		return "", nil
	}
	id, err := requireFolderID(ctx, s.client, s.org, "reports", folder)
	if err != nil {
		return "", fail(err, fmt.Sprintf("Failed to resolve folder: %v", err))
	}
	return id, nil
}

// lookupReport finds a report by ID, else by name, in --folder or every folder; a name in several folders is an error
func lookupReport(ctx context.Context, s *session, ref, folder string) (*openobserve.ReportListItem, error) {
	folderID, err := reportFolderID(ctx, s, folder)
	if err != nil {
		return nil, err
	}
	// Listing first avoids asking for a made-up ID, which Enterprise answers with a 403.
	list, err := s.client.ListReports(ctx, s.org, folderID)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to list reports: %v", err))
	}
	var named []openobserve.ReportListItem
	for i := range list {
		if list[i].ReportID == ref {
			return &list[i], nil
		}
		if list[i].Name == ref {
			named = append(named, list[i])
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("report '%s' not found", ref))
	case 1:
		return &named[0], nil
	}
	var folders []string
	for _, r := range named {
		folders = append(folders, r.FolderName)
	}
	return nil, fmt.Errorf("reports named '%s' are in folders %s; pass --folder or the report ID", ref, strings.Join(folders, ", "))
}

// readReportFile reads a raw report and its name
func readReportFile(file string) (map[string]interface{}, string, error) {
	data, err := readManifestFile(file)
	if err != nil {
		return nil, "", err
	}
	var body map[string]interface{}
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, "", fmt.Errorf("%s is not a report JSON object: %w", file, err)
	}
	name, _ := body["name"].(string)
	if name == "" {
		return nil, "", fmt.Errorf("%s has no name", file)
	}
	return body, name, nil
}

// reportPayload is the body sent for a report: the target organization, without the fields the server keeps; a
// created report belongs to the CLI's user, not to the file's owner
func reportPayload(body map[string]interface{}, org string, create bool) ([]byte, error) {
	out := make(map[string]interface{}, len(body))
	for k, v := range body {
		out[k] = v
	}
	for _, k := range reportServerKeys {
		delete(out, k)
	}
	if create {
		delete(out, "owner")
	}
	// The server requires orgId and binds the report to the organization in the URL anyway.
	out["orgId"] = org
	return json.Marshal(out)
}
