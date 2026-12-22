package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// defaultConfigRef is the OpenObserveConfig an exported CRD refers to unless --config-ref says otherwise
const defaultConfigRef = "openobserve-account"

// exportTimeout bounds a whole export, which reads every object of the kinds asked for
const exportTimeout = 30 * time.Minute

// crdConfigRef and crdNamespace are the --config-ref and --namespace values of 'get -o crd'
var crdConfigRef, crdNamespace string

// exportOptions are the export command's flags
type exportOptions struct {
	kinds      []string
	folder     string
	dir        string
	configRef  string
	namespace  string
	namePrefix string
	// kindsGiven is set when --kind was on the command line, even naming exactly the default kinds
	kindsGiven bool
	// names are the metadata.names given out so far, shared by the documents and the references between them
	names *resourceNames
}

// resourceNames gives every exported object a metadata.name unique within its kind
type resourceNames struct {
	byKey map[string]string
	used  map[string]bool
}

// exporter reads server objects of one organization and maps them to CRD specs
type exporter struct {
	ctx    context.Context
	client *openobserve.Client
	org    string
	opts   exportOptions
	// withComposites is set when composite alerts are exported as their own kind, so the alert export passes them silently
	withComposites bool
	// kinds are the kinds being exported, so one kind can refer to another exported with it
	kinds []crdKind
	// statusPageRefs are the metadata.names of the exported pages whose name no other page has, by page ID, for their domains
	statusPageRefs map[string]string
	// statusPagesExported are the IDs of the pages this export wrote, whose domains it exports; nil when it exports no pages
	statusPagesExported map[string]bool
}

func newResourceNames() *resourceNames {
	return &resourceNames{byKey: map[string]string{}, used: map[string]bool{}}
}

// named returns the metadata.name of the object of kind whose server identity is key, the same on every call
func (r *resourceNames) named(kind crdKind, key string) string {
	return r.namedAs(kind, key, key)
}

// namedAs is named for an object whose server identity key is not its name, deriving the metadata.name from name on the first call
func (r *resourceNames) namedAs(kind crdKind, key, name string) string {
	if out, ok := r.byKey[kind.kind+"/"+key]; ok {
		return out
	}
	out := r.fresh(kind, name)
	r.byKey[kind.kind+"/"+key] = out
	return out
}

// fresh returns an unused metadata.name for name, suffixed -2, -3, ... when two objects map to the same one
func (r *resourceNames) fresh(kind crdKind, name string) string {
	base := crdResourceName(kind, name)
	out := base
	for i := 2; r.used[kind.kind+"/"+out]; i++ {
		suffix := fmt.Sprintf("-%d", i)
		out = strings.TrimRight(base[:min(len(base), 63-len(suffix))], "-") + suffix
	}
	r.used[kind.kind+"/"+out] = true
	return out
}

func newExportCmd() *cobra.Command {
	opts := exportOptions{}
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export server objects as Kubernetes operator CRDs",
		Long:  longExport,
		Example: `  o2 export --kind alert,template,destination --dir ./crds
  o2 export --kind dashboard,alert --folder Production --dir ./crds --config-ref openobserve-prod
  o2 export --kind function > functions.yaml
  o2 export --kind pipeline --name-prefix team_a_ --namespace observability`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.kindsGiven = cmd.Flags().Changed("kind")
			return runExport(opts)
		},
	}
	every := make([]string, 0, len(crdKinds))
	var explicitOnly []string
	for _, k := range crdKinds {
		every = append(every, k.name)
		if !k.defaultExport {
			explicitOnly = append(explicitOnly, k.name)
		}
	}
	usage := "kinds to export: " + strings.Join(every, ", ")
	if len(explicitOnly) > 0 {
		usage += "; " + strings.Join(explicitOnly, ", ") + " only when named"
	}
	cmd.Flags().StringSliceVar(&opts.kinds, "kind", allKindNames(), usage)
	cmd.Flags().StringVar(&opts.folder, "folder", "", "only alerts, dashboards and folders in this folder (name or ID)")
	cmd.Flags().StringVar(&opts.dir, "dir", "", "write one file per object under DIR/<kind>/ instead of printing to stdout")
	cmd.Flags().StringVar(&opts.configRef, "config-ref", defaultConfigRef, "name of the OpenObserveConfig the CRDs refer to")
	cmd.Flags().StringVar(&opts.namespace, "namespace", "", "metadata.namespace of the CRDs (default: none)")
	cmd.Flags().StringVar(&opts.namePrefix, "name-prefix", "", "only objects whose name (dashboards: title) starts with this")
	return cmd
}

