package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// crdIgnored are spec fields that say where an object goes, not what it is, so they are never compared
var crdIgnored = map[string]bool{"configRef": true, "org": true, "folderId": true, "deduplication": true, "test": true, "adopt": true}

// alertKeepUnset are the Alert spec fields an update leaves as stored when the file does not set them
var alertKeepUnset = map[string]bool{
	"template": true, "pendingPeriodSec": true, "notifyOnRecovery": true, "recoveryDestinations": true,
	"keepFiringFor": true, "suppressRepeats": true, "warningDestinations": true, "runbookUrl": true, "priority": true,
	"tags": true, "createsIncident": true, "workflows": true, "oncallTeam": true,
	"queryCondition.promqlWarningValue": true, "queryCondition.promqlRuleMode": true,
	"queryCondition.promqlMultiAlert": true, "queryCondition.sloCondition": true,
	"queryCondition.aggregation.warningValue": true, "queryCondition.aggregation.multiAlert": true,
	"triggerCondition.warningThreshold": true, "triggerCondition.notifyOnWarning": true,
}

// alertServerKeys are raw alert fields the server maintains, or that say where the alert lives
var alertServerKeys = map[string]bool{
	"id": true, "owner": true, "last_triggered_at": true, "last_satisfied_at": true, "updated_at": true,
	"last_edited_by": true, "folder_id": true, "org_id": true,
}

// pipelineServerKeys are raw pipeline fields the server maintains
var pipelineServerKeys = map[string]bool{"id": true, "pipeline_id": true, "version": true, "org": true, "paused_at": true, "last_error": true, "updated_at": true}

// everyField makes every field the file leaves out uncompared, for raw API files
func everyField([]string) bool { return true }

// decodeCRD reads a CRD document into obj
func decodeCRD(doc manifestDoc, obj interface{}) error {
	if err := json.Unmarshal(doc.raw, obj); err != nil {
		return fmt.Errorf("not a valid %s: %w", doc.kind.kind, err)
	}
	return nil
}

// compareSpecs compares a file's spec with the server's, both as plain JSON
func compareSpecs(file, server interface{}, rules compareRules) ([]fieldDiff, error) {
	f, err := toGeneric(file)
	if err != nil {
		return nil, err
	}
	s, err := toGeneric(server)
	if err != nil {
		return nil, err
	}
	ignore := map[string]bool{}
	for k := range crdIgnored {
		ignore[k] = true
	}
	for k := range rules.ignore {
		ignore[k] = true
	}
	rules.ignore = ignore
	return compareValues(f, s, rules), nil
}

// requireName fails for a document that names no object
func requireName(doc manifestDoc, name string) error {
	if name == "" {
		return fmt.Errorf("the %s has no name", doc.kind.name)
	}
	return nil
}

func (p *planner) planTemplate(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveAlertTemplate
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	name := obj.Spec.Name
	if err := requireName(doc, name); err != nil {
		return nil, err
	}
	org, err := p.org(obj.Spec.Org)
	if err != nil {
		return nil, err
	}
	list, err := p.client.ListTemplatesRaw(p.ctx, org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "template/" + name, prefix: "spec", create: func(ctx context.Context) error {
		_, err := p.client.CreateAlertTemplate(ctx, org, &obj)
		return err
	}}
	found := findNamed(list, name, false)
	if found == nil {
		return plan, nil
	}
	plan.exists = true
	plan.update = func(ctx context.Context) error { return p.client.UpdateAlertTemplate(ctx, org, name, &obj) }
	want := obj.Spec
	// Only email templates have a title; the server stores none for the others.
	if want.Type != "email" {
		want.Title = ""
	}
	plan.diffs, err = compareSpecs(want, openobserve.TemplateSpecFromServer(found), compareRules{keepUnset: map[string]bool{"kind": true}})
	return plan, err
}

