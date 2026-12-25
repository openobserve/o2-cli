package commands

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

// maxManifestBytes bounds one file read, maxManifestTotal all files of one command, and maxManifestDocuments their documents,
// each enforced while reading so an oversized input is refused before it is copied again
const (
	maxManifestBytes     = 64 << 20
	maxManifestTotal     = 256 << 20
	maxManifestDocuments = 10000
)

// crdAPIVersion is the apiVersion of every operator CRD the CLI reads and writes
var crdAPIVersion = o2types.GroupVersion.String()

// crdKind is one operator CRD kind the CLI exports, applies and compares
type crdKind struct {
	// kind is the CRD kind, such as AlertTemplate
	kind string
	// name is the CLI's resource name, such as template
	name string
	// plural is the export directory for the kind
	plural string
	// order places the kind in apply order; lower goes first
	order int
	// defaultExport is false for a kind exported only when --kind names it
	defaultExport bool
	// orgWide kinds change the whole organization, so apply creates or updates them only with --yes
	orgWide bool
	// singleton kinds are one object per organization, whose managementPolicy also takes Observe
	singleton bool
	// dryRunUnread, when set, is why a DryRun document of the kind is never planned: its only matching read changes the server
	dryRunUnread string
	// collect, plan, planRaw and rawMatch handle a registered kind that the built-in switches do not know
	collect  func(e *exporter) ([]exportedObject, error)
	plan     func(p *planner, doc manifestDoc) (*objectPlan, error)
	planRaw  func(p *planner, doc manifestDoc) (*objectPlan, error)
	rawMatch func(obj map[string]interface{}) bool
}

// crdKinds lists the kinds in apply order: what an object refers to is applied before it
var crdKinds = []crdKind{
	{kind: "Stream", name: "stream", plural: "streams", order: 100, defaultExport: true},
	{kind: "AlertTemplate", name: "template", plural: "templates", order: 200, defaultExport: true},
	{kind: "Destination", name: "destination", plural: "destinations", order: 300, defaultExport: true},
	{kind: "Function", name: "function", plural: "functions", order: 400, defaultExport: true},
	{kind: "Folder", name: "folder", plural: "folders", order: 500, defaultExport: true},
	{kind: "Alert", name: "alert", plural: "alerts", order: 600, defaultExport: true},
	{kind: "CompositeAlert", name: "composite-alert", plural: "composite-alerts", order: 700, defaultExport: true},
	{kind: "SLO", name: "slo", plural: "slos", order: 800, defaultExport: true},
	{kind: "Pipeline", name: "pipeline", plural: "pipelines", order: 900, defaultExport: true},
	{kind: "Dashboard", name: "dashboard", plural: "dashboards", order: 1000, defaultExport: true},
	{kind: "SavedView", name: "saved-view", plural: "saved-views", order: 1100, defaultExport: true},
	{kind: "Synthetic", name: "synthetic", plural: "synthetics", order: 1200, defaultExport: true},
}

// secretKind marks a Kubernetes Secret read only to resolve the credentials a Synthetic names; it is never applied
var secretKind = crdKind{kind: "Secret", name: "secret", plural: "secrets"}

// exportedObject is one server object mapped to a CRD spec, with remarks to render as comments
type exportedObject struct {
	kind crdKind
	// name is the object's name or title, from which metadata.name is derived
	name string
	// key is the server identity of an object other documents refer to, so its metadata.name is the one they use
	key   string
	spec  interface{}
	notes []openobserve.ExportNote
}

// manifestDoc is one object read from a file for apply or diff
type manifestDoc struct {
	source string
	kind   crdKind
	// crd is set for a CRD document; raw holds its whole object as JSON, or the raw API body otherwise
	crd bool
	raw []byte
}

// Format prints a document with every verb, %#v included, without its contents, which may be a Secret or a credential
func (d manifestDoc) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "manifestDoc{source: %q, kind: %q, crd: %t, raw: %d bytes withheld}", d.source, d.kind.kind, d.crd, len(d.raw))
}

// kindByName returns the kind for a CLI resource name, CRD kind or export directory, ignoring case
func kindByName(name string) (crdKind, bool) {
	for _, k := range crdKinds {
		if strings.EqualFold(name, k.name) || strings.EqualFold(name, k.kind) || strings.EqualFold(name, k.plural) {
			return k, true
		}
	}
	return crdKind{}, false
}