// addCRDFlags adds the flags that shape 'get -o crd' output
func addCRDFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&crdConfigRef, "config-ref", defaultConfigRef, "with -o crd: name of the OpenObserveConfig the CRD refers to")
	cmd.Flags().StringVar(&crdNamespace, "namespace", "", "with -o crd: metadata.namespace of the CRD")
}

// addCRDFlagsToGets gives every get command of an exportable kind, in both command forms, the -o crd flags
func addCRDFlagsToGets(root *cobra.Command) {
	for _, parent := range root.Commands() {
		if parent.Name() == "get" {
			for _, c := range parent.Commands() {
				if _, ok := kindByName(c.Name()); ok {
					addCRDFlags(c)
				}
			}
			continue
		}
		if _, ok := kindByName(parent.Name()); !ok {
			continue
		}
		for _, c := range parent.Commands() {
			if c.Name() == "get" {
				addCRDFlags(c)
			}
		}
	}
}

func runExport(opts exportOptions) error {
	var kinds []crdKind
	for _, name := range opts.kinds {
		k, ok := kindByName(strings.TrimSpace(name))
		if !ok {
			return fmt.Errorf("unknown kind %q for --kind", name)
		}
		kinds = append(kinds, k)
	}
	ctx, cancel := context.WithTimeout(context.Background(), exportTimeout)
	defer cancel()
	opts.names = newResourceNames()
	e, err := newExporter(ctx, opts)
	if err != nil {
		return err
	}
	e.withComposites = containsKind(kinds, kindOf("composite-alert"))
	e.kinds = kinds
	var objs []exportedObject
	for _, k := range crdKinds {
		if !containsKind(kinds, k) {
			continue
		}
		got, err := e.collect(k)
		if err = skipFeatureOff(k, err, opts.kindsGiven); err != nil {
			return fail(err, fmt.Sprintf("Failed to export %s: %v", k.plural, err))
		}
		// Names are given out as objects are collected, so they do not depend on which later kinds refer to them.
		for _, obj := range got {
			if obj.key != "" {
				e.resourceName(k.name, obj.key)
			}
		}
		objs = append(objs, got...)
	}
	if len(objs) == 0 {
		output.PrintWarning("No objects to export")
		return nil
	}
	return writeExport(objs, opts)
}

// newExporter opens a session for the profile's organization, or --org
func newExporter(ctx context.Context, opts exportOptions) (*exporter, error) {
	s, err := openSession(ctx)
	if err != nil {
		return nil, err
	}
	return &exporter{ctx: ctx, client: s.client.WithContext(ctx), org: s.org, opts: opts}, nil
}

func containsKind(kinds []crdKind, k crdKind) bool {
	for _, c := range kinds {
		if c.kind == k.kind {
			return true
		}
	}
	return false
}

// writeExport prints the documents to stdout, or writes one file each under --dir
func writeExport(objs []exportedObject, opts exportOptions) error {
	names := opts.names
	if names == nil {
		names = newResourceNames()
	}
	var stdout []byte
	for _, obj := range objs {
		// Names collide when two folders hold an alert or dashboard of the same name, or two names normalize alike.
		var name string
		if obj.key != "" {
			name = names.named(obj.kind, obj.key)
		} else {
			name = names.fresh(obj.kind, obj.name)
		}
		doc, err := renderCRD(obj, name, opts.namespace)
		if err != nil {
			return err
		}
		if opts.dir == "" {
			if len(stdout) > 0 {
				stdout = append(stdout, "---\n"...)
			}
			stdout = append(stdout, doc...)
			continue
		}
		dir := filepath.Join(opts.dir, obj.kind.plural)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("failed to create %s: %w", dir, err)
		}
		// Exported settings can still identify internal hosts, so files are private like the CLI's config.
		if err := writePrivateFile(filepath.Join(dir, name+".yaml"), doc); err != nil {
			return fmt.Errorf("failed to write %s: %w", filepath.Join(dir, name+".yaml"), err)
		}
	}
	if opts.dir == "" {
		_, err := output.Stdout.Write(stdout)
		return err
	}
	output.PrintSuccess(fmt.Sprintf("Exported %d objects to %s", len(objs), opts.dir))
	return nil
}

