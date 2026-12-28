package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
	"github.com/spf13/cobra"
)

// sloTimeout bounds one SLO command
const sloTimeout = time.Minute

// sloFolderHelp describes --folder of the SLO commands, which live in alert folders
const sloFolderHelp = "alerts folder (name or ID) the SLO is in, when its name is used in several"

func newSLOCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "slo",
		Aliases: []string{"slos"},
		Short:   "Manage service level objectives",
		Long:    longSLO,
	}
	cmd.AddCommand(newSLOListCmd())
	cmd.AddCommand(newSLOGetCmd())
	cmd.AddCommand(newSLOCreateCmd())
	cmd.AddCommand(newSLOUpdateCmd())
	cmd.AddCommand(newSLODeleteCmd())
	cmd.AddCommand(newSLOToggleCmd(true))
	cmd.AddCommand(newSLOToggleCmd(false))
	cmd.AddCommand(newSLOMoveCmd())
	cmd.AddCommand(newSLOGroupsCmd())
	return cmd
}

func newSLOListCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List SLOs with their target and measured status",
		Example: `  o2 slo list
  o2 slo list --folder Production -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLOList(folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", "only SLOs in this alerts folder (name or ID)")
	return cmd
}

func newSLOGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <slo-name-or-id>",
		Short: "Show an SLO with its indicator",
		Long: `Show an SLO, given by ID or name, with its measured attainment and error budget
left as in 'o2 slo list'. With -o crd it is printed as the SLO CRD the
OpenObserve operator applies; an alert indicator names its alert by ID.`,
		Example: `  o2 slo get checkout-availability
  o2 slo get 7540302705651089408 -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLOGet(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", sloFolderHelp)
	return cmd
}

func newSLOCreateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create SLOs from a file",
		Long:  longSLOCreate,
		Example: `  o2 slo create -f slo.json --folder Production
  o2 slo create -f slo.yaml --crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLOCreate(file, folder, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "SLO file: raw API JSON, or SLO CRD YAML with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", "alerts folder (name or ID) to create in, created when missing; wins over the file's")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newSLOUpdateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [slo-name-or-id]",
		Short: "Replace an SLO, keeping its ID",
		Long:  longSLOUpdate,
		Example: `  o2 slo update checkout-availability -f slo.json
  o2 slo update -f slo.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref := ""
			if len(args) > 0 {
				ref = args[0]
			}
			return runSLOUpdate(ref, folder, file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "SLO file: raw API JSON, or an SLO CRD with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", sloFolderHelp)
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newSLODeleteCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "delete <slo-name-or-id>",
		Short: "Delete an SLO and the SLO alerts that watch it",
		Example: `  o2 slo delete checkout-availability
  o2 slo delete 7540302705651089408`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLODelete(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", sloFolderHelp)
	return cmd
}

