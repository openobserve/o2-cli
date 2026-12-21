package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// anomalyFolderHelp describes --folder of the anomaly alert commands, which live in alert folders
const anomalyFolderHelp = "alerts folder (name or ID) the anomaly alert is in, when its name is used in several"

var _ = registerCommand("", newAnomalyCmd)

var _ = registerCRDKind(crdKind{kind: "AnomalyAlert", name: "anomaly-alert", plural: "anomaly-alerts", order: 850, defaultExport: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.anomalyAlerts("") },
	plan:    (*planner).planAnomalyAlert})

func newAnomalyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "anomaly-alert",
		Aliases: []string{"anomaly", "anomaly-alerts"},
		Short:   "Manage anomaly alerts (Enterprise)",
		Long:    longAnomaly,
	}
	cmd.AddCommand(newAnomalyListCmd(), newAnomalyGetCmd(), newAnomalyCreateCmd(), newAnomalyUpdateCmd(), newAnomalyDeleteCmd(),
		newAnomalyToggleCmd(true), newAnomalyToggleCmd(false))
	return cmd
}

func newAnomalyListCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List anomaly alerts with their stream and training status",
		Example: `  o2 anomaly-alert list
  o2 anomaly-alert list --folder Production -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runAnomalyList(folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", "only anomaly alerts in this alerts folder (name or ID)")
	return cmd
}

func newAnomalyGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <name-or-id>",
		Short: "Show an anomaly alert",
		Long: `Show an anomaly alert, given by ID or name. With -o crd it is printed as the
AnomalyAlert CRD the OpenObserve operator applies.`,
		Example: `  o2 anomaly-alert get checkout-latency
  o2 anomaly-alert get 3NjOwZC0DYSbHAQWsWvxU7fc3x9 -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runAnomalyGet(args[0], folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", anomalyFolderHelp)
	return cmd
}

func newAnomalyCreateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create anomaly alerts from a file",
		Long:  longAnomalyCreate,
		Example: `  o2 anomaly-alert create -f anomaly.json --folder Production
  o2 anomaly-alert create -f anomaly.yaml --crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runAnomalyCreate(file, folder, crd) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "raw API JSON, or AnomalyAlert CRD YAML with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", "alerts folder (name or ID) to create in, created when missing; wins over the file's")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newAnomalyUpdateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [name-or-id]",
		Short: "Replace an anomaly alert's settings, keeping its ID",
		Long:  longAnomalyUpdate,
		Example: `  o2 anomaly-alert update checkout-latency -f anomaly.json
  o2 anomaly-alert update -f anomaly.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runAnomalyUpdate(firstArg(args), folder, file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "raw API JSON, or an AnomalyAlert CRD with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", anomalyFolderHelp)
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newAnomalyDeleteCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:     "delete <name-or-id>",
		Short:   "Delete an anomaly alert and its trained model",
		Example: "  o2 anomaly-alert delete checkout-latency",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runAnomalyDelete(args[0], folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", anomalyFolderHelp)
	return cmd
}

func newAnomalyToggleCmd(enable bool) *cobra.Command {
	var folder string
	use, short := "disable", "Stop training and evaluating an anomaly alert, keeping its settings"
	if enable {
		use, short = "enable", "Train and evaluate an anomaly alert"
	}
	cmd := &cobra.Command{
		Use:     use + " <name-or-id>",
		Short:   short,
		Example: "  o2 anomaly-alert " + use + " checkout-latency",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runAnomalyToggle(args[0], folder, enable) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", anomalyFolderHelp)
	return cmd
}

func runAnomalyList(folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListAnomaliesRaw(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list anomaly alerts")
	}
	if folder != "" {
		folderID, err := requireFolderID(ctx, s.client, s.org, "alerts", folder)
		if err != nil {
			return err
		}
		list = anomaliesInFolder(list, folderID)
	}
	sort.SliceStable(list, func(i, j int) bool {
		return strings.ToLower(rawString(list[i], "name")) < strings.ToLower(rawString(list[j], "name"))
	})
	if done, err := printList(list, len(list), "anomaly alerts"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tFOLDER\tSTREAM\tFUNCTION\tENABLED\tSTATUS")
	for _, a := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%v\t%s\n", rawString(a, "anomaly_id"), rawString(a, "name"), orDefaultFolder(rawString(a, "folder_id")),
			rawString(a, "stream_type")+"/"+rawString(a, "stream_name"), rawString(a, "detection_function"), a["enabled"], showField(a["status"]))
	}
	return nil
}

