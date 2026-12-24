package commands

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// compositeServerKeys are raw composite fields the server maintains or that say where the composite lives
var compositeServerKeys = map[string]bool{
	"id": true, "folderId": true, "folder_id": true, "owner": true, "children": true, "evaluation": true,
	"scheduler_job_present": true, "last_triggered_at": true, "last_satisfied_at": true, "updated_at": true, "last_edited_by": true,
}

// sloServerKeys are raw SLO fields the server maintains or that say where the SLO lives
var sloServerKeys = map[string]bool{
	"id": true, "org": true, "folder_id": true, "owner": true, "definition_generation": true, "groups_reserved": true, "status": true,
}

// syntheticServerKeys are raw synthetic fields the server maintains or that say where the check lives
var syntheticServerKeys = map[string]bool{
	"id": true, "org_id": true, "folder_id": true, "owner": true, "created_at": true, "updated_at": true, "next_run_at": true,
	"last_triggered_at": true, "last_check_status": true, "environments": true,
}

// manifestRefs are what documents of the same files refer to, by metadata.name and then metadata.namespace
type manifestRefs struct {
	alerts  map[string]map[string]o2types.OpenObserveAlertSpec
	secrets map[string]map[string]map[string]string
	// secretLabels are the labels of every Secret in secrets, by the same name and namespace
	secretLabels map[string]map[string]map[string]string
	// named holds every CRD document by kind name, metadata.name and namespace, for references such as patternRef and teamRef
	named map[string]map[string]map[string]manifestDoc
	// ns is the namespace of the document whose references are resolved, set by in
	ns string
	// err is the first Secret reference secret could not resolve unambiguously, since it returns no error
	err error
	// specNames are the spec name and organization of every Alert and SLO document, by kind name, to tell names the files repeat
	specNames map[string][]specName
}

// Format prints refs with every verb, %#v included, as counts and the namespace, never a Secret value or an indexed document
func (r manifestRefs) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "manifestRefs{ns: %q, alerts: %d, secrets: %d withheld, named: %d, specNames: %d}", r.ns, len(r.alerts), len(r.secrets),
		len(r.named), len(r.specNames))
}

// specName is a document's spec name and its own organization, before --org and the profile apply
type specName struct {
	name string
	org  string
}

// collectRefs indexes the Alert and Secret documents and returns the documents without the Secrets, which are never applied
func collectRefs(docs []manifestDoc) (*manifestRefs, []manifestDoc, error) {
	refs := &manifestRefs{alerts: map[string]map[string]o2types.OpenObserveAlertSpec{}, secrets: map[string]map[string]map[string]string{},
		secretLabels: map[string]map[string]map[string]string{}, named: map[string]map[string]map[string]manifestDoc{}, specNames: map[string][]specName{}}
	var rest []manifestDoc
	for _, doc := range docs {
		if err := refs.index(doc); err != nil {
			return nil, nil, err
		}
		switch doc.kind.kind {
		case secretKind.kind:
			name, values, err := decodeSecret(doc)
			if err != nil {
				return nil, nil, err
			}
			ns := docNamespace(doc)
			if refs.secrets[name] == nil {
				refs.secrets[name] = map[string]map[string]string{}
			}
			if _, dup := refs.secrets[name][ns]; dup {
				return nil, nil, fmt.Errorf("%s: Secret %s is in the files twice in namespace %q", doc.source, name, ns)
			}
			refs.secrets[name][ns] = values
			if refs.secretLabels[name] == nil {
				refs.secretLabels[name] = map[string]map[string]string{}
			}
			refs.secretLabels[name][ns] = secretDocLabels(doc)
			continue
		case kindOf("alert").kind:
			if doc.crd {
				var obj o2types.OpenObserveAlert
				if err := decodeCRD(doc, &obj); err == nil && obj.Name != "" {
					if refs.alerts[obj.Name] == nil {
						refs.alerts[obj.Name] = map[string]o2types.OpenObserveAlertSpec{}
					}
					refs.alerts[obj.Name][obj.Namespace] = obj.Spec
				}
				refs.specNames["alert"] = append(refs.specNames["alert"], specName{name: obj.Spec.Name, org: obj.Spec.Org})
			}
		case kindOf("slo").kind:
			refs.specNames["slo"] = append(refs.specNames["slo"], sloSpecName(doc))
		}
		rest = append(rest, doc)
	}
	return refs, rest, nil
}

