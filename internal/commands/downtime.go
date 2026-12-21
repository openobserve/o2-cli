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

// downtimeFolderHelp describes --folder of the downtime commands, which live in downtimes folders
const downtimeFolderHelp = "downtimes folder (name or ID) the downtime is in, when its name is used in several"

// downtimeModuleFolders is the folder type each target module's folders are
var downtimeModuleFolders = map[string]string{"alerts": "alerts", "anomaly_detections": "alerts", "slos": "alerts", "synthetics": "synthetics"}

var _ = registerCommand("", newDowntimeCmd)

var _ = registerCRDKind(crdKind{kind: "Downtime", name: "downtime", plural: "downtimes", order: 1300, defaultExport: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.downtimes("") },
	plan:    (*planner).planDowntime})

func newDowntimeCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "downtime",
		Aliases: []string{"downtimes"},
		Short:   "Manage downtimes, which mute alerts for a window (Enterprise)",
		Long:    longDowntime,
	}
	cmd.AddCommand(newDowntimeListCmd(), newDowntimeGetCmd(), newDowntimeCreateCmd(), newDowntimeUpdateCmd(), newDowntimeDeleteCmd(),
		newDowntimeCancelCmd(), newDowntimeMoveCmd())
	return cmd
}

func newDowntimeListCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List downtimes with their status and window, ended and cancelled ones included",
		Example: `  o2 downtime list
  o2 downtime list --folder Maintenance -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDowntimeList(folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", "only downtimes in this downtimes folder (name or ID)")
	return cmd
}

func newDowntimeGetCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "get <name-or-id>",
		Short: "Show a downtime",
		Long: `Show a downtime, given by ID or name. With -o crd it is printed as the
Downtime CRD the OpenObserve operator applies; its targets name folders and
items by ID.`,
		Example: `  o2 downtime get db-upgrade
  o2 downtime get 3NjOycdWFLtAZuHC2T8K0OO0FiR -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runDowntimeGet(args[0], folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", downtimeFolderHelp)
	return cmd
}

func newDowntimeCreateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create downtimes from a file",
		Long:  longDowntimeCreate,
		Example: `  o2 downtime create -f downtime.json --folder Maintenance
  o2 downtime create -f downtime.yaml --crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runDowntimeCreate(file, folder, crd) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "raw API JSON, or Downtime CRD YAML (with the Alerts its alertRefs name) with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", "downtimes folder (name or ID) to create in, created when missing; wins over the file's")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newDowntimeUpdateCmd() *cobra.Command {
	var file, folder string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [name-or-id]",
		Short: "Replace a downtime's definition, keeping its ID",
		Long:  longDowntimeUpdate,
		Example: `  o2 downtime update db-upgrade -f downtime.json
  o2 downtime update -f downtime.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDowntimeUpdate(firstArg(args), folder, file, crd)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "raw API JSON, or a Downtime CRD with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	cmd.Flags().StringVar(&folder, "folder", "", downtimeFolderHelp)
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newDowntimeDeleteCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:   "delete <name-or-id>",
		Short: "Delete a downtime, cancelling it first when it is active or scheduled",
		Long: `Delete a downtime. The server deletes only downtimes that are no longer active
or scheduled, so an active or scheduled one is cancelled first, which ends its
mute at once.`,
		Example: "  o2 downtime delete db-upgrade",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runDowntimeDelete(args[0], folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", downtimeFolderHelp)
	return cmd
}