func runAnomalyGet(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		a, err := lookupAnomaly(ctx, &session{client: e.client, org: e.org}, ref, folder)
		if err != nil {
			return err
		}
		objs, err := e.anomalyAlerts(rawString(a, "anomaly_id"))
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("export anomaly alert '%s'", ref))
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	a, err := lookupAnomaly(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if printed, err := output.PrintObject(a, outputFormat); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nFolder:      %s\nStream:      %s/%s\nFunction:    %s\nInterval:    %s every %s\nEnabled:     %v\nStatus:      %s\n",
		rawString(a, "anomaly_id"), rawString(a, "name"), orDefaultFolder(rawString(a, "folder_id")), rawString(a, "stream_type"), rawString(a, "stream_name"),
		rawString(a, "detection_function"), rawString(a, "histogram_interval"), rawString(a, "schedule_interval"), a["enabled"], showField(a["status"]))
	return nil
}

func runAnomalyCreate(file, folder string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	if !crd {
		body, raw, err := readRawObject(file)
		if err != nil {
			return err
		}
		name := rawString(body, "name")
		if name == "" || rawString(body, "stream_name") == "" {
			return fmt.Errorf("%s needs name and stream_name", file)
		}
		s, err := openSession(ctx)
		if err != nil {
			return err
		}
		if err := refuseTakenAnomalyName(ctx, s, name); err != nil {
			return err
		}
		if folder == "" {
			folder = rawString(body, "folder_id")
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "alerts", folder)
		if err != nil {
			return err
		}
		if raw, err = withJSONField(raw, "folder_id", folderID); err != nil {
			return err
		}
		id, err := s.client.CreateAnomalyRaw(ctx, s.org, raw)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create anomaly alert '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Anomaly alert '%s' created with ID %s", name, id))
		return nil
	}
	docs, _, err := readCRDsOf(file, "anomaly-alert")
	if err != nil {
		return err
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	for _, doc := range docs {
		var obj o2types.OpenObserveAnomalyAlert
		if err := decodeCRD(doc, &obj); err != nil {
			return err
		}
		spec := obj.Spec
		if err := requireName(doc, spec.Name); err != nil {
			return err
		}
		if err := refuseTakenAnomalyName(ctx, s, spec.Name); err != nil {
			return err
		}
		folderRef := specFolderRef(spec.FolderName, spec.FolderID)
		if folder != "" {
			folderRef = folder
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "alerts", folderRef)
		if err != nil {
			return err
		}
		id, err := s.client.CreateAnomaly(ctx, s.org, openobserve.AnomalyFromSpec(&spec, folderID, true, true))
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create anomaly alert '%s'", spec.Name))
		}
		output.PrintSuccess(fmt.Sprintf("Anomaly alert '%s' created with ID %s", spec.Name, id))
	}
	return nil
}

// refuseTakenAnomalyName fails when an anomaly alert named name exists, which also checks the server has the feature
func refuseTakenAnomalyName(ctx context.Context, s *session, name string) error {
	existing, err := s.client.FindAnomalies(ctx, s.org, name)
	if err != nil {
		return enterpriseFail(err, "list anomaly alerts")
	}
	if len(existing) > 0 {
		return fail(errors.New("exists"), fmt.Sprintf("anomaly alert '%s' already exists with ID %s (use 'o2 anomaly-alert update' or 'o2 apply')", name, existing[0].AnomalyID))
	}
	return nil
}