// writePrivateFile writes data to path with mode 0600, also when path already exists with a wider mode
func writePrivateFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	// An existing file keeps its mode on O_TRUNC, so it is narrowed before anything is written.
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// keep reports whether a name passes --name-prefix
func (e *exporter) keep(name string) bool {
	return strings.HasPrefix(name, e.opts.namePrefix)
}

// skip warns about an object that has no CRD form; other errors stop the export
func (e *exporter) skip(kind, name string, err error) error {
	if errors.Is(err, openobserve.ErrNotExportable) {
		output.PrintWarning(fmt.Sprintf("skipping %s '%s': %v", kind, name, err))
		return nil
	}
	return err
}

// resourceName is the metadata.name the exported object of kind with server identity key gets, for a reference to it
func (e *exporter) resourceName(kind, key string) string {
	return e.names().named(kindOf(kind), key)
}

// names are the metadata.names given out in this export
func (e *exporter) names() *resourceNames {
	if e.opts.names == nil {
		e.opts.names = newResourceNames()
	}
	return e.opts.names
}

func (e *exporter) configRef() o2types.ConfigReference {
	return o2types.ConfigReference{Name: e.opts.configRef}
}

// collect exports every object of kind that passes the filters
func (e *exporter) collect(k crdKind) ([]exportedObject, error) {
	switch k.name {
	case "stream":
		return e.streams("", "")
	case "saved-view":
		return e.savedViews("", "")
	case "template":
		return e.templates("")
	case "destination":
		return e.destinations("")
	case "function":
		return e.functions("")
	case "folder":
		return e.folders("", "")
	case "alert":
		return e.alerts("")
	case "composite-alert":
		return e.compositeAlerts("")
	case "slo":
		return e.slos("")
	case "synthetic":
		return e.synthetics("")
	case "pipeline":
		return e.pipelines("")
	default:
		if k.collect != nil {
			return k.collect(e)
		}
		return e.dashboards("")
	}
}

// templates exports the organization's own templates, or only the one named only
func (e *exporter) templates(only string) ([]exportedObject, error) {
	list, err := e.client.ListTemplatesRaw(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, t := range list {
		spec := openobserve.TemplateSpecFromServer(t)
		if (only != "" && spec.Name != only) || (only == "" && (openobserve.IsSystemTemplate(t) || !e.keep(spec.Name))) {
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("template"), name: spec.Name, spec: spec})
	}
	return out, nil
}

// destinations exports alert and pipeline destinations with their secrets replaced by the placeholder
func (e *exporter) destinations(only string) ([]exportedObject, error) {
	list, err := classifiedDestinations(e.ctx, e.client, e.org)
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, d := range list {
		name := d.name()
		if (only != "" && name != only) || !e.keep(name) {
			continue
		}
		spec, notes, err := openobserve.DestinationSpecFromServer(d.body, d.pipeline)
		if err != nil {
			if err := e.skip("destination", name, err); err != nil {
				return nil, err
			}
			continue
		}
		openobserve.RedactDestinationSecrets(&spec, notes)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("destination"), name: name, spec: spec, notes: notes})
	}
	return out, nil
}

func (e *exporter) functions(only string) ([]exportedObject, error) {
	list, err := e.client.ListFunctionsRaw(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, f := range list {
		spec := openobserve.FunctionSpecFromServer(f)
		if (only != "" && spec.Name != only) || !e.keep(spec.Name) {
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("function"), name: spec.Name, spec: spec})
	}
	return out, nil
}

// folders exports alert and dashboard folders, or the folders of folderType named or numbered only
func (e *exporter) folders(only, folderType string) ([]exportedObject, error) {
	types := []string{"alerts", "dashboards"}
	if folderType != "" {
		types = []string{folderType}
	}
	match := only
	if match == "" {
		match = e.opts.folder
	}
	var out []exportedObject
	for _, t := range types {
		list, err := e.client.ListFolders(e.ctx, e.org, t)
		if err != nil {
			return nil, fmt.Errorf("listing %s folders: %w", t, err)
		}
		for _, f := range list {
			// The default folder always exists and cannot be created or deleted.
			if f.FolderID == "default" || (match != "" && f.Name != match && f.FolderID != match) || !e.keep(f.Name) {
				continue
			}
			spec := openobserve.FolderSpecFromServer(f, t)
			spec.ConfigRef = e.configRef()
			out = append(out, exportedObject{kind: kindOf("folder"), name: t + "-" + f.Name, spec: spec})
		}
	}
	return out, nil
}