func newDowntimeCancelCmd() *cobra.Command {
	var folder string
	cmd := &cobra.Command{
		Use:     "cancel <name-or-id>",
		Short:   "End an active downtime now, or call off a scheduled one",
		Example: "  o2 downtime cancel db-upgrade",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runDowntimeCancel(args[0], folder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", downtimeFolderHelp)
	return cmd
}

func newDowntimeMoveCmd() *cobra.Command {
	var folder, toFolder string
	cmd := &cobra.Command{
		Use:     "move <name-or-id>",
		Short:   "Move a downtime to another downtimes folder, keeping its ID",
		Example: "  o2 downtime move db-upgrade --to-folder Maintenance",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runDowntimeMove(args[0], folder, toFolder) },
	}
	cmd.Flags().StringVar(&folder, "folder", "", downtimeFolderHelp)
	cmd.Flags().StringVar(&toFolder, "to-folder", "", "downtimes folder (name or ID) to move to; it must exist (required)")
	_ = cmd.MarkFlagRequired("to-folder")
	return cmd
}

func runDowntimeList(folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListDowntimes(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list downtimes")
	}
	if folder != "" {
		folderID, err := requireFolderID(ctx, s.client, s.org, "downtimes", folder)
		if err != nil {
			return err
		}
		list = downtimesInFolder(list, folderID)
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	if done, err := printList(list, len(list), "downtimes"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tFOLDER\tSTATUS\tREPEAT\tSTARTS\tENDS")
	for _, d := range list {
		ends := "-"
		if d.Schedule.EndsAt != nil {
			ends = microsText(*d.Schedule.EndsAt)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", d.ID, d.Name, orDefaultFolder(d.FolderID), d.Status, d.Schedule.Repeat, microsText(d.Schedule.StartsAt), ends)
	}
	return nil
}

func runDowntimeGet(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		d, err := lookupDowntime(ctx, &session{client: e.client, org: e.org}, ref, folder)
		if err != nil {
			return err
		}
		objs, err := e.downtimes(d.ID)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("export downtime '%s'", ref))
		}
		if len(objs) == 0 {
			return fail(errors.New("not exportable"), fmt.Sprintf("downtime '%s' is %s; a finished downtime has no CRD form", ref, d.Status))
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := lookupDowntime(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if printed, err := printAPIObject(d); printed || err != nil {
		return err
	}
	modules := make([]string, 0, len(d.Targets))
	for _, t := range d.Targets {
		modules = append(modules, t.Module)
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nFolder:      %s\nStatus:      %s\nRepeat:      %s\nStarts:      %s\nTargets:     %s\n",
		d.ID, d.Name, orDefaultFolder(d.FolderID), d.Status, d.Schedule.Repeat, microsText(d.Schedule.StartsAt), strings.Join(modules, ", "))
	return nil
}

func runDowntimeCreate(file, folder string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	if !crd {
		body, raw, err := readRawObject(file)
		if err != nil {
			return err
		}
		name := rawString(body, "name")
		if name == "" || body["targets"] == nil || body["schedule"] == nil {
			return fmt.Errorf("%s needs name, targets and schedule", file)
		}
		s, err := openSession(ctx)
		if err != nil {
			return err
		}
		// Listing first checks the server has downtimes before a folder could be created.
		if _, err := s.client.ListDowntimes(ctx, s.org); err != nil {
			return enterpriseFail(err, "list downtimes")
		}
		if folder == "" {
			folder = rawString(body, "folder_id")
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "downtimes", folder)
		if err != nil {
			return err
		}
		if raw, err = withJSONField(raw, "folder_id", folderID); err != nil {
			return err
		}
		id, err := s.client.CreateDowntimeRaw(ctx, s.org, raw)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create downtime '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Downtime '%s' created with ID %s", name, id))
		return nil
	}
	docs, refs, err := readCRDsOf(file, "downtime")
	if err != nil {
		return err
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if _, err := s.client.ListDowntimes(ctx, s.org); err != nil {
		return enterpriseFail(err, "list downtimes")
	}
	for _, doc := range docs {
		var obj o2types.OpenObserveDowntime
		if err := decodeCRD(doc, &obj); err != nil {
			return err
		}
		spec := obj.Spec
		if err := requireName(doc, spec.Name); err != nil {
			return err
		}
		targets, err := downtimeTargets(ctx, s.client, s.org, &spec, refs.in(obj.Namespace))
		if err != nil {
			return fmt.Errorf("downtime '%s': %w", spec.Name, err)
		}
		folderRef := specFolderRef(spec.FolderName, spec.FolderID)
		if folder != "" {
			folderRef = folder
		}
		folderID, err := ensureFolderID(ctx, s.client, s.org, "downtimes", folderRef)
		if err != nil {
			return err
		}
		body, err := openobserve.DowntimeFromSpec(&spec, folderID, targets)
		if err != nil {
			return fmt.Errorf("downtime '%s': %w", spec.Name, err)
		}
		id, err := s.client.CreateDowntime(ctx, s.org, body)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create downtime '%s'", spec.Name))
		}
		output.PrintSuccess(fmt.Sprintf("Downtime '%s' created with ID %s", spec.Name, id))
	}
	return nil
}

func runDowntimeUpdate(ref, folder, file string, crd bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	var spec *o2types.OpenObserveDowntimeSpec
	var refs *manifestRefs
	var raw []byte
	if crd {
		docs, r, err := readCRDsOf(file, "downtime")
		if err != nil {
			return err
		}
		if len(docs) != 1 {
			return fmt.Errorf("%s holds %d downtimes; update one at a time, or use 'o2 apply'", file, len(docs))
		}
		var obj o2types.OpenObserveDowntime
		if err := decodeCRD(docs[0], &obj); err != nil {
			return err
		}
		spec, refs = &obj.Spec, r.in(obj.Namespace)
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
		return errors.New("give the downtime's name or ID, or a name in the file")
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := lookupDowntime(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if crd {
		targets, err := downtimeTargets(ctx, s.client, s.org, spec, refs)
		if err != nil {
			return fmt.Errorf("downtime '%s': %w", spec.Name, err)
		}
		body, err := openobserve.DowntimeFromSpec(spec, current.FolderID, targets)
		if err != nil {
			return err
		}
		if err := s.client.UpdateDowntime(ctx, s.org, current, body); err != nil {
			return downtimeWriteFail(err, current.Name)
		}
		if folderRef := specFolderRef(spec.FolderName, spec.FolderID); folderRef != "" {
			to, err := ensureFolderID(ctx, s.client, s.org, "downtimes", folderRef)
			if err != nil {
				return err
			}
			if !sameFolderID(to, current.FolderID) {
				if err := s.client.MoveDowntime(ctx, s.org, current.ID, to); err != nil {
					return enterpriseFail(err, fmt.Sprintf("move downtime '%s'", current.Name))
				}
			}
		}
	} else {
		// The server checks the stored version and keeps the folder; a body without them gets the current ones.
		var body map[string]interface{}
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		if _, ok := body["version"]; !ok {
			if raw, err = withJSONField(raw, "version", current.Version); err != nil {
				return err
			}
		}
		if raw, err = withJSONField(raw, "folder_id", orDefaultFolder(current.FolderID)); err != nil {
			return err
		}
		if err := s.client.UpdateDowntimeRaw(ctx, s.org, current.ID, raw); err != nil {
			return downtimeWriteFail(err, current.Name)
		}
	}
	output.PrintSuccess(fmt.Sprintf("Downtime '%s' (ID %s) updated", current.Name, current.ID))
	return nil
}

// downtimeWriteFail explains the refusal to change a downtime that has started
func downtimeWriteFail(err error, name string) error {
	if openobserve.IsDowntimeStarted(err) {
		return fail(err, fmt.Sprintf("downtime '%s' has started, so OpenObserve lets only its end change: %s", name, oneLine(err.Error())))
	}
	return enterpriseFail(err, fmt.Sprintf("update downtime '%s'", name))
}

func runDowntimeDelete(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := lookupDowntime(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if d.Status == "active" || d.Status == "scheduled" {
		if err := s.client.CancelDowntime(ctx, s.org, d.ID); err != nil {
			return enterpriseFail(err, fmt.Sprintf("cancel downtime '%s'", d.Name))
		}
	}
	if err := s.client.DeleteDowntime(ctx, s.org, d.ID); err != nil {
		if openobserve.IsDowntimeKept(err) {
			return fail(err, fmt.Sprintf("downtime '%s' corrected SLO slices, so OpenObserve keeps it, cancelled, until its retention removes it", d.Name))
		}
		return enterpriseFail(err, fmt.Sprintf("delete downtime '%s'", d.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Downtime '%s' (ID %s) deleted", d.Name, d.ID))
	return nil
}

func runDowntimeCancel(ref, folder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := lookupDowntime(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	if openobserve.DowntimeFinished(d.Status) {
		output.PrintInfo(fmt.Sprintf("Downtime '%s' is already %s", d.Name, d.Status))
		return nil
	}
	if err := s.client.CancelDowntime(ctx, s.org, d.ID); err != nil {
		return enterpriseFail(err, fmt.Sprintf("cancel downtime '%s'", d.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Downtime '%s' (ID %s) cancelled", d.Name, d.ID))
	return nil
}

func runDowntimeMove(ref, folder, toFolder string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := lookupDowntime(ctx, s, ref, folder)
	if err != nil {
		return err
	}
	to, err := requireFolderID(ctx, s.client, s.org, "downtimes", toFolder)
	if err != nil {
		return err
	}
	if sameFolderID(d.FolderID, to) {
		output.PrintInfo(fmt.Sprintf("Downtime '%s' is already in folder '%s'", d.Name, toFolder))
		return nil
	}
	if err := s.client.MoveDowntime(ctx, s.org, d.ID, to); err != nil {
		return enterpriseFail(err, fmt.Sprintf("move downtime '%s'", d.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Downtime '%s' (ID %s) moved to folder '%s'", d.Name, d.ID, toFolder))
	return nil
}

// lookupDowntime finds a downtime by ID, else by name (in folder when given), from the list
func lookupDowntime(ctx context.Context, s *session, ref, folder string) (*openobserve.Downtime, error) {
	list, err := s.client.ListDowntimes(ctx, s.org)
	if err != nil {
		return nil, enterpriseFail(err, "list downtimes")
	}
	if folder != "" {
		folderID, err := requireFolderID(ctx, s.client, s.org, "downtimes", folder)
		if err != nil {
			return nil, err
		}
		list = downtimesInFolder(list, folderID)
	}
	var named []openobserve.Downtime
	for i := range list {
		if list[i].ID == ref {
			return &list[i], nil
		}
		if list[i].Name == ref {
			named = append(named, list[i])
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("downtime '%s' not found", ref))
	case 1:
		return &named[0], nil
	}
	return nil, fmt.Errorf("%d downtimes are named '%s'; pass --folder or the ID", len(named), ref)
}

func downtimesInFolder(list []openobserve.Downtime, folderID string) []openobserve.Downtime {
	var out []openobserve.Downtime
	for _, d := range list {
		if sameFolderID(d.FolderID, folderID) {
			out = append(out, d)
		}
	}
	return out
}

// downtimeTargets resolves folder names and alertRefs to the IDs the server takes, as the operator does
func downtimeTargets(ctx context.Context, client *openobserve.Client, org string, spec *o2types.OpenObserveDowntimeSpec, refs *manifestRefs) ([]openobserve.DowntimeTarget, error) {
	out := make([]openobserve.DowntimeTarget, 0, len(spec.Targets))
	for i, t := range spec.Targets {
		target := openobserve.DowntimeTarget{Module: t.Module, Folders: openobserve.DowntimeTargetFolders{Kind: "all"},
			Tags: t.Tags, IDs: append([]string(nil), t.IDs...), SloMode: t.SloMode, IncidentMode: t.IncidentMode}
		folders := append([]string(nil), t.FolderIDs...)
		for _, name := range t.FolderNames {
			f, err := client.GetFolderByName(ctx, org, downtimeModuleFolders[t.Module], name)
			if err != nil {
				return nil, err
			}
			if f == nil {
				return nil, fmt.Errorf("spec.targets[%d].folderNames: %s folder '%s' does not exist", i, downtimeModuleFolders[t.Module], name)
			}
			folders = append(folders, f.FolderID)
		}
		for _, ref := range t.AlertRefs {
			id, err := refs.alertID(ctx, client, org, ref)
			if err != nil {
				return nil, fmt.Errorf("spec.targets[%d]: %w", i, err)
			}
			target.IDs = append(target.IDs, id)
		}
		if len(folders) > 0 {
			target.Folders = openobserve.DowntimeTargetFolders{Kind: "some", FolderIDs: folders}
		}
		out = append(out, target)
	}
	return out, nil
}

// downtimes exports the active and scheduled downtimes of --folder or of the organization, or the one whose ID is only
func (e *exporter) downtimes(only string) ([]exportedObject, error) {
	list, err := e.client.ListDowntimes(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("downtimes", err)
	}
	names, err := e.folderNames("downtimes")
	if err != nil {
		return nil, err
	}
	if e.opts.folder != "" {
		folderID, err := requireFolderID(e.ctx, e.client, e.org, "downtimes", e.opts.folder)
		if err != nil {
			return nil, err
		}
		list = downtimesInFolder(list, folderID)
	}
	var out []exportedObject
	finished := 0
	for i := range list {
		d := &list[i]
		if (only != "" && d.ID != only) || !e.keep(d.Name) {
			continue
		}
		if openobserve.DowntimeFinished(d.Status) {
			finished++
			continue
		}
		spec, notes, err := openobserve.DowntimeSpecFromServer(d, names[orDefaultFolder(d.FolderID)])
		if err != nil {
			if err := e.skip("downtime", d.Name, err); err != nil {
				return nil, err
			}
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("downtime"), name: d.Name, spec: spec, notes: notes})
	}
	if finished > 0 && only == "" {
		output.PrintWarning(fmt.Sprintf("skipping %s: an ended or cancelled window cannot be applied again", plural(finished, "finished downtime")))
	}
	return out, nil
}

func (p *planner) planDowntime(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveDowntime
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
	targets, err := downtimeTargets(p.ctx, p.client, org, &spec, p.refs)
	if err != nil {
		return nil, err
	}
	folderRef := specFolderRef(spec.FolderName, spec.FolderID)
	plan := &objectPlan{label: "downtime/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		folderID, err := ensureFolderID(ctx, p.client, org, "downtimes", folderRef)
		if err != nil {
			return err
		}
		body, err := openobserve.DowntimeFromSpec(&spec, folderID, targets)
		if err != nil {
			return err
		}
		_, err = p.client.CreateDowntime(ctx, org, body)
		return err
	}}
	list, err := p.client.ListDowntimes(p.ctx, org)
	if err != nil {
		return nil, err
	}
	var matches []openobserve.Downtime
	for _, d := range list {
		// A finished downtime is history; applying the file again schedules a new one.
		if d.Name == spec.Name && !openobserve.DowntimeFinished(d.Status) {
			matches = append(matches, d)
		}
	}
	switch len(matches) {
	case 0:
		return plan, nil
	case 1:
	default:
		return nil, fmt.Errorf("%d active or scheduled downtimes are named '%s'; apply needs exactly one", len(matches), spec.Name)
	}
	current := &matches[0]
	plan.exists = true
	plan.label += " (" + current.ID + ")"
	stored, _, err := openobserve.DowntimeSpecFromServer(current, "")
	if err != nil {
		return nil, err
	}
	want, err := openobserve.DowntimeSpecCanonical(&spec, targets)
	if err != nil {
		return nil, err
	}
	want.FolderName, want.FolderID = "", ""
	if plan.diffs, err = compareSpecs(want, stored, compareRules{}); err != nil {
		return nil, err
	}
	folderDiff, err := p.folderDiff(org, "downtimes", folderRef, current.FolderID)
	if err != nil {
		return nil, err
	}
	plan.diffs = append(plan.diffs, folderDiff...)
	plan.update = func(ctx context.Context) error {
		body, err := openobserve.DowntimeFromSpec(&spec, current.FolderID, targets)
		if err != nil {
			return err
		}
		if err := p.client.UpdateDowntime(ctx, org, current, body); err != nil {
			return err
		}
		if len(folderDiff) == 0 {
			return nil
		}
		to, err := ensureFolderID(ctx, p.client, org, "downtimes", folderRef)
		if err != nil {
			return err
		}
		return p.client.MoveDowntime(ctx, org, current.ID, to)
	}
	return plan, nil
}