// kindOf returns the kind of a CLI resource name listed in crdKinds
func kindOf(name string) crdKind {
	k, ok := kindByName(name)
	if !ok {
		panic("unknown kind " + name)
	}
	return k
}

// kindOrder is the position of a kind in apply order; a kind the CLI does not manage goes last
func kindOrder(k crdKind) int {
	last := 0
	for _, c := range crdKinds {
		if c.kind == k.kind {
			return c.order
		}
		last = max(last, c.order)
	}
	return last + 1
}

// crdResourceName turns an object name into a Kubernetes resource name, falling back to a hash when nothing is left
func crdResourceName(kind crdKind, name string) string {
	if n := toK8sName(name); n != "" {
		return n
	}
	sum := sha256.Sum256([]byte(name))
	return kind.name + "-" + hex.EncodeToString(sum[:4])
}

// renderCRD writes obj as a CRD YAML document, with its notes as comments on the fields they name
func renderCRD(obj exportedObject, resourceName, namespace string) ([]byte, error) {
	spec, err := jsonValue(obj.spec)
	if err != nil {
		return nil, err
	}
	metadata := map[string]interface{}{"name": resourceName}
	if namespace != "" {
		metadata["namespace"] = namespace
	}
	doc := map[string]interface{}{"apiVersion": crdAPIVersion, "kind": obj.kind.kind, "metadata": metadata, "spec": spec}
	text, err := k8syaml.Marshal(doc)
	if err != nil {
		return nil, fmt.Errorf("failed to render %s %q: %w", obj.kind.kind, obj.name, yamlValueFreeError(err))
	}
	var root yaml.Node
	if err := yaml.Unmarshal(text, &root); err != nil {
		return nil, fmt.Errorf("failed to render %s %q: %w", obj.kind.kind, obj.name, yamlValueFreeError(err))
	}
	useLiteralBlocks(&root)
	for _, n := range obj.notes {
		annotate(&root, append([]string{"spec"}, n.Path...), n.Comment)
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&root); err != nil {
		return nil, fmt.Errorf("failed to render %s %q: %w", obj.kind.kind, obj.name, yamlValueFreeError(err))
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// jsonValue round-trips v through JSON, keeping numbers exact
func jsonValue(v interface{}) (interface{}, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out interface{}
	return out, dec.Decode(&out)
}

// useLiteralBlocks prints multi-line strings, such as VRL code, as YAML literal blocks
func useLiteralBlocks(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!str" && strings.Contains(n.Value, "\n") && !strings.Contains(n.Value, " \n") {
		n.Style = yaml.LiteralStyle
	}
	for _, c := range n.Content {
		useLiteralBlocks(c)
	}
}

// annotate puts comment on the field at path, as a line comment on a scalar and above a list or map
func annotate(root *yaml.Node, path []string, comment string) {
	node := root
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	var key *yaml.Node
	for _, p := range path {
		if node.Kind != yaml.MappingNode {
			return
		}
		found := false
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == p {
				key, node, found = node.Content[i], node.Content[i+1], true
				break
			}
		}
		if !found {
			return
		}
	}
	if key == nil {
		return
	}
	if node.Kind == yaml.ScalarNode {
		node.LineComment = joinComment(node.LineComment, comment)
		return
	}
	key.HeadComment = joinComment(key.HeadComment, comment)
}

// joinComment appends a comment line to existing ones
func joinComment(existing, comment string) string {
	if existing == "" {
		return comment
	}
	return existing + "\n" + comment
}