// alerts exports the alerts in --folder, or in every folder the account can see, or the one alert only refers to
func (e *exporter) alerts(only string) ([]exportedObject, error) {
	names, err := e.folderNames("alerts")
	if err != nil {
		return nil, err
	}
	var items []openobserve.AlertListItem
	switch {
	case only != "":
		item, err := lookupAlert(e.ctx, e.client, e.org, only, e.opts.folder)
		if err != nil {
			return nil, err
		}
		if item == nil {
			return nil, fmt.Errorf("%s", alertNotFoundMessage(only, e.opts.folder))
		}
		items = []openobserve.AlertListItem{*item}
	case e.opts.folder != "":
		folderID, err := requireFolderID(e.ctx, e.client, e.org, "alerts", e.opts.folder)
		if err != nil {
			return nil, err
		}
		list, err := e.client.ListAlertsWithFolder(e.org, folderID)
		if err != nil {
			return nil, err
		}
		for _, a := range list.List {
			if a.FolderID == "" {
				a.FolderID = folderID
			}
			items = append(items, a)
		}
	default:
		if items, err = e.allAlerts(); err != nil {
			return nil, err
		}
	}
	var out []exportedObject
	for _, item := range items {
		if !e.keep(item.Name) {
			continue
		}
		raw, err := e.client.GetAlertRaw(e.ctx, e.org, item.AlertID)
		if err != nil {
			return nil, fmt.Errorf("reading alert '%s': %w", item.Name, err)
		}
		if t, _ := raw["alert_type"].(string); t == "composite" {
			switch {
			case only != "":
				return nil, fmt.Errorf("'%s' is a composite alert; use 'o2 alert composite get %s -o crd'", item.Name, only)
			case !e.withComposites:
				output.PrintWarning(fmt.Sprintf("skipping composite alert '%s': export it with --kind composite-alert", item.Name))
			}
			continue
		}
		folderName := item.FolderName
		if folderName == "" {
			folderName = names[item.FolderID]
		}
		spec, notes, err := openobserve.AlertSpecFromServer(raw, folderName)
		if err != nil {
			if err := e.skip("alert", item.Name, err); err != nil {
				return nil, err
			}
			continue
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("alert"), name: item.Name, spec: spec, notes: notes})
	}
	return out, nil
}

// allAlerts lists the organization's alerts: the organization-wide list, unless refused, merged with every folder's
func (e *exporter) allAlerts() ([]openobserve.AlertListItem, error) {
	return listAllAlerts(e.ctx, e.client, e.org)
}

// folderNames maps the folder IDs of folderType to their names
func (e *exporter) folderNames(folderType string) (map[string]string, error) {
	list, err := e.client.ListFolders(e.ctx, e.org, folderType)
	if err != nil {
		return nil, fmt.Errorf("listing %s folders: %w", folderType, err)
	}
	names := map[string]string{"default": "default"}
	for _, f := range list {
		names[f.FolderID] = f.Name
	}
	return names, nil
}

func (e *exporter) pipelines(only string) ([]exportedObject, error) {
	list, err := e.client.ListPipelinesRaw(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	var out []exportedObject
	for _, p := range list {
		name, _ := p["name"].(string)
		id, _ := p["pipeline_id"].(string)
		if (only != "" && !strings.EqualFold(name, only) && id != only) || !e.keep(name) {
			continue
		}
		spec, notes, err := openobserve.PipelineSpecFromServer(p)
		if err != nil {
			return nil, err
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("pipeline"), name: name, spec: spec, notes: notes})
	}
	return out, nil
}