// sloSpecName is an SLO document's name and organization; a raw body's org is never used
func sloSpecName(doc manifestDoc) specName {
	if doc.crd {
		var obj o2types.OpenObserveSLO
		_ = decodeCRD(doc, &obj)
		return specName{name: obj.Spec.Name, org: obj.Spec.Org}
	}
	var body struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(doc.raw, &body)
	return specName{name: body.Name}
}

// in returns the references as seen from a document in namespace ns
func (r *manifestRefs) in(ns string) *manifestRefs {
	if r == nil {
		return nil
	}
	scoped := *r
	scoped.ns, scoped.err = ns, nil
	return &scoped
}

// lookupErr is the first Secret reference that named Secrets in several namespaces
func (r *manifestRefs) lookupErr() error {
	if r == nil {
		return nil
	}
	return r.err
}

// inNamespace picks the entry seen from namespace ns: its own, else one without a namespace; without ns, a lone entry, never one of several
func inNamespace[T any](byNS map[string]T, ns, what string) (T, bool, error) {
	var zero T
	if v, ok := byNS[ns]; ok {
		return v, true, nil
	}
	if v, ok := byNS[""]; ok {
		return v, true, nil
	}
	if ns != "" || len(byNS) == 0 {
		return zero, false, nil
	}
	namespaces := make([]string, 0, len(byNS))
	for k, v := range byNS {
		if len(byNS) == 1 {
			return v, true, nil
		}
		namespaces = append(namespaces, k)
	}
	sort.Strings(namespaces)
	return zero, false, fmt.Errorf("%s is in namespaces %s of the files; give the document that refers to it a metadata.namespace", what, strings.Join(namespaces, ", "))
}

// decodeSecret reads a Secret document's name and values from data (base64) and stringData
func decodeSecret(doc manifestDoc) (string, map[string]string, error) {
	var obj struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Data       map[string]string `json:"data"`
		StringData map[string]string `json:"stringData"`
	}
	if err := json.Unmarshal(doc.raw, &obj); err != nil || obj.Metadata.Name == "" {
		return "", nil, fmt.Errorf("%s: a Secret needs metadata.name and string data", doc.source)
	}
	values := map[string]string{}
	for k, v := range obj.Data {
		decoded, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return "", nil, fmt.Errorf("%s: Secret %s: data.%s is not base64", doc.source, obj.Metadata.Name, k)
		}
		values[k] = string(decoded)
	}
	for k, v := range obj.StringData {
		values[k] = v
	}
	return obj.Metadata.Name, values, nil
}

// secret returns key of the Secret name given in the files; an ambiguous name is reported by lookupErr
func (r *manifestRefs) secret(name, key string) (string, bool) {
	v, ok, err := r.secretIn(name, key)
	if err != nil && r.err == nil {
		r.err = err
	}
	return v, ok
}

// secretIn returns key of the Secret name seen from the references' namespace
func (r *manifestRefs) secretIn(name, key string) (string, bool, error) {
	if r == nil {
		return "", false, nil
	}
	values, ok, err := inNamespace(r.secrets[name], r.ns, "Secret "+name)
	if !ok {
		return "", false, err
	}
	v, ok := values[key]
	return v, ok, nil
}

// alertID resolves an alertRef through the Alert resource of that metadata.name in the files to its server ID
func (r *manifestRefs) alertID(ctx context.Context, client *openobserve.Client, org, ref string) (string, error) {
	if r == nil {
		r = &manifestRefs{}
	}
	spec, ok, err := inNamespace(r.alerts[ref], r.ns, fmt.Sprintf("alertRef %q", ref))
	if err != nil {
		return "", err
	}
	if !ok {
		return "", fmt.Errorf("alertRef %q names no Alert resource in the files; give the alertId instead", ref)
	}
	folderRef := spec.FolderName
	if folderRef == "" {
		folderRef = spec.FolderID
	}
	found, err := lookupAlert(ctx, client, org, spec.Name, folderRef)
	if err != nil {
		return "", fmt.Errorf("alertRef %q: %w", ref, err)
	}
	if found == nil {
		return "", fmt.Errorf("alertRef %q: alert %q is not on the server yet", ref, spec.Name)
	}
	return found.AlertID, nil
}