// loadManifests reads every document under paths ("-" is stdin); a directory is read recursively for .yaml, .yml and .json
func loadManifests(paths []string, crd bool) ([]manifestDoc, error) {
	var files []string
	for _, p := range paths {
		if p == "-" {
			files = append(files, p)
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", p, err)
		}
		if !info.IsDir() {
			files = append(files, p)
			continue
		}
		var found []string
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			ext := strings.ToLower(filepath.Ext(path))
			if !d.IsDir() && (ext == ".yaml" || ext == ".yml" || ext == ".json") {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", p, err)
		}
		sort.Strings(found)
		files = append(files, found...)
	}
	var docs []manifestDoc
	total := 0
	budget := newYAMLBudget()
	for _, f := range files {
		data, err := readManifestFile(f)
		if err != nil {
			return nil, err
		}
		if total += len(data); total > maxManifestTotal {
			return nil, fmt.Errorf("the files hold more than %d MiB; apply them in parts", maxManifestTotal>>20)
		}
		var parsed []manifestDoc
		if crd {
			parsed, err = parseCRDDocuments(f, data, budget)
		} else {
			parsed, err = parseRawDocument(f, data, budget)
		}
		if err != nil {
			return nil, err
		}
		docs = append(docs, parsed...)
	}
	if budget.foreign > maxSkipWarnings || budget.own > maxOwnSkipWarnings {
		output.PrintWarning(fmt.Sprintf("skipped %d documents in all, of kinds o2 does not manage", budget.skipped))
	}
	if len(docs) == 0 {
		return nil, fmt.Errorf("no objects found in %s", strings.Join(paths, ", "))
	}
	// The sort is stable, so objects of one kind keep their order in the files.
	sort.SliceStable(docs, func(i, j int) bool { return kindOrder(docs[i].kind) < kindOrder(docs[j].kind) })
	return docs, nil
}