func (p *planner) planDestination(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveDestination
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	name := obj.Spec.Name
	if err := requireName(doc, name); err != nil {
		return nil, err
	}
	resolved, err := resolveHeadersFrom(&obj.Spec, p.refs)
	if err != nil {
		return nil, err
	}
	org, err := p.org(obj.Spec.Org)
	if err != nil {
		return nil, err
	}
	list, err := classifiedDestinations(p.ctx, p.client, org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "destination/" + name, prefix: "spec", secrets: resolvedValues(resolved), create: func(ctx context.Context) error {
		if path := placeholderPath(obj.Spec); path != "" {
			return fmt.Errorf("spec.%s still holds %s; put the real value in the file", path, openobserve.SecretPlaceholder)
		}
		return p.client.CreateDestination(ctx, org, &obj)
	}}
	var found *destinationEntry
	for i := range list {
		if list[i].name() == name {
			found = &list[i]
		}
	}
	if found == nil {
		return plan, nil
	}
	server, serverNotes, err := openobserve.DestinationSpecFromServer(found.body, found.pipeline)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.update = func(ctx context.Context) error {
		if err := openobserve.KeepDestinationSecrets(&obj.Spec, server); err != nil {
			return err
		}
		return p.client.UpdateDestination(ctx, org, name, &obj)
	}
	want := obj.Spec
	if want.Type == "" || want.Type == "http" {
		want.Method = strings.ToLower(want.Method)
		if want.Method == "" {
			want.Method = "post"
		}
	}
	secrets := secretPaths(serverNotes)
	if _, fileNotes, err := openobserve.DestinationSpecFromServer(destinationAsStored(want), found.pipeline); err == nil {
		for k := range secretPaths(fileNotes) {
			secrets[k] = true
		}
	}
	secret := func(path []string) bool {
		return secrets[strings.Join(path, ".")] || (len(path) > 0 && path[0] == "headers")
	}
	plan.secrets = append(plan.secrets, specSecrets(secret, want, server)...)
	// A resolved header is compared byte for byte and never shown, since the newline trim and reference display are for files.
	exact := func(path []string) bool {
		if len(path) != 2 || path[0] != "headers" {
			return false
		}
		_, ok := resolved[path[1]]
		return ok
	}
	plan.diffs, err = compareSpecs(want, server, compareRules{keepUnset: map[string]bool{"outputFormat": true, "metadata": true}, secret: secret,
		exact: exact})
	withholdResolved(plan.diffs, resolved)
	return plan, err
}

// specSecrets lists the credential strings of specs under the secret rule, for removal from error messages
func specSecrets(secret func([]string) bool, specs ...interface{}) []string {
	var out []string
	for _, spec := range specs {
		if v, err := toGeneric(spec); err == nil {
			out = append(out, secretStrings(v, nil, secret)...)
		}
	}
	return out
}

// destinationAsStored puts the secret-bearing fields of a spec in the server's form, to find which are secret
func destinationAsStored(spec o2types.OpenObserveDestinationSpec) map[string]interface{} {
	headers := map[string]interface{}{}
	for k, v := range spec.Headers {
		headers[k] = v
	}
	meta := map[string]interface{}{}
	for k, v := range spec.Metadata {
		meta[k] = v
	}
	return map[string]interface{}{"name": spec.Name, "type": spec.Type, "url": spec.URL, "headers": headers, "metadata": meta}
}

func secretPaths(notes []openobserve.ExportNote) map[string]bool {
	out := map[string]bool{}
	for _, n := range notes {
		if n.Secret {
			out[strings.Join(n.Path, ".")] = true
		}
	}
	return out
}

// placeholderPath names the first field of spec that still holds the export placeholder, or ""
func placeholderPath(spec o2types.OpenObserveDestinationSpec) string {
	if openobserve.IsSecretPlaceholder(spec.URL) {
		return "url"
	}
	for _, k := range sortedMapKeys(spec.Headers) {
		if openobserve.IsSecretPlaceholder(spec.Headers[k]) {
			return "headers." + k
		}
	}
	for _, k := range sortedMapKeys(spec.Metadata) {
		if openobserve.IsSecretPlaceholder(spec.Metadata[k]) {
			return "metadata." + k
		}
	}
	return ""
}