// specFolderRef is a spec's folder given by name, else by ID; "" is the default folder
func specFolderRef(name, id string) string {
	if name != "" {
		return name
	}
	return id
}

// compositeWrite resolves a CompositeAlert spec's children to alert IDs and builds the body the operator sends
func compositeWrite(ctx context.Context, client *openobserve.Client, org string, spec *o2types.OpenObserveCompositeAlertSpec, refs *manifestRefs) (openobserve.CompositeAlertWrite, error) {
	ids := map[string]string{}
	for _, child := range spec.Children {
		id := child.AlertID
		if child.AlertRef != "" {
			var err error
			if id, err = refs.alertID(ctx, client, org, child.AlertRef); err != nil {
				return openobserve.CompositeAlertWrite{}, err
			}
		}
		if id == "" {
			return openobserve.CompositeAlertWrite{}, fmt.Errorf("child %q has neither alertRef nor alertId", child.Key())
		}
		ids[child.Key()] = id
	}
	expr, err := openobserve.ResolveCompositeExpression(spec.Expression, ids)
	if err != nil {
		return openobserve.CompositeAlertWrite{}, fmt.Errorf("spec.expression: %w", err)
	}
	warning := spec.WarningCountsAsFiring == nil || *spec.WarningCountsAsFiring
	policy := spec.StaleChildPolicy
	if policy == "" {
		policy = "use_last_state"
	}
	body := openobserve.CompositeAlertWrite{
		Name: spec.Name, Description: spec.Description, Enabled: spec.Enabled, Destinations: spec.Destinations, Template: spec.Template,
		ContextAttributes: spec.ContextAttributes, PendingPeriodSec: spec.PendingPeriodSec, Priority: spec.Priority, Tags: spec.Tags,
		CompositeCondition: openobserve.CompositeCondition{Expression: expr, WarningCountsAsFiring: warning, StaleChildPolicy: policy},
	}
	if body.Destinations == nil {
		body.Destinations = []string{}
	}
	if body.Tags == nil {
		body.Tags = []string{}
	}
	body.TriggerCondition.Silence = spec.Silence
	return body, nil
}

// compositeComparable is a composite body as plain fields, with the expression in the server's canonical form
func compositeComparable(w openobserve.CompositeAlertWrite, folder string) map[string]interface{} {
	expr := w.CompositeCondition.Expression
	if canonical, err := openobserve.CanonicalCompositeExpression(expr); err == nil {
		expr = canonical
	}
	return map[string]interface{}{
		"name": w.Name, "description": w.Description, "enabled": w.Enabled, "destinations": w.Destinations, "template": w.Template,
		"contextAttributes": w.ContextAttributes, "silence": w.TriggerCondition.Silence, "pendingPeriodSec": w.PendingPeriodSec,
		"priority": w.Priority, "tags": w.Tags, "expression": expr, "warningCountsAsFiring": w.CompositeCondition.WarningCountsAsFiring,
		"staleChildPolicy": w.CompositeCondition.StaleChildPolicy, "folderName": folderOrDefault(folder),
	}
}

// compositeStoredWrite is the write body that would reproduce a stored composite
func compositeStoredWrite(ca *openobserve.CompositeAlert) openobserve.CompositeAlertWrite {
	w := openobserve.CompositeAlertWrite{
		Name: ca.Name, Enabled: ca.Enabled, Destinations: ca.Destinations, ContextAttributes: ca.ContextAttributes,
		PendingPeriodSec: ca.PendingPeriodSec, Priority: ca.Priority, Tags: ca.Tags, CompositeCondition: ca.CompositeCondition,
	}
	if ca.Description != nil {
		w.Description = *ca.Description
	}
	if ca.Template != nil {
		w.Template = *ca.Template
	}
	w.TriggerCondition.Silence = ca.TriggerCondition.Silence
	return w
}