// readManifestFile reads a file, or stdin for "-", refusing one over maxManifestBytes without reading past the limit
func readManifestFile(path string) ([]byte, error) {
	var in io.Reader = os.Stdin
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", path, err)
		}
		defer f.Close()
		in = f
	}
	data, err := io.ReadAll(io.LimitReader(in, maxManifestBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	if len(data) > maxManifestBytes {
		return nil, fmt.Errorf("%s is larger than %d MiB", path, maxManifestBytes>>20)
	}
	return data, nil
}

// parseCRDDocuments splits multi-document YAML into operator CRDs, skipping kinds the CLI does not manage; every document read
// counts toward budget
func parseCRDDocuments(source string, data []byte, budget *yamlBudget) ([]manifestDoc, error) {
	var docs []manifestDoc
	limits := yamlLimits{source: source, bytes: maxManifestBytes, budget: budget}
	err := decodeYAMLDocuments(data, limits, func(d yamlDocument) error {
		doc, keep, err := crdDocument(source, d, budget)
		if keep {
			docs = append(docs, doc)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return docs, nil
}

// crdDocument decodes one document; keep is false for an empty document and one of a kind o2 does not manage
func crdDocument(source string, d yamlDocument, budget *yamlBudget) (manifestDoc, bool, error) {
	where := fmt.Sprintf("%s#%d", source, d.number)
	var obj map[string]interface{}
	// The kinds that name Secret keys keep a date-shaped string, such as a key, as text, as Kubernetes reads a string field.
	switch yamlDocumentKind(d.node) {
	case kindOf("destination").kind, kindOf("synthetic").kind, kindOf("oncall-team").kind:
		timestampsAsText(d.node)
	}
	if err := d.node.Decode(&obj); err != nil {
		free := yamlValueFreeError(err)
		if fault, ok := free.(yamlFault); ok && fault.line == 0 {
			free = fault.locate(d.node)
		}
		return manifestDoc{}, false, fmt.Errorf("%s: document %d is not valid YAML: %w", source, d.number, free)
	}
	if obj == nil {
		return manifestDoc{}, false, nil
	}
	// JSON has no bytes that are not text, so a !!binary or escaped value would reach the server changed to U+FFFD.
	if path, bad := invalidText(obj, ""); bad {
		return manifestDoc{}, false, fmt.Errorf("%s: %s is not UTF-8 text", where, orDefaultString(path, "a key"))
	}
	apiVersion, _ := obj["apiVersion"].(string)
	kindName, _ := obj["kind"].(string)
	kind, known := kindByName(kindName)
	switch {
	case apiVersion == "v1" && kindName == "Secret":
		kind = secretKind
	case apiVersion == "" && kindName == "":
		return manifestDoc{}, false, fmt.Errorf("%s has no apiVersion and kind; without --crd the file is read as raw API JSON", where)
	case !strings.HasPrefix(apiVersion, o2types.GroupVersion.Group+"/") || !known || kind.kind != kindName:
		budget.skipped++
		// openobserve.ai skips have their own cap, so foreign documents read first cannot hide a misspelled kind.
		var named bool
		if strings.HasPrefix(apiVersion, o2types.GroupVersion.Group+"/") {
			budget.own++
			named = budget.own <= maxOwnSkipWarnings
		} else {
			budget.foreign++
			named = budget.foreign <= maxSkipWarnings
		}
		if named {
			output.PrintWarning(fmt.Sprintf("%s: skipping apiVersion %q, kind %q, which o2 does not manage", where,
				shortText(apiVersion), shortText(kindName)))
		}
		return manifestDoc{}, false, nil
	}
	if kind.kind == secretKind.kind {
		if err := exactSecretValues(where, obj, d.node); err != nil {
			return manifestDoc{}, false, err
		}
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return manifestDoc{}, false, fmt.Errorf("%s: line %d: the document cannot be written as JSON", where, d.line)
	}
	return manifestDoc{source: where, kind: kind, crd: true, raw: raw}, true, nil
}

// exactSecretValues replaces a Secret's data and stringData values in obj with their text exactly as written, refusing any that is
// not a string scalar, as Kubernetes refuses one for a string field; a refusal names the Secret and key, never the value
func exactSecretValues(where string, obj map[string]interface{}, node *yaml.Node) error {
	root := node
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		root = root.Content[0]
	}
	name := "without a name"
	if meta, ok := obj["metadata"].(map[string]interface{}); ok {
		if n, ok := meta["name"].(string); ok && n != "" {
			name = n
		}
	}
	// A merge key brings in fields this check would not see, so the Secret must write them out.
	if hasMergeKey(root) {
		return fmt.Errorf("%s: Secret %s: a YAML merge key (<<) is not allowed in a Secret; write its fields out", where, name)
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		field, values := root.Content[i].Value, root.Content[i+1]
		// The JSON decoder matches field names in any letter case, and Kubernetes does not.
		if err := spelledAs(field, "", "metadata", "data", "stringData"); err != nil {
			return fmt.Errorf("%s: Secret %s: %w", where, name, err)
		}
		switch field {
		case "metadata":
			if err := secretMetadataStrings(values); err != nil {
				return fmt.Errorf("%s: Secret %s: %w", where, name, err)
			}
			continue
		case "data", "stringData":
		default:
			continue
		}
		exact := map[string]interface{}{}
		switch {
		case values.Kind == yaml.ScalarNode && values.ShortTag() == "!!null":
		case values.Kind != yaml.MappingNode:
			return fmt.Errorf("%s: Secret %s: %s must map keys to strings", where, name, field)
		}
		for j := 0; j+1 < len(values.Content); j += 2 {
			if !keyStoredAsWritten(values.Content[j]) {
				return fmt.Errorf("%s: Secret %s: %s has a key Kubernetes would store differently; quote it so it is read exactly as written",
					where, name, field)
			}
			key, v := values.Content[j].Value, values.Content[j+1]
			// A plain 0123, 1e3, true, a date or an empty value is no string, and reading it as one would change the credential.
			if v.Kind != yaml.ScalarNode || v.ShortTag() != "!!str" {
				return fmt.Errorf("%s: Secret %s: %s.%s is not a string; quote the value so it is read exactly as written", where, name, field, key)
			}
			exact[key] = v.Value
		}
		obj[field] = exact
	}
	return nil
}

// secretMetadataStrings refuses a Secret's metadata whose name or namespace is not a string, or whose labels are not strings,
// since a namespace that fails to decode would count as an omitted one
func secretMetadataStrings(meta *yaml.Node) error {
	if meta.Kind != yaml.MappingNode {
		return errors.New("metadata must be a map")
	}
	for i := 0; i+1 < len(meta.Content); i += 2 {
		key, v := meta.Content[i].Value, meta.Content[i+1]
		if err := spelledAs(key, "metadata.", "name", "namespace", "labels"); err != nil {
			return err
		}
		switch key {
		case "name", "namespace":
			if v.Kind != yaml.ScalarNode || v.ShortTag() != "!!str" {
				return fmt.Errorf("metadata.%s must be a string", key)
			}
		case "labels":
			if v.Kind != yaml.MappingNode {
				return errors.New("metadata.labels must map names to strings")
			}
			for j := 1; j < len(v.Content); j += 2 {
				if l := v.Content[j]; l.Kind != yaml.ScalarNode || l.ShortTag() != "!!str" {
					return errors.New("metadata.labels must map names to strings")
				}
			}
		}
	}
	return nil
}

// hasMergeKey reports whether a YAML merge key (<<) appears anywhere under n
func hasMergeKey(n *yaml.Node) bool {
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if n.Content[i].ShortTag() == "!!merge" {
				return true
			}
		}
	}
	for _, c := range n.Content {
		if hasMergeKey(c) {
			return true
		}
	}
	return false
}

// keyStoredAsWritten reports whether Kubernetes stores a Secret key as its text: a quoted key is, and a plain one only when
// sigs.k8s.io/yaml, as kubectl reads it, keeps the text, which it does for a date but not for 0123, 1e3, on or ~
func keyStoredAsWritten(k *yaml.Node) bool {
	if k.Kind != yaml.ScalarNode {
		return false
	}
	if k.Style != 0 {
		return k.ShortTag() == "!!str"
	}
	converted, err := k8syaml.YAMLToJSON([]byte(k.Value + ": v\n"))
	if err != nil {
		return false
	}
	var keys map[string]string
	if json.Unmarshal(converted, &keys) != nil || len(keys) != 1 {
		return false
	}
	_, same := keys[k.Value]
	return same
}

// timestampsAsText retags every plain timestamp scalar under n as a string, so decoding keeps the text as written
func timestampsAsText(n *yaml.Node) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!timestamp" {
		n.Tag = "!!str"
	}
	for _, c := range n.Content {
		timestampsAsText(c)
	}
}