func (p *planner) planFunction(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveFunction
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	name := obj.Spec.Name
	if err := requireName(doc, name); err != nil {
		return nil, err
	}
	org, err := p.org(obj.Spec.Org)
	if err != nil {
		return nil, err
	}
	list, err := p.client.ListFunctionsRaw(p.ctx, org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "function/" + name, prefix: "spec", create: func(ctx context.Context) error {
		return p.client.CreateFunction(ctx, org, &obj)
	}}
	found := findNamed(list, name, false)
	if found == nil {
		return plan, nil
	}
	plan.exists = true
	plan.update = func(ctx context.Context) error { return p.client.UpdateFunction(ctx, org, name, &obj) }
	plan.diffs, err = compareSpecs(obj.Spec, openobserve.FunctionSpecFromServer(found), compareRules{})
	return plan, err
}

func (p *planner) planFolder(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveFolder
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := requireName(doc, spec.Name); err != nil {
		return nil, err
	}
	if spec.Type == "" {
		return nil, fmt.Errorf("the folder has no type (alerts, dashboards, ...)")
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: fmt.Sprintf("folder/%s (%s)", spec.Name, spec.Type), prefix: "spec", create: func(ctx context.Context) error {
		_, err := p.client.SaveFolder(ctx, org, spec.Type, "", spec.Name, spec.Description, spec.Icon)
		return err
	}}
	found, err := p.client.GetFolderByName(p.ctx, org, spec.Type, spec.Name)
	if err != nil && !isRefused(err) {
		return nil, err
	}
	if found == nil {
		return plan, nil
	}
	plan.exists = true
	plan.update = func(ctx context.Context) error {
		_, err := p.client.SaveFolder(ctx, org, spec.Type, found.FolderID, spec.Name, spec.Description, spec.Icon)
		return err
	}
	plan.diffs, err = compareSpecs(spec, openobserve.FolderSpecFromServer(*found, spec.Type), compareRules{keepUnset: map[string]bool{"icon": true}})
	return plan, err
}

func (p *planner) planAlert(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveAlert
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	name := obj.Spec.Name
	if err := requireName(doc, name); err != nil {
		return nil, err
	}
	org, err := p.org(obj.Spec.Org)
	if err != nil {
		return nil, err
	}
	folderRef := obj.Spec.FolderName
	if folderRef == "" {
		folderRef = obj.Spec.FolderID
	}
	plan := &objectPlan{label: "alert/" + name, prefix: "spec", create: func(ctx context.Context) error {
		folderID, err := ensureFolderID(ctx, p.client, org, "alerts", folderRef)
		if err != nil {
			return err
		}
		obj.Spec.FolderID, obj.Spec.FolderName = folderID, ""
		_, err = p.client.CreateAlert(ctx, org, &obj)
		return err
	}}
	existing, err := p.lookupManifestAlert(org, name, folderRef)
	if err != nil || existing == nil {
		return plan, err
	}
	plan.exists = true
	plan.update = func(ctx context.Context) error { return p.updateAlert(ctx, org, existing, &obj, folderRef) }
	stored, err := p.client.GetAlertRaw(p.ctx, org, existing.AlertID)
	if err != nil {
		return nil, err
	}
	serverFolder, err := p.folderName(org, "alerts", existing.FolderID, existing.FolderName)
	if err != nil {
		return nil, err
	}
	server, _, err := openobserve.AlertSpecFromServer(stored, serverFolder)
	if err != nil {
		return nil, err
	}
	want, err := openobserve.CanonicalAlertSpec(obj.Spec)
	if err != nil {
		return nil, err
	}
	if want.FolderName, err = p.folderName(org, "alerts", folderRef, ""); err != nil {
		return nil, err
	}
	server.FolderName = folderOrDefault(server.FolderName)
	keep := map[string]bool{}
	for k := range alertKeepUnset {
		keep[k] = true
	}
	// The server derives a SQL alert's aggregation from the query and an update keeps it.
	keep["queryCondition.aggregation"] = want.QueryCondition.Type == "sql"
	plan.diffs, err = compareSpecs(want, server, compareRules{keepUnset: keep})
	return plan, err
}