// findComposite finds the composite named name, in folderRef when the name is used in several folders; nil if absent
func findComposite(ctx context.Context, client *openobserve.Client, org, name, folderRef string) (*openobserve.CompositeAlert, error) {
	existing, err := lookupAlert(ctx, client, org, name, "")
	if err != nil && folderRef != "" && strings.Contains(err.Error(), "exists in folders") {
		existing, err = lookupAlert(ctx, client, org, name, folderRef)
	}
	if err != nil || existing == nil {
		return nil, err
	}
	ca, err := client.GetCompositeAlert(ctx, org, existing.AlertID)
	if err != nil || ca == nil {
		return nil, err
	}
	if ca.FolderID == "" {
		ca.FolderID = existing.FolderID
	}
	return ca, nil
}

// writeComposite creates the composite in folderRef, or moves it there and updates it in place when current is set
func writeComposite(ctx context.Context, client *openobserve.Client, org, folderRef string, current *openobserve.CompositeAlert, body openobserve.CompositeAlertWrite) (string, error) {
	folderID, err := ensureFolderID(ctx, client, org, "alerts", folderRef)
	if err != nil {
		return "", err
	}
	if current == nil {
		id, err := client.CreateCompositeAlert(ctx, org, folderID, body)
		return id, withCompositeHint(err)
	}
	if !sameFolderID(current.FolderID, folderID) {
		if err := client.MoveAlerts(ctx, org, orDefaultFolder(current.FolderID), folderID, []string{current.ID}); err != nil {
			return "", fmt.Errorf("failed to move it to folder '%s': %w", folderRef, err)
		}
	}
	return current.ID, withCompositeHint(client.UpdateCompositeAlert(ctx, org, current.ID, folderID, body))
}

// withCompositeHint appends the explanation of a composite error code to err
func withCompositeHint(err error) error {
	if hint := openobserve.CompositeErrorHint(err); hint != "" {
		return fmt.Errorf("%w (%s)", err, hint)
	}
	return err
}

func sameFolderID(a, b string) bool {
	return orDefaultFolder(a) == orDefaultFolder(b)
}

func orDefaultFolder(id string) string {
	if id == "" {
		return "default"
	}
	return id
}

func (p *planner) planCompositeAlert(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveCompositeAlert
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
	body, err := compositeWrite(p.ctx, p.client, org, &spec, p.refs)
	if err != nil {
		return nil, err
	}
	current, err := findComposite(p.ctx, p.client, org, spec.Name, folderRef)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "composite-alert/" + spec.Name, prefix: "spec", exists: current != nil}
	write := func(ctx context.Context) error {
		_, err := writeComposite(ctx, p.client, org, folderRef, current, body)
		return err
	}
	plan.create, plan.update = write, write
	if current == nil {
		return plan, nil
	}
	plan.label += " (" + current.ID + ")"
	want, err := p.folderName(org, "alerts", folderRef, "")
	if err != nil {
		return nil, err
	}
	have, err := p.folderName(org, "alerts", current.FolderID, "")
	if err != nil {
		return nil, err
	}
	plan.diffs, err = compareSpecs(compositeComparable(body, want), compositeComparable(compositeStoredWrite(current), have), compareRules{})
	return plan, err
}

func (p *planner) planCompositeAlertRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", false)
	if err != nil {
		return nil, err
	}
	d.body["alert_type"] = "composite"
	body, err := json.Marshal(d.body)
	if err != nil {
		return nil, err
	}
	folderID := rawFolderID(d.body)
	plan := &objectPlan{label: "composite-alert/" + d.name, create: func(ctx context.Context) error {
		_, err := p.client.CreateAlertRaw(ctx, d.org, folderID, body)
		return withCompositeHint(err)
	}}
	current, err := findComposite(p.ctx, p.client, d.org, d.name, folderID)
	if err != nil || current == nil {
		return plan, err
	}
	stored, err := p.client.GetAlertRaw(p.ctx, d.org, current.ID)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.label += " (" + current.ID + ")"
	plan.diffs = rawDiffs(canonicalCompositeBody(d.body), stored, compositeServerKeys, nil)
	plan.update = func(ctx context.Context) error {
		fixed, err := setAlertFolderID(body, orDefaultFolder(current.FolderID))
		if err != nil {
			return err
		}
		return withCompositeHint(p.client.UpdateAlertRaw(ctx, d.org, current.ID, orDefaultFolder(current.FolderID), fixed))
	}
	return plan, nil
}