func runAnomalyUpdate(ref, folder, file string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	var spec *o2types.OpenObserveAnomalyAlertSpec
	var raw []byte
	if crd {
		docs, _, err := readCRDsOf(file, "anomaly-alert")
		if err != nil {
			return err
		}
		if len(docs) != 1 {
			return fmt.Errorf("%s holds %d anomaly alerts; update one at a time, or use 'o2 apply'", file, len(docs))
		}
		var obj o2types.OpenObserveAnomalyAlert
		if err := decodeCRD(docs[0], &obj); err != nil {
			return err
		}
		spec = &obj.Spec
		if ref == "" {
			ref = spec.Name
		}
	} else {
		body, data, err := readRawObject(file)
		if err != nil {
			return err
		}
		raw = data
		if ref == "" {
			ref = rawString(body, "name")
		}
	}
	if ref == "" {
		return errors.New("give the anomaly alert's name or ID, or a name in the file")
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := lookupAnomaly(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	id, name := rawString(current, "anomaly_id"), rawString(current, "name")
	if crd {
		if spec.StreamName != rawString(current, "stream_name") {
			return fmt.Errorf("anomaly alert '%s' reads stream '%s', not '%s'; the stream cannot change", name, rawString(current, "stream_name"), spec.StreamName)
		}
		folderID := orDefaultFolder(rawString(current, "folder_id"))
		if ref := specFolderRef(spec.FolderName, spec.FolderID); ref != "" {
			if folderID, err = ensureFolderID(ctx, s.client, s.org, "alerts", ref); err != nil {
				return err
			}
		}
		body := openobserve.AnomalyFromSpec(spec, folderID, false, rawString(current, "schedule_interval") != spec.ScheduleInterval)
		if err := s.client.UpdateAnomaly(ctx, s.org, id, body); err != nil {
			return enterpriseFail(err, fmt.Sprintf("update anomaly alert '%s'", name))
		}
	} else {
		var body map[string]interface{}
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		// The update endpoint moves an anomaly alert whose body names another folder, so a body without one keeps the current.
		if rawString(body, "folder_id") == "" {
			if raw, err = withJSONField(raw, "folder_id", orDefaultFolder(rawString(current, "folder_id"))); err != nil {
				return err
			}
		}
		if err := s.client.UpdateAnomalyRaw(ctx, s.org, id, raw); err != nil {
			return enterpriseFail(err, fmt.Sprintf("update anomaly alert '%s'", name))
		}
	}
	output.PrintSuccess(fmt.Sprintf("Anomaly alert '%s' (ID %s) updated", name, id))
	return nil
}

func runAnomalyDelete(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	a, err := lookupAnomaly(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if err := s.client.DeleteAnomaly(ctx, s.org, rawString(a, "anomaly_id")); err != nil {
		return enterpriseFail(err, fmt.Sprintf("delete anomaly alert '%s'", rawString(a, "name")))
	}
	output.PrintSuccess(fmt.Sprintf("Anomaly alert '%s' (ID %s) deleted", rawString(a, "name"), rawString(a, "anomaly_id")))
	return nil
}

func runAnomalyToggle(ref, folder string, enable bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	a, err := lookupAnomaly(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	spec, _, err := openobserve.AnomalyAlertSpecFromServer(a, "")
	if err != nil {
		return err
	}
	spec.Enabled = enable
	// Leaving schedule_interval out keeps the detection trigger as it is.
	body := openobserve.AnomalyFromSpec(&spec, orDefaultFolder(rawString(a, "folder_id")), false, false)
	if err := s.client.UpdateAnomaly(ctx, s.org, rawString(a, "anomaly_id"), body); err != nil {
		return enterpriseFail(err, fmt.Sprintf("update anomaly alert '%s'", spec.Name))
	}
	state := "disabled"
	if enable {
		state = "enabled"
	}
	output.PrintSuccess(fmt.Sprintf("Anomaly alert '%s' (ID %s) %s", spec.Name, rawString(a, "anomaly_id"), state))
	return nil
}

// lookupAnomaly finds an anomaly alert by ID, else by name (in folder when given), from the list
func lookupAnomaly(ctx context.Context, s *session, ref, folder string) (map[string]interface{}, error) {
	list, err := s.client.ListAnomaliesRaw(ctx, s.org)
	if err != nil {
		return nil, enterpriseFail(err, "list anomaly alerts")
	}
	if folder != "" {
		folderID, err := requireFolderID(ctx, s.client, s.org, "alerts", folder)
		if err != nil {
			return nil, err
		}
		list = anomaliesInFolder(list, folderID)
	}
	var named []map[string]interface{}
	for _, a := range list {
		if rawString(a, "anomaly_id") == ref {
			return a, nil
		}
		if rawString(a, "name") == ref {
			named = append(named, a)
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("anomaly alert '%s' not found", ref))
	case 1:
		return named[0], nil
	}
	return nil, fmt.Errorf("%d anomaly alerts are named '%s'; pass --folder or the ID", len(named), ref)
}

func anomaliesInFolder(list []map[string]interface{}, folderID string) []map[string]interface{} {
	var out []map[string]interface{}
	for _, a := range list {
		if sameFolderID(rawString(a, "folder_id"), folderID) {
			out = append(out, a)
		}
	}
	return out
}

// rawString is a string field of a decoded API object, "" when absent or not a string
func rawString(m map[string]interface{}, key string) string {
	s, _ := m[key].(string)
	return s
}

// firstArg is the optional first argument, "" when none was given
func firstArg(args []string) string {
	if len(args) > 0 {
		return args[0]
	}
	return ""
}

// anomalyAlerts exports the anomaly alerts of --folder or of the organization, or the one whose ID is only
func (e *exporter) anomalyAlerts(only string) ([]exportedObject, error) {
	list, err := e.client.ListAnomaliesRaw(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("anomaly alerts", err)
	}
	names, err := e.folderNames("alerts")
	if err != nil {
		return nil, err
	}
	if e.opts.folder != "" {
		folderID, err := requireFolderID(e.ctx, e.client, e.org, "alerts", e.opts.folder)
		if err != nil {
			return nil, err
		}
		list = anomaliesInFolder(list, folderID)
	}
	var out []exportedObject
	for _, a := range list {
		name := rawString(a, "name")
		if (only != "" && rawString(a, "anomaly_id") != only) || !e.keep(name) {
			continue
		}
		spec, notes, err := openobserve.AnomalyAlertSpecFromServer(a, names[orDefaultFolder(rawString(a, "folder_id"))])
		if err != nil {
			if err := e.skip("anomaly alert", name, err); err != nil {
				return nil, err
			}
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("anomaly-alert"), name: name, spec: spec, notes: notes})
	}
	return out, nil
}

func (p *planner) planAnomalyAlert(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveAnomalyAlert
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := requireName(doc, spec.Name); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	folderRef := specFolderRef(spec.FolderName, spec.FolderID)
	plan := &objectPlan{label: "anomaly-alert/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		folderID, err := ensureFolderID(ctx, p.client, org, "alerts", folderRef)
		if err != nil {
			return err
		}
		_, err = p.client.CreateAnomaly(ctx, org, openobserve.AnomalyFromSpec(&spec, folderID, true, true))
		return err
	}}
	list, err := p.client.FindAnomalies(p.ctx, org, spec.Name)
	if err != nil {
		return nil, err
	}
	switch len(list) {
	case 0:
		return plan, nil
	case 1:
	default:
		return nil, fmt.Errorf("%d anomaly alerts are named '%s'; apply needs exactly one", len(list), spec.Name)
	}
	current, err := p.client.GetAnomalyRaw(p.ctx, org, list[0].AnomalyID)
	if err != nil || current == nil {
		return plan, err
	}
	id := rawString(current, "anomaly_id")
	if rawString(current, "stream_name") != spec.StreamName {
		return nil, fmt.Errorf("anomaly alert '%s' reads stream '%s', not '%s'; the stream cannot change", spec.Name, rawString(current, "stream_name"), spec.StreamName)
	}
	plan.exists = true
	plan.label += " (" + id + ")"
	stored, _, err := openobserve.AnomalyAlertSpecFromServer(current, "")
	if err != nil {
		return nil, err
	}
	want, err := openobserve.AnomalyAlertSpecCanonical(&spec)
	if err != nil {
		return nil, err
	}
	want.FolderName, want.FolderID = "", ""
	plan.diffs, err = compareSpecs(want, stored, compareRules{})
	if err != nil {
		return nil, err
	}
	folderDiff, err := p.folderDiff(org, "alerts", folderRef, rawString(current, "folder_id"))
	if err != nil {
		return nil, err
	}
	plan.diffs = append(plan.diffs, folderDiff...)
	plan.update = func(ctx context.Context) error {
		folderID, err := ensureFolderID(ctx, p.client, org, "alerts", folderRef)
		if err != nil {
			return err
		}
		return p.client.UpdateAnomaly(ctx, org, id, openobserve.AnomalyFromSpec(&spec, folderID, false, rawString(current, "schedule_interval") != spec.ScheduleInterval))
	}
	return plan, nil
}

// folderDiff compares the folder a file names (name or ID, "" for default) with the stored folder ID
func (p *planner) folderDiff(org, folderType, ref, storedID string) ([]fieldDiff, error) {
	f, err := findFolder(p.ctx, p.client, org, folderType, ref)
	if err != nil {
		return nil, err
	}
	if f != nil && sameFolderID(f.FolderID, storedID) {
		return nil, nil
	}
	return []fieldDiff{{path: []string{"folder"}, server: orDefaultFolder(storedID), file: orDefaultFolder(ref)}}, nil
}