// lookupManifestAlert finds the alert a document updates; a name the files repeat matches only in the document's folder
func (p *planner) lookupManifestAlert(org, name, folderRef string) (*openobserve.AlertListItem, error) {
	if p.repeatsName("alert", name, org) {
		// Another document of the name may already sit in a different folder, which must not be moved here.
		folder, err := findFolder(p.ctx, p.client, org, "alerts", folderRef)
		if err != nil || folder == nil {
			return nil, err
		}
		return lookupAlert(p.ctx, p.client, org, name, folder.FolderID)
	}
	existing, err := lookupAlert(p.ctx, p.client, org, name, "")
	if err != nil && folderRef != "" && strings.Contains(err.Error(), "exists in folders") {
		existing, err = lookupAlert(p.ctx, p.client, org, name, folderRef)
	}
	return existing, err
}

// updateAlert moves the alert to the spec's folder when it is elsewhere, then updates it in place
func (p *planner) updateAlert(ctx context.Context, org string, existing *openobserve.AlertListItem, obj *o2types.OpenObserveAlert, folderRef string) error {
	targetID, err := ensureFolderID(ctx, p.client, org, "alerts", folderRef)
	if err != nil {
		return err
	}
	obj.Spec.FolderID, obj.Spec.FolderName = targetID, ""
	currentID, err := p.client.FindAlertFolder(ctx, org, existing.AlertID, existing.FolderID)
	if err != nil {
		return err
	}
	if currentID != "" && currentID != targetID {
		if err := p.client.MoveAlerts(ctx, org, currentID, targetID, []string{existing.AlertID}); err != nil {
			return fmt.Errorf("failed to move it to folder '%s': %w", targetID, err)
		}
	}
	return p.client.UpdateAlert(ctx, org, existing.AlertID, obj)
}

// folderName returns the name of a folder given by name or ID, "default" for none; a folder that does not exist
// yet keeps the given reference, which an apply creates it under
func (p *planner) folderName(org, folderType, ref, known string) (string, error) {
	if known != "" {
		return known, nil
	}
	if ref == "" || ref == "default" {
		return "default", nil
	}
	folder, err := findFolder(p.ctx, p.client, org, folderType, ref)
	if err != nil {
		// A failed lookup read as the reference itself would show a folder change that is not there.
		return "", err
	}
	if folder == nil {
		return ref, nil
	}
	return folder.Name, nil
}

// repeatsName reports whether the files hold more than one document of kind and name going to org once --org and the profile apply
func (p *planner) repeatsName(kind, name, org string) bool {
	if p.refs == nil {
		return false
	}
	n := 0
	for _, s := range p.refs.specNames[kind] {
		if s.name != name {
			continue
		}
		// An organization that does not resolve counts, so a doubt keeps the lookup to the document's folder.
		if specOrg, err := p.org(s.org); err != nil || specOrg == org {
			n++
		}
	}
	return n > 1
}

func folderOrDefault(name string) string {
	if name == "" {
		return "default"
	}
	return name
}

func (p *planner) planPipeline(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObservePipeline
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	name := obj.Spec.Name
	if err := requireName(doc, name); err != nil {
		return nil, err
	}
	if obj.Spec.Source.StreamType == "" {
		obj.Spec.Source.StreamType = "logs"
	}
	if obj.Spec.Source.SourceType == "" {
		obj.Spec.Source.SourceType = "realtime"
	}
	org, err := p.org(obj.Spec.Org)
	if err != nil {
		return nil, err
	}
	list, err := p.client.ListPipelinesRaw(p.ctx, org)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "pipeline/" + name, create: func(ctx context.Context) error {
		_, err := p.client.CreatePipeline(ctx, org, &obj)
		return err
	}}
	// The server stores pipeline names in lower case.
	found := findNamed(list, name, true)
	if found == nil {
		return plan, nil
	}
	server, _, err := openobserve.PipelineSpecFromServer(found)
	if err != nil {
		return nil, err
	}
	id, version := pipelineIDAndVersion(found)
	plan.exists = true
	plan.update = func(ctx context.Context) error {
		if id == "" {
			return noPipelineID(name)
		}
		return p.client.UpdatePipeline(ctx, org, id, version, &obj)
	}
	want, err := openobserve.PipelineComparable(obj.Spec)
	if err != nil {
		return nil, err
	}
	have, err := openobserve.PipelineComparable(server)
	if err != nil {
		return nil, err
	}
	plan.diffs = compareValues(want, have, compareRules{partial: func(path []string) bool {
		return (len(path) >= 3 && path[0] == "nodes") || (len(path) >= 2 && path[0] == "query")
	}})
	return plan, nil
}