// canonicalCompositeBody puts a raw body's expression in the server's canonical form, for comparing
func canonicalCompositeBody(body map[string]interface{}) map[string]interface{} {
	cond, ok := body["composite_condition"].(map[string]interface{})
	if !ok {
		return body
	}
	expr, _ := cond["expression"].(string)
	canonical, err := openobserve.CanonicalCompositeExpression(expr)
	if err != nil {
		return body
	}
	out := map[string]interface{}{}
	for k, v := range body {
		out[k] = v
	}
	c := map[string]interface{}{}
	for k, v := range cond {
		c[k] = v
	}
	c["expression"] = canonical
	out["composite_condition"] = c
	return out
}

// sloBody resolves an SLO spec's alert indicator and builds the body the operator sends, for folderID
func sloBody(ctx context.Context, client *openobserve.Client, org, folderID string, spec *o2types.OpenObserveSLOSpec, refs *manifestRefs) (*openobserve.SLO, string, error) {
	alertID := ""
	if a := spec.SLI.Alert; a != nil {
		alertID = a.AlertID
		if a.AlertRef != "" {
			var err error
			if alertID, err = refs.alertID(ctx, client, org, a.AlertRef); err != nil {
				return nil, "", err
			}
		}
	}
	body, err := openobserve.SLOFromSpec(spec, folderID, alertID)
	return body, alertID, err
}

// findSLOByName finds the SLO named name, preferring folderID when the name is used in several folders; nil if absent
func findSLOByName(ctx context.Context, client *openobserve.Client, org, name, folderID string) (*openobserve.SLO, error) {
	list, err := client.ListSLOs(ctx, org, "")
	if err != nil {
		return nil, err
	}
	var named []openobserve.SLO
	for _, s := range list {
		if s.Name != name {
			continue
		}
		if folderID != "" && sameFolderID(s.FolderID, folderID) {
			return &s, nil
		}
		named = append(named, s)
	}
	switch len(named) {
	case 0:
		return nil, nil
	case 1:
		return &named[0], nil
	}
	return nil, fmt.Errorf("SLO name '%s' exists in %d folders; give its folder", name, len(named))
}

// findManifestSLO finds the SLO a document updates; a name the files repeat in org matches only in folderID
func (p *planner) findManifestSLO(org, name, folderID string) (*openobserve.SLO, error) {
	if !p.repeatsName("slo", name, org) {
		return findSLOByName(p.ctx, p.client, org, name, folderID)
	}
	if folderID == "" {
		return nil, nil
	}
	list, err := p.client.ListSLOs(p.ctx, org, "")
	if err != nil {
		return nil, err
	}
	for _, s := range list {
		if s.Name == name && sameFolderID(s.FolderID, folderID) {
			return &s, nil
		}
	}
	return nil, nil
}

func (p *planner) planSLO(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveSLO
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
	folderID := ""
	// A failed lookup is not a missing folder: taking it for one would compare against the wrong folder's SLOs.
	folder, err := findFolder(p.ctx, p.client, org, "alerts", folderRef)
	if err != nil {
		return nil, err
	}
	if folder != nil {
		folderID = folder.FolderID
	}
	body, alertID, err := sloBody(p.ctx, p.client, org, folderID, &spec, p.refs)
	if err != nil {
		return nil, err
	}
	current, err := p.findManifestSLO(org, spec.Name, folderID)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "slo/" + spec.Name, prefix: "spec", exists: current != nil}
	write := func(ctx context.Context) error {
		_, err := writeSLO(ctx, p.client, org, folderRef, current, body)
		return err
	}
	plan.create, plan.update = write, write
	if current == nil {
		return plan, nil
	}
	plan.label += " (" + current.ID + ")"
	known := ""
	if folder != nil && sameFolderID(folder.FolderID, current.FolderID) {
		known = folder.Name
	}
	have, err := p.folderName(org, "alerts", current.FolderID, known)
	if err != nil {
		return nil, err
	}
	server, err := openobserve.SLOSpecFromServer(current, have)
	if err != nil {
		return nil, err
	}
	want := spec
	if want.FolderName, err = p.folderName(org, "alerts", folderRef, ""); err != nil {
		return nil, err
	}
	server.FolderName = folderOrDefault(server.FolderName)
	if want.SliceIntervalSecs == 300 {
		want.SliceIntervalSecs = 0
	}
	if want.SLI.Alert != nil {
		want.SLI.Alert = &o2types.SLOAlertIndicator{AlertID: alertID}
	}
	plan.diffs, err = compareSpecs(want, server, compareRules{})
	return plan, err
}