// shortText cuts a value read from a file to a length a warning can print
func shortText(s string) string {
	const limit = 64
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}

// invalidText finds a key or string in a decoded YAML value that is not UTF-8, returning its path
func invalidText(v interface{}, path string) (string, bool) {
	switch x := v.(type) {
	case string:
		return path, !utf8.ValidString(x)
	case map[string]interface{}:
		for k, item := range x {
			if !utf8.ValidString(k) {
				return path, true
			}
			if p, bad := invalidText(item, path+"."+k); bad {
				return p, true
			}
		}
	case []interface{}:
		for i, item := range x {
			if p, bad := invalidText(item, fmt.Sprintf("%s[%d]", path, i)); bad {
				return p, true
			}
		}
	}
	return "", false
}

// parseRawDocument reads one raw API JSON object and works out its kind from the fields only that kind has
func parseRawDocument(source string, data []byte, budget *yamlBudget) ([]manifestDoc, error) {
	if budget.documents <= 0 {
		return nil, fmt.Errorf("%s: the files hold more than %d documents; apply them in parts", source, maxManifestDocuments)
	}
	budget.documents--
	var obj map[string]interface{}
	if err := json.Unmarshal(data, &obj); err != nil {
		if strings.Contains(string(data), "apiVersion:") {
			return nil, fmt.Errorf("%s is not JSON; it looks like a Kubernetes CRD, so pass --crd", source)
		}
		return nil, fmt.Errorf("%s is not a JSON object: %w", source, jsonValueFreeError(err))
	}
	if _, ok := obj["apiVersion"]; ok {
		return nil, fmt.Errorf("%s is a Kubernetes CRD, so pass --crd", source)
	}
	kind, err := rawKind(obj)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	return []manifestDoc{{source: source, kind: kind, raw: data}}, nil
}

// rawKind tells the kind of a raw API body by fields only that kind has
func rawKind(obj map[string]interface{}) (crdKind, error) {
	has := func(keys ...string) bool {
		for _, k := range keys {
			if _, ok := obj[k]; ok {
				return true
			}
		}
		return false
	}
	var name string
	switch {
	case has("composite_condition"):
		name = "composite-alert"
	case has("sli_type"):
		name = "slo"
	case has("locations") && has("target"):
		name = "synthetic"
	case has("nodes") && has("source"):
		name = "pipeline"
	case has("query_condition", "trigger_condition"):
		name = "alert"
	case has("tabs", "panels", "dashboardId"):
		name = "dashboard"
	case has("function") && has("name"):
		name = "function"
	case has("body") && has("name"):
		name = "template"
	case has("url", "emails", "sns_topic_arn", "destination_type_name"):
		name = "destination"
	default:
		for _, k := range crdKinds {
			if k.rawMatch != nil && k.rawMatch(obj) {
				return k, nil
			}
		}
		return crdKind{}, errors.New("cannot tell which kind of object this is; raw API files must be a pipeline, alert, composite alert, SLO, synthetic, dashboard, function, template or destination body")
	}
	k, _ := kindByName(name)
	return k, nil
}