// pipelineIDAndVersion reads the ID and version a pipeline update must send
func pipelineIDAndVersion(p map[string]interface{}) (string, *int64) {
	id, _ := p["pipeline_id"].(string)
	if id == "" {
		id, _ = p["id"].(string)
	}
	if v, ok := p["version"].(float64); ok {
		n := int64(v)
		return id, &n
	}
	return id, nil
}

func (p *planner) planDashboard(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveDashboard
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	title := obj.Spec.Title
	if title == "" {
		return nil, fmt.Errorf("the dashboard has no title")
	}
	org, err := p.org(obj.Spec.Org)
	if err != nil {
		return nil, err
	}
	folderRef := folderOrDefault(obj.Spec.FolderName)
	plan := &objectPlan{label: "dashboard/" + title, prefix: "spec", create: func(ctx context.Context) error {
		folderID, err := ensureFolderID(ctx, p.client, org, "dashboards", folderRef)
		if err != nil {
			return err
		}
		_, err = p.client.CreateDashboard(ctx, org, folderID, &obj)
		return err
	}}
	folder, err := findFolder(p.ctx, p.client, org, "dashboards", folderRef)
	if err != nil && !isRefused(err) {
		return nil, err
	}
	if folder == nil {
		return plan, nil
	}
	matches, err := p.client.GetDashboardsByTitle(p.ctx, org, folder.FolderID, title)
	if err != nil {
		return nil, err
	}
	switch len(matches) {
	case 0:
		return plan, nil
	case 1:
	default:
		return nil, fmt.Errorf("%d dashboards titled '%s' are in folder '%s'; update one by ID with 'o2 dashboard update'", len(matches), title, folderRef)
	}
	dash, hash, err := p.client.GetDashboardRaw(p.ctx, org, matches[0].DashboardID)
	if err != nil || dash == nil {
		return nil, fmt.Errorf("failed to read dashboard %s: %v", matches[0].DashboardID, err)
	}
	server, err := openobserve.DashboardSpecFromServer(dash, folder.Name)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.label += " (" + matches[0].DashboardID + ")"
	plan.update = func(ctx context.Context) error {
		return p.client.UpdateDashboard(ctx, org, matches[0].DashboardID, folder.FolderID, hash, &obj)
	}
	want := obj.Spec
	want.FolderName = folder.Name
	server.FolderName = folder.Name
	plan.diffs, err = compareSpecs(dashboardComparable(want), dashboardComparable(server), compareRules{
		partial: func(path []string) bool { return len(path) >= 2 && path[0] == "dashboard" }, nullSet: true,
	})
	return plan, err
}

// dashboardComparable is a dashboard spec with its dashboard JSON as an object, without the fields the server keeps
func dashboardComparable(spec o2types.OpenObserveDashboardSpec) map[string]interface{} {
	body := map[string]interface{}{}
	_ = json.Unmarshal(spec.Dashboard.Raw, &body)
	description := spec.Description
	// The operator sends the dashboard JSON's own description when the spec has none.
	if d, ok := body["description"].(string); ok && description == "" {
		description = d
	}
	for _, k := range openobserve.DashboardServerKeys() {
		delete(body, k)
	}
	return map[string]interface{}{"title": spec.Title, "description": description, "folderName": spec.FolderName, "dashboard": body}
}

// isRefused reports a 403, which Enterprise and Cloud answer for an object that does not exist as well
func isRefused(err error) bool {
	return strings.Contains(err.Error(), "status 403")
}

// sortedMapKeys returns the keys of m in order
func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