// writeSLO creates the SLO in folderRef, or moves it there and updates it in place when current is set
func writeSLO(ctx context.Context, client *openobserve.Client, org, folderRef string, current, body *openobserve.SLO) (string, error) {
	folderID, err := ensureFolderID(ctx, client, org, "alerts", folderRef)
	if err != nil {
		return "", err
	}
	out := *body
	out.FolderID = folderID
	if current == nil {
		return client.CreateSLO(ctx, org, &out)
	}
	if !sameFolderID(current.FolderID, folderID) {
		if err := client.MoveSLOs(ctx, org, current.FolderID, folderID, []string{current.ID}); err != nil {
			return "", err
		}
	}
	return current.ID, client.UpdateSLO(ctx, org, current.ID, folderID, &out)
}

func (p *planner) planSLORaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", false)
	if err != nil {
		return nil, err
	}
	folderID, _ := d.body["folder_id"].(string)
	plan := &objectPlan{label: "slo/" + d.name, create: func(ctx context.Context) error {
		_, err := p.client.CreateSLORaw(ctx, d.org, doc.raw)
		return err
	}}
	current, err := p.findManifestSLO(d.org, d.name, orDefaultFolder(folderID))
	if err != nil || current == nil {
		return plan, err
	}
	stored, err := toGeneric(current)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.label += " (" + current.ID + ")"
	plan.diffs = rawDiffs(d.body, stored, sloServerKeys, nil)
	plan.update = func(ctx context.Context) error {
		body, err := withJSONField(doc.raw, "folder_id", orDefaultFolder(current.FolderID))
		if err != nil {
			return err
		}
		return p.client.UpdateSLORaw(ctx, d.org, current.ID, current.FolderID, body)
	}
	return plan, nil
}

// withJSONField sets key in a raw JSON object, keeping large numbers exact
func withJSONField(raw []byte, key string, value interface{}) ([]byte, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("the file is not a JSON object: %w", err)
	}
	if body == nil {
		return nil, fmt.Errorf("the file is not a JSON object: it holds null")
	}
	v, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	body[key] = v
	return json.Marshal(body)
}

// findSyntheticByName returns the one check named name, or nil; names are not unique, so several is an error
func findSyntheticByName(ctx context.Context, client *openobserve.Client, org, name string) (*openobserve.SyntheticListItem, error) {
	found, err := client.FindSynthetics(ctx, org, name)
	if err != nil {
		return nil, err
	}
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		return &found[0], nil
	}
	return nil, fmt.Errorf("%d synthetics are named '%s'; o2 cannot tell which one the file means", len(found), name)
}

// readSyntheticStored reads a check as GET returns it, in the generic form the credential helpers take; the read must be the listed check
func readSyntheticStored(ctx context.Context, client *openobserve.Client, org string, listed openobserve.SyntheticListItem) (*openobserve.Synthetic, map[string]interface{}, error) {
	stored, err := client.GetSynthetic(ctx, org, listed.ID)
	if err != nil {
		return nil, nil, err
	}
	if stored == nil {
		return nil, nil, fmt.Errorf("synthetic %s is gone", listed.ID)
	}
	// A read naming another check would send this file, its credentials and its folder move to that check.
	if stored.ID != listed.ID || stored.Name != listed.Name || (listed.FolderID != "" && !sameFolderID(stored.FolderID, listed.FolderID)) {
		return nil, nil, fmt.Errorf("OpenObserve listed synthetic %s as '%s', but reading it returned check %s '%s'; nothing was written, run the command again",
			listed.ID, listed.Name, stored.ID, stored.Name)
	}
	body, err := openobserve.SyntheticBody(stored)
	return stored, body, err
}