func newSLOToggleCmd(enable bool) *cobra.Command {
	var folder string
	use, short, verb := "disable", "Pause measuring an SLO, keeping its definition", "disable"
	if enable {
		use, short, verb = "enable", "Measure an SLO", "enable"
	}
	cmd := &cobra.Command{
		Use:     use + " <slo-name-or-id>",
		Short:   short,
		Example: "  o2 slo " + verb + " checkout-availability",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLOToggle(args[0], folder, enable)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", sloFolderHelp)
	return cmd
}

func newSLOMoveCmd() *cobra.Command {
	var folder, toFolder string
	cmd := &cobra.Command{
		Use:   "move <slo-name-or-id>",
		Short: "Move an SLO to another alerts folder, keeping its ID",
		Long: `Move an SLO to another alerts folder. The SLO keeps its ID and measurement; the
target folder must exist (create it with 'o2 folder create NAME --type alerts').`,
		Example: `  o2 slo move checkout-availability --to-folder Production`,
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLOMove(args[0], folder, toFolder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", sloFolderHelp)
	cmd.Flags().StringVar(&toFolder, "to-folder", "", "alerts folder (name or ID) to move to (required)")
	_ = cmd.MarkFlagRequired("to-folder")
	return cmd
}

func newSLOGroupsCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "groups <slo-name-or-id>",
		Short: "Show the measured status of each group of a grouped SLO",
		Long: `Show one status line per group of an SLO with groupBy columns: the indicator
value, the error budget left and the burn rate. An SLO without groupBy has no
groups.`,
		Example: `  o2 slo groups checkout-availability
  o2 slo groups checkout-availability -o json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSLOGroups(args[0], folder)
		},
	}
	cmd.Flags().StringVar(&folder, "folder", "", sloFolderHelp)
	return cmd
}

func runSLOList(folder string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	folderID := ""
	if folder != "" {
		if folderID, err = requireFolderID(ctx, s.client, s.org, "alerts", folder); err != nil {
			return err
		}
	}
	list, err := s.client.ListSLOs(ctx, s.org, folderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list SLOs: %v", err))
	}
	if len(list) == 0 {
		output.PrintWarning("No SLOs found")
		return nil
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	live, err := liveSLOStates(ctx, s.client, s.org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read the SLOs' status: %v", err))
	}
	if outputFormat == "json" || outputFormat == "yaml" {
		objs := make([]map[string]interface{}, len(list))
		for i, slo := range list {
			if objs[i], err = sloWithLive(slo, live[slo.ID]); err != nil {
				return err
			}
		}
		_, err := printAPIObject(objs)
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tFOLDER\tSLI\tTARGET\tWINDOW\tENABLED\tATTAINMENT\tBUDGET_LEFT")
	for _, slo := range list {
		m := live[slo.ID]
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s%%\t%s\t%t\t%s\t%s\n", slo.ID, slo.Name, orDefaultFolder(slo.FolderID), slo.SliType,
			strconv.FormatFloat(slo.Target, 'f', -1, 64), windowText(slo.WindowSecs), slo.Enabled, percentText(m.attainment), percentText(m.budgetLeft))
	}
	return nil
}

// sloWithLive is an SLO's JSON object with its measured attainment and error budget left under sloLiveKey, left out until measured
func sloWithLive(slo openobserve.SLO, m sloLive) (map[string]interface{}, error) {
	var live interface{}
	if m.attainment != nil && m.budgetLeft != nil {
		live = map[string]interface{}{"attainment": *m.attainment, "error_budget_remaining": *m.budgetLeft}
	}
	return withFields(slo, map[string]interface{}{sloLiveKey: live})
}

// windowText shows a window in days when it is whole days
func windowText(secs int64) string {
	if secs > 0 && secs%86400 == 0 {
		return fmt.Sprintf("%dd", secs/86400)
	}
	return fmt.Sprintf("%ds", secs)
}

func runSLOGet(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{folder: folder, configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		slo, err := lookupSLO(ctx, &session{client: e.client, org: e.org}, ref, folder)
		if err != nil {
			return err
		}
		objs, err := e.slos(slo.ID)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to export SLO '%s': %v", ref, err))
		}
		if len(objs) == 0 {
			return fail(errors.New("not exportable"), fmt.Sprintf("SLO '%s' cannot be expressed as an SLO CRD", ref))
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	slo, err := lookupSLO(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	// The list already holds the definition; the by-ID read is refused to accounts that may only list SLOs.
	stored, err := s.client.GetSLO(ctx, s.org, slo.ID, slo.FolderID)
	switch {
	case err == nil && stored != nil:
		slo = stored
	case errors.Is(err, errRepeatedCredentials):
		return fail(err, fmt.Sprintf("Failed to read SLO '%s': %v", ref, err))
	}
	live, err := liveSLOStates(ctx, s.client, s.org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read the status of SLO '%s': %v", ref, err))
	}
	m := live[slo.ID]
	if outputFormat == "json" || outputFormat == "yaml" {
		obj, err := sloWithLive(*slo, m)
		if err != nil {
			return err
		}
		_, err = printAPIObject(obj)
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nFolder:      %s\nEnabled:     %t\nTarget:      %s%%\nWindow:      %s\nSlice:       %ds\nIndicator:   %s\n",
		slo.ID, slo.Name, orDefaultFolder(slo.FolderID), slo.Enabled, strconv.FormatFloat(slo.Target, 'f', -1, 64),
		windowText(slo.WindowSecs), slo.SliceIntervalSecs, slo.SliType)
	if len(slo.GroupBy) > 0 {
		fmt.Fprintf(output.Stdout, "Group by:    %s\n", strings.Join(slo.GroupBy, ", "))
	}
	var config interface{}
	if err := json.Unmarshal(slo.Config, &config); err == nil {
		text, _ := json.MarshalIndent(config, "  ", "  ")
		fmt.Fprintf(output.Stdout, "Config:\n  %s\n", text)
	}
	fmt.Fprintf(output.Stdout, "Attainment:  %s\nBudget left: %s\n", percentText(m.attainment), percentText(m.budgetLeft))
	return nil
}

func runSLOCreate(file, folder string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	if !crd {
		body, raw, err := readRawObject(file)
		if err != nil {
			return err
		}
		delete(body, sloLiveKey)
		raw = withoutJSONField(raw, sloLiveKey)
		name, _ := body["name"].(string)
		if name == "" || body["sli_type"] == nil {
			return fmt.Errorf("%s needs name and sli_type", file)
		}
		s, err := openSession(ctx)
		if err != nil {
			return err
		}
		if folder == "" {
			folder, _ = body["folder_id"].(string)
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "alerts", folder)
		if err != nil {
			return err
		}
		if err := refuseTakenSLOName(ctx, s, folderID, name); err != nil {
			return err
		}
		if raw, err = withJSONField(raw, "folder_id", folderID); err != nil {
			return err
		}
		id, err := s.client.CreateSLORaw(ctx, s.org, raw)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to create SLO '%s': %v", name, err))
		}
		output.PrintSuccess(fmt.Sprintf("SLO '%s' created with ID %s", name, id))
		return nil
	}
	objs, refs, err := readSLOCRDs(file)
	if err != nil {
		return err
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	for _, obj := range objs {
		spec := obj.Spec
		folderRef := specFolderRef(spec.FolderName, spec.FolderID)
		if folder != "" {
			folderRef = folder
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "alerts", folderRef)
		if err != nil {
			return err
		}
		if err := refuseTakenSLOName(ctx, s, folderID, spec.Name); err != nil {
			return err
		}
		body, _, err := sloBody(ctx, s.client, s.org, folderID, &spec, refs.in(obj.Namespace))
		if err != nil {
			return fmt.Errorf("SLO '%s': %w", spec.Name, err)
		}
		id, err := s.client.CreateSLO(ctx, s.org, body)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to create SLO '%s': %v", spec.Name, err))
		}
		output.PrintSuccess(fmt.Sprintf("SLO '%s' created with ID %s", spec.Name, id))
	}
	return nil
}

// refuseTakenSLOName fails when the folder already holds an SLO named name
func refuseTakenSLOName(ctx context.Context, s *session, folderID, name string) error {
	existing, err := s.client.FindSLO(ctx, s.org, folderID, name)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to list SLOs: %v", err))
	}
	if existing != nil {
		return fail(errors.New("SLO exists"), fmt.Sprintf("SLO '%s' already exists in the folder with ID %s (use 'o2 slo update' or 'o2 apply')", name, existing.ID))
	}
	return nil
}

func runSLOUpdate(ref, folder, file string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	var objs []o2types.OpenObserveSLO
	var refs *manifestRefs
	var raw []byte
	var err error
	if crd {
		if objs, refs, err = readSLOCRDs(file); err != nil {
			return err
		}
		if len(objs) != 1 {
			return fmt.Errorf("%s holds %d SLOs; update one at a time, or use 'o2 apply'", file, len(objs))
		}
		if ref == "" {
			ref = objs[0].Spec.Name
		}
	} else {
		var body map[string]interface{}
		if body, raw, err = readRawObject(file); err != nil {
			return err
		}
		raw = withoutJSONField(raw, sloLiveKey)
		if ref == "" {
			ref, _ = body["name"].(string)
		}
	}
	if ref == "" {
		return fmt.Errorf("give the SLO's name or ID, or a name in the file")
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := lookupSLO(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if crd {
		spec := objs[0].Spec
		folderRef := specFolderRef(spec.FolderName, spec.FolderID)
		if folderRef == "" {
			folderRef = orDefaultFolder(current.FolderID)
		}
		body, _, err := sloBody(ctx, s.client, s.org, "", &spec, refs.in(objs[0].Namespace))
		if err != nil {
			return fmt.Errorf("SLO '%s': %w", spec.Name, err)
		}
		if _, err := writeSLO(ctx, s.client, s.org, folderRef, current, body); err != nil {
			return fail(err, fmt.Sprintf("Failed to update SLO '%s': %v", current.Name, err))
		}
	} else {
		// The update endpoint moves an SLO whose body names another folder, so the body keeps the current one.
		if raw, err = withJSONField(raw, "folder_id", orDefaultFolder(current.FolderID)); err != nil {
			return err
		}
		if raw, err = withJSONField(raw, "id", current.ID); err != nil {
			return err
		}
		if err := s.client.UpdateSLORaw(ctx, s.org, current.ID, current.FolderID, raw); err != nil {
			return fail(err, fmt.Sprintf("Failed to update SLO '%s': %v", current.Name, err))
		}
	}
	output.PrintSuccess(fmt.Sprintf("SLO '%s' (ID %s) updated", current.Name, current.ID))
	return nil
}

func runSLODelete(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	slo, err := lookupSLO(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.DeleteSLOStrict(ctx, s.org, slo.ID, slo.FolderID); err != nil {
		return fail(err, fmt.Sprintf("Failed to delete SLO '%s': %v", slo.Name, err))
	}
	output.PrintSuccess(fmt.Sprintf("SLO '%s' (ID %s) deleted", slo.Name, slo.ID))
	return nil
}

func runSLOToggle(ref, folder string, enable bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	slo, err := lookupSLO(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.SetSLOEnabled(ctx, s.org, slo.ID, slo.FolderID, enable); err != nil {
		return fail(err, fmt.Sprintf("Failed to update SLO '%s': %v", slo.Name, err))
	}
	state := "paused"
	if enable {
		state = "enabled"
	}
	output.PrintSuccess(fmt.Sprintf("SLO '%s' (ID %s) %s", slo.Name, slo.ID, state))
	return nil
}

func runSLOMove(ref, folder, toFolder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	slo, err := lookupSLO(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	to, err := requireFolderID(ctx, s.client, s.org, "alerts", toFolder)
	if err != nil {
		return err
	}
	if o2plan.SameFolderID(slo.FolderID, to) {
		output.PrintInfo(fmt.Sprintf("SLO '%s' is already in folder '%s'", slo.Name, toFolder))
		return nil
	}
	if err := s.client.MoveSLOs(ctx, s.org, slo.FolderID, to, []string{slo.ID}); err != nil {
		return fail(err, fmt.Sprintf("Failed to move SLO '%s': %v", slo.Name, err))
	}
	output.PrintSuccess(fmt.Sprintf("SLO '%s' (ID %s) moved to folder '%s'", slo.Name, slo.ID, toFolder))
	return nil
}

func runSLOGroups(ref, folder string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), sloTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	slo, err := lookupSLO(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	raw, err := s.client.SLOGroups(ctx, s.org, slo.ID, slo.FolderID)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read the groups of SLO '%s': %v", slo.Name, err))
	}
	var groups struct {
		List []map[string]interface{} `json:"list"`
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return fmt.Errorf("unexpected groups answer: %w", err)
	}
	if printed, err := output.PrintObject(groups.List, outputFormat); printed || err != nil {
		return err
	}
	if len(groups.List) == 0 {
		output.PrintInfo(fmt.Sprintf("SLO '%s' has no measured groups", slo.Name))
		return nil
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "GROUP\tSLI\tBUDGET_LEFT\tBURN_RATE\tGOOD\tTOTAL")
	for _, g := range groups.List {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", showField(g["group_key"]), showField(g["sli"]), showField(g["error_budget_remaining"]),
			showField(g["burn_rate"]), showField(g["good"]), showField(g["total"]))
	}
	return nil
}

// showField prints a JSON value for a table cell, - for none
func showField(v interface{}) string {
	switch x := v.(type) {
	case nil:
		return "-"
	case string:
		if x == "" {
			return "-"
		}
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	}
	return fmt.Sprintf("%v", v)
}

// lookupSLO finds an SLO by ID, else by name (in folder when given), from the list, which holds every definition
func lookupSLO(ctx context.Context, s *session, ref, folder string) (*openobserve.SLO, error) {
	folderID := ""
	if folder != "" {
		var err error
		if folderID, err = requireFolderID(ctx, s.client, s.org, "alerts", folder); err != nil {
			return nil, err
		}
	}
	list, err := s.client.ListSLOs(ctx, s.org, folderID)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to list SLOs: %v", err))
	}
	var named []openobserve.SLO
	for _, slo := range list {
		if slo.ID == ref {
			return &slo, nil
		}
		if slo.Name == ref {
			named = append(named, slo)
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("SLO '%s' not found", ref))
	case 1:
		return &named[0], nil
	}
	return nil, fmt.Errorf("SLO name '%s' exists in %d folders; pass --folder or the SLO ID", ref, len(named))
}

// readSLOCRDs reads the SLO documents of a file, with the Alerts it holds for alertRef
func readSLOCRDs(file string) ([]o2types.OpenObserveSLO, *manifestRefs, error) {
	docs, err := loadManifests([]string{file}, true)
	if err != nil {
		return nil, nil, err
	}
	refs, docs, err := collectRefs(docs)
	if err != nil {
		return nil, nil, err
	}
	var out []o2types.OpenObserveSLO
	for _, doc := range docs {
		if doc.kind.name != "slo" {
			continue
		}
		var obj o2types.OpenObserveSLO
		if err := decodeCRD(doc, &obj); err != nil {
			return nil, nil, err
		}
		if err := requireName(doc, obj.Spec.Name); err != nil {
			return nil, nil, err
		}
		out = append(out, obj)
	}
	if len(out) == 0 {
		return nil, nil, fmt.Errorf("%s holds no SLO", file)
	}
	return out, refs, nil
}