// dashboards exports the dashboards of --folder, or of every dashboard folder, or the one whose ID is only
func (e *exporter) dashboards(only string) ([]exportedObject, error) {
	names, err := e.folderNames("dashboards")
	if err != nil {
		return nil, err
	}
	type ref struct{ id, folderID string }
	var refs []ref
	switch {
	case only != "":
		folderID, err := e.client.FindDashboardFolder(e.ctx, e.org, only, "")
		if err != nil {
			return nil, err
		}
		refs = []ref{{only, folderID}}
	default:
		folders := []string{}
		if e.opts.folder != "" {
			id, err := requireFolderID(e.ctx, e.client, e.org, "dashboards", e.opts.folder)
			if err != nil {
				return nil, err
			}
			folders = append(folders, id)
		} else {
			for id := range names {
				folders = append(folders, id)
			}
		}
		sort.Strings(folders)
		for _, folderID := range folders {
			list, err := e.client.ListDashboards(e.ctx, e.org, folderID)
			if err != nil {
				return nil, fmt.Errorf("listing dashboards in folder '%s': %w", folderID, err)
			}
			for _, d := range list {
				if e.keep(d.Title) {
					refs = append(refs, ref{d.DashboardID, folderID})
				}
			}
		}
	}
	var out []exportedObject
	for _, r := range refs {
		dash, _, err := e.client.GetDashboardRaw(e.ctx, e.org, r.id)
		if err != nil {
			return nil, fmt.Errorf("reading dashboard '%s': %w", r.id, err)
		}
		if dash == nil {
			return nil, fmt.Errorf("dashboard '%s' not found", r.id)
		}
		spec, err := openobserve.DashboardSpecFromServer(dash, names[r.folderID])
		if err != nil {
			return nil, err
		}
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("dashboard"), name: spec.Title, spec: spec})
	}
	return out, nil
}

// runGetCRD prints one object as a CRD, for 'o2 <kind> get NAME -o crd'
func runGetCRD(kind, ref, folder, folderType string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	e, err := newExporter(ctx, exportOptions{folder: folder, configRef: crdConfigRef, namespace: crdNamespace})
	if err != nil {
		return err
	}
	var objs []exportedObject
	switch kind {
	case "template":
		objs, err = e.templates(ref)
	case "destination":
		objs, err = e.destinations(ref)
	case "function":
		objs, err = e.functions(ref)
	case "folder":
		objs, err = e.folders(ref, folderType)
	case "alert":
		objs, err = e.alerts(ref)
	case "pipeline":
		objs, err = e.pipelines(ref)
	default:
		objs, err = e.dashboards(ref)
	}
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to export %s '%s': %v", kind, ref, err))
	}
	if len(objs) == 0 {
		return fail(errors.New("not found"), fmt.Sprintf("%s '%s' not found", kind, ref))
	}
	return writeExport(objs[:1], exportOptions{namespace: crdNamespace})
}

// destinationEntry is a stored destination and the module it belongs to
type destinationEntry struct {
	body     map[string]interface{}
	pipeline bool
}

func (d destinationEntry) name() string {
	s, _ := d.body["name"].(string)
	return s
}

// classifiedDestinations lists alert and pipeline destinations, telling them apart by the module they are listed in
func classifiedDestinations(ctx context.Context, client *openobserve.Client, org string) ([]destinationEntry, error) {
	alerts, err := client.ListDestinationsRaw(ctx, org, "alert")
	if err != nil {
		return nil, err
	}
	pipes, err := client.ListDestinationsRaw(ctx, org, "pipeline")
	if err != nil {
		return nil, err
	}
	inAlerts := map[string]bool{}
	for _, d := range alerts {
		name, _ := d["name"].(string)
		inAlerts[name] = true
	}
	ignored := len(pipes) > 0
	for _, d := range pipes {
		name, _ := d["name"].(string)
		if !inAlerts[name] {
			ignored = false
		}
	}
	var out []destinationEntry
	for _, d := range alerts {
		out = append(out, destinationEntry{body: d, pipeline: ignored && isPipelineDestination(d)})
	}
	if !ignored {
		for _, d := range pipes {
			out = append(out, destinationEntry{body: d, pipeline: true})
		}
	}
	return out, nil
}

// isPipelineDestination guesses the module of a destination from a server that ignores ?module=
func isPipelineDestination(d map[string]interface{}) bool {
	typeName, _ := d["destination_type_name"].(string)
	template, _ := d["template"].(string)
	return typeName != "" && template == ""
}