// syntheticCredentialError explains credentials an object cannot be written without
func syntheticCredentialError(err error, crd bool) error {
	if err == nil {
		return nil
	}
	if crd {
		return fmt.Errorf("%w (with --crd, put the Secrets the spec names in a -f file as Kubernetes Secret documents)", err)
	}
	return err
}

// writeSynthetic creates the check in folderRef, or moves it there and updates it in place when current is set
func writeSynthetic(ctx context.Context, client *openobserve.Client, org, folderRef string, current *openobserve.Synthetic, body []byte) (string, error) {
	folderID, err := ensureFolderID(ctx, client, org, "synthetics", folderRef)
	if err != nil {
		return "", err
	}
	if current == nil {
		return client.CreateSyntheticRaw(ctx, org, folderID, body)
	}
	if !sameFolderID(current.FolderID, folderID) {
		if err := client.MoveSynthetic(ctx, org, current.ID, orDefaultFolder(current.FolderID), folderID); err != nil {
			return "", err
		}
	}
	return current.ID, client.UpdateSyntheticRaw(ctx, org, current.ID, folderID, body)
}

func (p *planner) planSynthetic(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveSynthetic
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
	want, err := openobserve.SyntheticBody(openobserve.SyntheticFromSpec(&spec, p.refs.secret))
	if err == nil {
		err = p.refs.lookupErr()
	}
	if err != nil {
		return nil, err
	}
	found, err := findSyntheticByName(p.ctx, p.client, org, spec.Name)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "synthetic/" + spec.Name, prefix: "spec"}
	plan.create = func(ctx context.Context) error {
		if err := openobserve.KeepSyntheticCredentials(want, nil); err != nil {
			return syntheticCredentialError(err, true)
		}
		return sendSynthetic(ctx, p.client, org, folderRef, nil, want)
	}
	if found == nil {
		return plan, nil
	}
	current, stored, err := readSyntheticStored(p.ctx, p.client, org, *found)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.label += " (" + found.ID + ")"
	plan.secrets = syntheticSecrets(want, stored)
	plan.update = func(ctx context.Context) error {
		if err := openobserve.KeepSyntheticCredentials(want, stored); err != nil {
			return syntheticCredentialError(err, true)
		}
		return sendSynthetic(ctx, p.client, org, folderRef, current, want)
	}
	have, err := p.folderName(org, "synthetics", current.FolderID, "")
	if err != nil {
		return nil, err
	}
	server, _, err := openobserve.SyntheticSpecFromServer(current, have)
	if err != nil {
		return nil, err
	}
	server.FolderName = folderOrDefault(server.FolderName)
	normalized, err := comparableSyntheticSpec(spec)
	if err != nil {
		return nil, err
	}
	if normalized.FolderName, err = p.folderName(org, "synthetics", folderRef, ""); err != nil {
		return nil, err
	}
	plan.diffs, err = compareSpecs(normalized, server, compareRules{partial: func(path []string) bool { return len(path) > 0 && path[0] == "config" }, secret: syntheticSpecSecretPath})
	if err != nil {
		return nil, err
	}
	plan.diffs = append(plan.diffs, credentialDiffs(want, stored)...)
	return plan, nil
}

// sendSynthetic writes a check body, after its credentials have been resolved
func sendSynthetic(ctx context.Context, client *openobserve.Client, org, folderRef string, current *openobserve.Synthetic, body map[string]interface{}) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = writeSynthetic(ctx, client, org, folderRef, current, raw)
	return err
}

// comparableSyntheticSpec is a spec in the form an export gives, so credentials, which the server may not return, are not compared
func comparableSyntheticSpec(spec o2types.OpenObserveSyntheticSpec) (o2types.OpenObserveSyntheticSpec, error) {
	body := openobserve.SyntheticFromSpec(&spec, func(string, string) (string, bool) { return "", false })
	out, _, err := openobserve.SyntheticSpecFromServer(body, spec.FolderName)
	if err != nil {
		return out, err
	}
	out.FolderName = spec.FolderName
	return out, nil
}

