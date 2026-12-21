package commands

import (
	"bytes"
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

// session is a loaded profile, its client and the resolved organization
type session struct {
	client *openobserve.Client
	org    string
}

func newAlertMoveCmd() *cobra.Command {
	var toFolder, fromFolder string
	cmd := &cobra.Command{
		Use:   "move <alert-name-or-id>",
		Short: "Move an alert to another folder, keeping its ID",
		Long: `Move an alert to another alert folder. The alert keeps its ID, history and
settings; only its folder changes.

--to-folder takes a folder name or ID and must already exist. The alert is
found by name or ID like 'o2 alert get'; pass --folder when the name exists in
several folders.`,
		Example: `  o2 alert move high-error-rate --to-folder platform
  o2 alert move 3NdsTxWt4WZfdK4wBKxdIVXJqjt --to-folder 7123abc`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertMove(args[0], fromFolder, toFolder)
		},
	}
	cmd.Flags().StringVar(&toFolder, "to-folder", "", "destination folder name or ID (required)")
	cmd.Flags().StringVar(&fromFolder, "folder", "", "folder to look for the alert in")
	_ = cmd.MarkFlagRequired("to-folder")
	return cmd
}

func newAlertValidateCompositeCmd() *cobra.Command {
	var file, compositeID string
	cmd := &cobra.Command{
		Use:   "validate-composite",
		Short: "Check a composite alert expression on the server without saving anything",
		Long: `Send a composite alert condition to the server, which parses the expression
and resolves the alerts it names, and print the result. Nothing is saved.

The file is JSON: either the composite_condition object, for example
{"expression": "{<alert-id>} && !{<alert-id>}"}, or a whole composite alert
body that contains one. Operands are alert IDs in braces; the operators are
&&, || and !, and an expression names 2 to 10 distinct alerts. The command
exits 1 when the server reports the condition as not valid.`,
		Example: `  o2 alert validate-composite -f expression.json
  o2 alert validate-composite -f composite-alert.json --composite-id 3NdsTxWt4WZfdK4wBKxdIVXJqjt -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertValidateComposite(file, compositeID)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "JSON file with a composite_condition (required)")
	cmd.Flags().StringVar(&compositeID, "composite-id", "", "ID of the composite being edited, so it is not reported as referring to itself")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newAlertReferencesCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "references <alert-name-or-id>",
		Short: "List the composite alerts that use an alert as a child",
		Long: `List the composite alerts whose expression refers to the alert. The server
refuses to delete an alert that a composite still uses.

Composites the account may not read are only counted, so an empty list with a
non-zero hidden count is not proof that nothing refers to the alert.`,
		Example: `  o2 alert references high-error-rate
  o2 alert references 3NdsTxWt4WZfdK4wBKxdIVXJqjt -o json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAlertReferences(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "folder to look for the alert in")
	return cmd
}

func newRumTokenCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "rum-token",
		Short: "Read the RUM token of the signed-in user",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "get",
		Short: "Print the signed-in user's RUM token for the organization",
		Long: `Print the RUM token that browser Real User Monitoring sends to the
organization. The server returns only the token of the user the CLI signs in
as, never another user's. The token is a credential: keep it out of logs.`,
		Example: `  o2 rum-token get
  o2 rum-token get --org team-a -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runRumTokenGet()
		},
	})
	return cmd
}

func openSession(ctx context.Context) (*session, error) {
	prof, err := loadProfile()
	if err != nil {
		return nil, err
	}
	client := newClient(prof)
	org, err := resolveOrg(ctx, client, prof.Organization)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to resolve organization: %v", err))
	}
	return &session{client: client, org: org}, nil
}

func runAlertMove(ref, fromFolder, toFolder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	alert, err := lookupAlert(ctx, s.client, s.org, ref, fromFolder)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get alert: %v", err))
	}
	if alert == nil {
		return fail(fmt.Errorf("alert not found"), alertNotFoundMessage(ref, fromFolder))
	}
	dst, err := requireFolderID(ctx, s.client, s.org, "alerts", toFolder)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get folder: %v", err))
	}
	src, err := s.client.FindAlertFolder(ctx, s.org, alert.AlertID, alert.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to find the alert's folder: %v", err))
	}
	if src == "" {
		src = "default"
	}
	if src == dst {
		output.PrintInfo(fmt.Sprintf("Alert '%s' is already in folder '%s'", alert.Name, dst))
		return nil
	}
	if err := s.client.MoveAlerts(ctx, s.org, src, dst, []string{alert.AlertID}); err != nil {
		return fail(err, fmt.Sprintf("Failed to move alert from folder '%s' to '%s': %v", src, dst, err))
	}
	output.PrintSuccess(fmt.Sprintf("Alert '%s' (ID %s) moved from folder '%s' to '%s'", alert.Name, alert.AlertID, src, dst))
	return nil
}

// compositeCondition accepts a bare composite_condition or a body that wraps one
func compositeCondition(data []byte) (json.RawMessage, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(data, &body); err != nil {
		return nil, fmt.Errorf("not a JSON object: %w", err)
	}
	if cond, ok := body["composite_condition"]; ok {
		return cond, nil
	}
	if _, ok := body["expression"]; ok {
		return json.RawMessage(data), nil
	}
	return nil, fmt.Errorf("no composite_condition or expression in the file")
}

func runAlertValidateComposite(file, compositeID string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read file: %v", err))
	}
	cond, err := compositeCondition(data)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read %s: %v", file, err))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	res, err := s.client.ValidateCompositeCondition(ctx, s.org, cond, compositeID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to validate composite condition: %v", err))
	}
	if printed, err := printAPIObject(res); printed || err != nil {
		if err == nil && !res.Valid {
			return fail(fmt.Errorf("not valid"), "the composite condition is not valid")
		}
		return err
	}
	printValidation(res)
	if !res.Valid {
		return fail(fmt.Errorf("not valid"), "the composite condition is not valid")
	}
	return nil
}

func printValidation(res *openobserve.CompositeValidation) {
	fmt.Fprintf(output.Stdout, "Valid:       %t\n", res.Valid)
	if res.CanonicalExpression != nil {
		fmt.Fprintf(output.Stdout, "Expression:  %s\n", *res.CanonicalExpression)
	}
	if res.ResultLevel != nil {
		fmt.Fprintf(output.Stdout, "Result:      %s\n", *res.ResultLevel)
	}
	for _, c := range res.Children {
		name := ""
		if c.Name != nil {
			name = *c.Name
		}
		fmt.Fprintf(output.Stdout, "Child:       %s %s (accessible: %t)\n", c.AlertID, name, c.Accessible)
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(output.Stdout, "Warning:     %s %s\n", w.Code, w.AlertID)
	}
}

func runAlertReferences(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	alert, err := lookupAlert(ctx, s.client, s.org, ref, folder)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to get alert: %v", err))
	}
	if alert == nil {
		return fail(fmt.Errorf("alert not found"), alertNotFoundMessage(ref, folder))
	}
	refs, err := s.client.ListCompositeReferences(ctx, s.org, alert.AlertID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list composite references: %v", err))
	}
	if printed, err := printAPIObject(refs); printed || err != nil {
		return err
	}
	if len(refs.References) == 0 && refs.HiddenReferenceCount == 0 {
		output.PrintInfo(fmt.Sprintf("No composite alert uses '%s'", alert.Name))
		return nil
	}
	if len(refs.References) > 0 {
		fmt.Fprintf(output.Stdout, "%-30s %-30s %s\n", "ALERT_ID", "NAME", "FOLDER")
		for _, r := range refs.References {
			fmt.Fprintf(output.Stdout, "%-30s %-30s %s\n", r.AlertID, r.Name, r.FolderID)
		}
	}
	if refs.HiddenReferenceCount > 0 {
		output.PrintWarning(fmt.Sprintf("%d more composite alert(s) use it but are not visible to this account", refs.HiddenReferenceCount))
	}
	return nil
}

func runRumTokenGet() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	tok, err := s.client.GetRumToken(ctx, s.org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read the RUM token: %v", err))
	}
	// Checked before any format so a script gets the same failure as a person reading the table.
	if tok.RumToken == nil || strings.TrimSpace(*tok.RumToken) == "" {
		return fail(fmt.Errorf("no token"), fmt.Sprintf("User '%s' has no RUM token in organization '%s'", tok.User, s.org))
	}
	if printed, err := printAPIObject(tok); printed || err != nil {
		return err
	}
	fmt.Fprintln(output.Stdout, *tok.RumToken)
	return nil
}

// printAPIObject prints an API type for -o json|yaml with its JSON field names, which yaml.v3 would otherwise lowercase
func printAPIObject(v interface{}) (bool, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return false, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	// A float64 round trip would round integers above 2^53, such as document counts.
	dec.UseNumber()
	var generic interface{}
	if err := dec.Decode(&generic); err != nil {
		return false, err
	}
	return output.PrintObject(generic, outputFormat)
}