// credentialDiffs lists the credentials the file and the server both have and that differ, never showing them
func credentialDiffs(want, stored map[string]interface{}) []fieldDiff {
	have := map[string]string{}
	for _, c := range openobserve.SyntheticCredentials(stored) {
		have[c.Path] = c.Value
	}
	var out []fieldDiff
	for _, c := range openobserve.SyntheticCredentials(want) {
		server := have[c.Path]
		if openobserve.IsSecretPlaceholder(c.Value) || server == "" || openobserve.IsSecretPlaceholder(server) || server == c.Value {
			continue
		}
		out = append(out, fieldDiff{path: strings.Split(c.Path, "."), server: "", file: "", secret: true})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.Join(out[i].path, ".") < strings.Join(out[j].path, ".") })
	return out
}

func (p *planner) planSyntheticRaw(doc manifestDoc) (*objectPlan, error) {
	d, err := p.openRaw(doc, "name", false)
	if err != nil {
		return nil, err
	}
	folderID, _ := d.body["folder_id"].(string)
	plan := &objectPlan{label: "synthetic/" + d.name}
	plan.create = func(ctx context.Context) error {
		if err := openobserve.KeepSyntheticCredentials(d.body, nil); err != nil {
			return err
		}
		return sendSynthetic(ctx, p.client, d.org, folderID, nil, d.body)
	}
	found, err := findSyntheticByName(p.ctx, p.client, d.org, d.name)
	if err != nil || found == nil {
		return plan, err
	}
	current, stored, err := readSyntheticStored(p.ctx, p.client, d.org, *found)
	if err != nil {
		return nil, err
	}
	plan.exists = true
	plan.label += " (" + found.ID + ")"
	plan.secrets = syntheticSecrets(d.body, stored)
	plan.diffs, err = syntheticRawDiffs(d.body, stored)
	if err != nil {
		return nil, err
	}
	plan.update = func(ctx context.Context) error {
		if err := openobserve.KeepSyntheticCredentials(d.body, stored); err != nil {
			return err
		}
		return sendSynthetic(ctx, p.client, d.org, current.FolderID, current, d.body)
	}
	return plan, nil
}

// syntheticRawDiffs compares a raw check body with the stored one, showing values only after the export's credential redaction
func syntheticRawDiffs(body, stored map[string]interface{}) ([]fieldDiff, error) {
	rf, err := toGeneric(body)
	if err != nil {
		return nil, err
	}
	rs, err := toGeneric(stored)
	if err != nil {
		return nil, err
	}
	openobserve.RedactSyntheticCredentials(rf)
	openobserve.RedactSyntheticCredentials(rs)
	return compareValues(body, stored, compareRules{partial: everyField, ignore: syntheticServerKeys, secret: syntheticSecretPath,
		redacted: &redactedPair{file: rf, server: rs}, nullSet: true}), nil
}

// syntheticSecrets lists the credential strings of raw check bodies, for removal from error messages
func syntheticSecrets(bodies ...map[string]interface{}) []string {
	var out []string
	for _, body := range bodies {
		redacted, err := toGeneric(body)
		if err != nil {
			continue
		}
		openobserve.RedactSyntheticCredentials(redacted)
		out = append(out, secretStrings(body, redacted, syntheticSecretPath)...)
	}
	return out
}

// syntheticSpecSecretPath is true for credentials in a Synthetic spec's config; its auth, cookies and variables only name Secrets
func syntheticSpecSecretPath(path []string) bool {
	return len(path) > 0 && path[0] == "config" && syntheticSecretPath(path)
}

// syntheticSecretPath is true for raw check fields that hold or may hold credentials
func syntheticSecretPath(path []string) bool {
	if len(path) == 0 {
		return false
	}
	switch path[0] {
	case "auth", "cookies", "variables":
		return true
	case "config":
		for _, p := range path {
			if p == "headers" || p == "secrets" || p == "auth" {
				return true
			}
		}
	}
	return false
}
