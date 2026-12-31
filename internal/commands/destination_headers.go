package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"strconv"
	"strings"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"gopkg.in/yaml.v3"
)

// headersFromText matches headersFrom in a file's text in any letter case and with _ or - between the words
var headersFromText = regexp.MustCompile(`(?i)headers[-_]*from`)

// YAML double-quoted keys may spell ASCII letters and separators with hex escapes.
// Decode those escapes for the conservative text pre-check only; the YAML parser
// still decides whether the match is an actual field, alias or user-map key.
var yamlHexEscape = regexp.MustCompile(`\\(?:x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|U[0-9a-fA-F]{8})`)

func mentionsHeadersFrom(data []byte) bool {
	if headersFromText.Match(data) {
		return true
	}
	return headersFromText.Match(yamlHexEscape.ReplaceAllFunc(data, func(escape []byte) []byte {
		n, err := strconv.ParseUint(string(escape[2:]), 16, 32)
		if err == nil && n <= 127 {
			return []byte{byte(n)}
		}
		return escape
	}))
}

// resolveHeadersFrom moves each headersFrom value, read only from a Secret document of the files, into spec.Headers before any
// request; it returns the values by header name, and a refusal names the Secret and key, never a value
func resolveHeadersFrom(spec *o2types.OpenObserveDestinationSpec, refs *manifestRefs) (map[string]string, error) {
	if len(spec.HeadersFrom) == 0 {
		return nil, nil
	}
	// The client sends an empty type with no template, so it is refused, as the CRD requires a type.
	if spec.Type == "" {
		return nil, errors.New("spec.type is required with headersFrom: set it to http, the only type that sends headers")
	}
	if errs := openobserve.HeadersFromErrors(*spec); len(errs) > 0 {
		return nil, errors.New(strings.Join(errs, "; "))
	}
	headers := maps.Clone(spec.Headers)
	if headers == nil {
		headers = map[string]string{}
	}
	resolved := make(map[string]string, len(spec.HeadersFrom))
	for i, h := range spec.HeadersFrom {
		v, err := refs.headerValue(fmt.Sprintf("spec.headersFrom[%d] (header %s)", i, h.Name), h.ValueFrom)
		if err != nil {
			return nil, err
		}
		headers[h.Name] = v
		resolved[h.Name] = v
	}
	spec.Headers, spec.HeadersFrom = headers, nil
	return resolved, nil
}

// headerValue is the key ref names of the Secret document in exactly the references' namespace, used only when the Secret is
// labelled for destination headers, as the operator requires, and the value passes the operator's checks
func (r *manifestRefs) headerValue(field string, ref o2types.SecretKeyRef) (string, error) {
	var ns string
	var values, labels map[string]string
	found := false
	// The operator reads only the Destination's namespace; an omitted one matches only another omitted one, as kubectl fills both alike.
	if r != nil {
		ns = r.ns
		values, found = r.secrets[ref.Name][ns]
		labels = r.secretLabels[ref.Name][ns]
	}
	if !found {
		return "", fmt.Errorf("%s: Secret %s, key %q, is not in the files %s; add it as a Kubernetes Secret document in the "+
			"Destination's namespace, labelled %s=true; the server's value is never used in its place", field, ref.Name, ref.Key,
			namespaceText(ns), o2types.DestinationHeadersLabel)
	}
	if labels[o2types.DestinationHeadersLabel] != "true" {
		return "", fmt.Errorf("%s: Secret %s is not labelled %s=true; only a Secret labelled for destination headers is sent, so key %q is not",
			field, ref.Name, o2types.DestinationHeadersLabel, ref.Key)
	}
	v, ok := values[ref.Key]
	if !ok {
		return "", fmt.Errorf("%s: Secret %s has no key %q", field, ref.Name, ref.Key)
	}
	if problem := openobserve.HeaderValueProblem([]byte(v)); problem != "" {
		return "", fmt.Errorf("%s: key %q of Secret %s %s, so it is not sent", field, ref.Key, ref.Name, problem)
	}
	if openobserve.IsSecretPlaceholder(v) {
		return "", fmt.Errorf("%s: key %q of Secret %s still holds %s from o2 export; put the real value in the Secret", field, ref.Key,
			ref.Name, openobserve.SecretPlaceholder)
	}
	return v, nil
}

// checkHeadersFrom resolves the headersFrom of every Destination document before any request, so a file missing a Secret writes
// nothing; a Destination with headersFrom that is misspelled or cannot be decoded stops the run too
func checkHeadersFrom(docs []manifestDoc, refs *manifestRefs) error {
	for _, doc := range docs {
		// rawKind may read a destination body with a body field as a template, so any body with a destination's fields is checked.
		if !doc.crd && (doc.kind.name == "destination" || rawLooksLikeDestination(doc.raw)) {
			if err := rawHeadersFromError(doc.raw); err != nil {
				return fmt.Errorf("%s: %w", doc.source, err)
			}
		}
		if !doc.crd || doc.kind.name != "destination" {
			continue
		}
		present, err := headersFromShape(doc)
		if err != nil {
			return fmt.Errorf("%s: %w", doc.source, err)
		}
		var obj o2types.OpenObserveDestination
		if err := decodeCRD(doc, &obj); err != nil {
			if present {
				return fmt.Errorf("%s: %w", doc.source, err)
			}
			continue
		}
		if _, err := resolveHeadersFrom(&obj.Spec, refs.in(docNamespace(doc))); err != nil {
			return fmt.Errorf("%s: %w", doc.source, err)
		}
	}
	return nil
}

// headersFromShape reports whether a Destination document sets headersFrom in any spelling, refusing any but the exact one of it,
// its fields and the metadata that scopes its Secrets, since the JSON decoder drops or case-folds the others and Kubernetes does not
func headersFromShape(doc manifestDoc) (bool, error) {
	var obj map[string]interface{}
	_ = json.Unmarshal(doc.raw, &obj)
	if path := misplacedHeadersFrom(obj); path != "" {
		return true, fmt.Errorf("%s must be spec.headersFrom; anywhere else it would be dropped, and with it the headers it names", path)
	}
	present := false
	for specKey, specValue := range obj {
		spec, ok := specValue.(map[string]interface{})
		if !ok || !lookalike(specKey, "spec") {
			continue
		}
		for key, value := range spec {
			if !lookalike(key, "headersFrom") {
				continue
			}
			present = true
			if err := spelled(specKey, "spec", ""); err != nil {
				return true, err
			}
			if err := spelled(key, "headersFrom", "spec."); err != nil {
				return true, err
			}
			list, _ := value.([]interface{})
			for i, item := range list {
				if err := headerFromEntryShape(fmt.Sprintf("spec.headersFrom[%d].", i), item); err != nil {
					return true, err
				}
			}
		}
	}
	if !present {
		return false, nil
	}
	for key, value := range obj {
		if err := spelledAs(key, "", "metadata"); err != nil {
			return true, err
		}
		meta, _ := value.(map[string]interface{})
		for metaKey := range meta {
			if err := spelledAs(metaKey, "metadata.", "name", "namespace"); err != nil {
				return true, err
			}
		}
	}
	return true, nil
}

// misplacedHeadersFrom is the path of a key that is headersFrom in any spelling anywhere in a Destination CRD but directly under
// spec, or ""; keys of the user's own maps, such as header names and labels, are never taken for one
func misplacedHeadersFrom(v interface{}) string {
	return keyLikeHeadersFrom(v, nil, func(path []string) bool { return len(path) == 1 && lookalike(path[0], "spec") }, crdUserMap)
}

// headerFromEntryShape refuses a misspelled name, valueFrom, valueFrom.name or valueFrom.key in one headersFrom entry
func headerFromEntryShape(prefix string, item interface{}) error {
	entry, _ := item.(map[string]interface{})
	for key, value := range entry {
		if err := spelledAs(key, prefix, "name", "valueFrom"); err != nil {
			return err
		}
		ref, ok := value.(map[string]interface{})
		if !ok || !lookalike(key, "valueFrom") {
			continue
		}
		for refKey := range ref {
			if err := spelledAs(refKey, prefix+"valueFrom.", "name", "key"); err != nil {
				return err
			}
		}
	}
	return nil
}

// spelledAs refuses key when it is one of wants in another letter case or with _ or - between its words
func spelledAs(key, prefix string, wants ...string) error {
	for _, want := range wants {
		if lookalike(key, want) {
			return spelled(key, want, prefix)
		}
	}
	return nil
}

// lookalike reports whether key is want up to letter case and _ or - between words, such as headers_from for headersFrom
func lookalike(key, want string) bool {
	norm := strings.NewReplacer("_", "", "-", "")
	return strings.EqualFold(norm.Replace(key), norm.Replace(want))
}

// spelled refuses key when it is want in another letter case
func spelled(key, want, prefix string) error {
	if key != want {
		return fmt.Errorf("%s%s must be spelled %s", prefix, key, want)
	}
	return nil
}

// checkDestinationTargets refuses, before any write, two Destination documents that write one server destination when either has
// headersFrom, since every apply would then write one's headers over the other's; organizations are resolved, so a name and its
// identifier count as one, which may list the organizations
func (p *planner) checkDestinationTargets(docs []manifestDoc) error {
	type target struct {
		source      string
		headersFrom bool
	}
	var dests []manifestDoc
	var specs []o2types.OpenObserveDestinationSpec
	withHeaders := false
	for _, doc := range docs {
		var obj o2types.OpenObserveDestination
		if !doc.crd || doc.kind.name != "destination" || decodeCRD(doc, &obj) != nil || obj.Spec.Name == "" {
			continue
		}
		dests, specs = append(dests, doc), append(specs, obj.Spec)
		withHeaders = withHeaders || len(obj.Spec.HeadersFrom) > 0
	}
	// Without headersFrom nothing is resolved here, so such files make the same requests as on main.
	if !withHeaders {
		return nil
	}
	seen := map[string]target{}
	for i, doc := range dests {
		org, err := p.org(specs[i].Org)
		if err != nil {
			org = p.orgName(specs[i].Org)
		}
		key := org + "\x00" + specs[i].Name
		first, ok := seen[key]
		if !ok {
			seen[key] = target{source: doc.source, headersFrom: len(specs[i].HeadersFrom) > 0}
			continue
		}
		if first.headersFrom || len(specs[i].HeadersFrom) > 0 {
			return fmt.Errorf("%s and %s both write destination %s in organization %s; with headersFrom, every apply would write one's "+
				"headers over the other's, so give one of them another spec.name or organization", first.source, doc.source, specs[i].Name, org)
		}
	}
	return nil
}

// namesHeadersFrom is the path of the first key that is headersFrom in any spelling in any document of a destination file, YAML or
// JSON, outside the user's own maps; a document that does not parse refuses the file, since what follows it was not seen
func namesHeadersFrom(data []byte) (string, error) {
	// A file whose text never spells headersFrom is read as on main, whatever its later documents hold.
	if !mentionsHeadersFrom(data) {
		return "", nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	for n := 1; ; n++ {
		var doc interface{}
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		if err != nil {
			return "", fmt.Errorf("document %d is not valid YAML: %w", n, yamlValueFreeError(err))
		}
		userMap := crdUserMap
		// As parseDestinationData does, a document with a top-level name and no kind is the short form; any other is read as a CRD.
		if top := genericMap(doc); top != nil && !hasKeyLikeIn(top, "apiVersion") && !hasKeyLikeIn(top, "kind") {
			if name, _ := top["name"].(string); name != "" {
				userMap = flatUserMap
			}
		}
		if path := keyLikeHeadersFrom(doc, nil, nil, userMap); path != "" {
			return path, nil
		}
	}
}

// keyLikeHeadersFrom is the path of the first key under v that is headersFrom in any spelling, except where allowed, without
// looking inside the maps userMap names, whose keys are the user's own; YAML aliases and merge keys arrive already resolved
func keyLikeHeadersFrom(v interface{}, path []string, allowed, userMap func(path []string) bool) string {
	if userMap(path) {
		return ""
	}
	if m := genericMap(v); m != nil {
		for k, item := range m {
			at := append(append([]string(nil), path...), k)
			if lookalike(k, "headersFrom") && (allowed == nil || !allowed(path)) {
				return strings.Join(at, ".")
			}
			if p := keyLikeHeadersFrom(item, at, allowed, userMap); p != "" {
				return p
			}
		}
	}
	if list, ok := v.([]interface{}); ok {
		for i, item := range list {
			if p := keyLikeHeadersFrom(item, append(append([]string(nil), path...), strconv.Itoa(i)), allowed, userMap); p != "" {
				return p
			}
		}
	}
	return ""
}

// crdUserMap is true for the maps of a CRD whose keys the user names: spec.headers, spec.metadata, and metadata labels and annotations
func crdUserMap(path []string) bool {
	if len(path) != 2 {
		return false
	}
	return (path[0] == "spec" && (path[1] == "headers" || path[1] == "metadata")) ||
		(path[0] == "metadata" && (path[1] == "labels" || path[1] == "annotations"))
}

// flatUserMap is true for the maps of a short-form file or raw API body whose keys the user names: headers and metadata
func flatUserMap(path []string) bool {
	return len(path) == 1 && (path[0] == "headers" || path[0] == "metadata")
}

// genericMap is v as a map with string keys, for both the JSON decoder's maps and YAML's maps with keys of any type, else nil
func genericMap(v interface{}) map[string]interface{} {
	switch m := v.(type) {
	case map[string]interface{}:
		return m
	case map[interface{}]interface{}:
		out := make(map[string]interface{}, len(m))
		for k, item := range m {
			out[fmt.Sprint(k)] = item
		}
		return out
	}
	return nil
}

// hasKeyLikeIn reports whether m has a key that is want in any spelling
func hasKeyLikeIn(m map[string]interface{}, want string) bool {
	for k := range m {
		if lookalike(k, want) {
			return true
		}
	}
	return false
}

// writeHeadersFromJSONError is writeHeadersFromError for a raw API JSON body, scanned as JSON, so text YAML refuses, such as an
// escaped supplementary character, is read as main reads it
func writeHeadersFromJSONError(file string, raw []byte) error {
	var body interface{}
	if json.Unmarshal(raw, &body) != nil || keyLikeHeadersFrom(body, nil, nil, flatUserMap) == "" {
		return nil
	}
	return headersFromWriteRefusal(file)
}

// headersFromWriteRefusal is the fixed refusal of destination create and update for a file with headersFrom
func headersFromWriteRefusal(file string) error {
	return fmt.Errorf("%s has headersFrom, which o2 destination create and update do not resolve; convert it to a Destination CRD with "+
		"its Secret documents and apply it with: o2 apply -f %s --crd", file, file)
}

// writeHeadersFromError refuses, for destination create and update, a file with headersFrom in any spelling, which they do not
// resolve, or one that cannot be read through to check
func writeHeadersFromError(file string, data []byte) error {
	path, err := namesHeadersFrom(data)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if path == "" {
		return nil
	}
	return headersFromWriteRefusal(file)
}

// rawLooksLikeDestination reports whether a raw API body has a field only a destination has
func rawLooksLikeDestination(raw []byte) bool {
	var top map[string]json.RawMessage
	if json.Unmarshal(raw, &top) != nil {
		return false
	}
	for _, k := range []string{"url", "emails", "sns_topic_arn", "destination_type_name"} {
		if _, ok := top[k]; ok {
			return true
		}
	}
	return false
}

// rawHeadersFromError refuses a raw API destination body with headersFrom in any spelling, which only a Destination CRD with its
// Secret documents can resolve
func rawHeadersFromError(raw []byte) error {
	var body interface{}
	if json.Unmarshal(raw, &body) != nil {
		return nil
	}
	if path := keyLikeHeadersFrom(body, nil, nil, flatUserMap); path != "" {
		return fmt.Errorf("%s: a raw API body cannot use headersFrom; give a Destination CRD with its Secret documents and pass --crd", path)
	}
	return nil
}

// namespaceText names namespace ns in a message
func namespaceText(ns string) string {
	if ns == "" {
		return "without a namespace"
	}
	return "in namespace " + ns
}

// resolvedValues are the values of resolved headers, for removal from errors
func resolvedValues(resolved map[string]string) []string {
	out := make([]string, 0, len(resolved))
	for _, v := range resolved {
		out = append(out, v)
	}
	return out
}

// secretDocLabels is a Secret document's metadata.labels
func secretDocLabels(doc manifestDoc) map[string]string {
	var obj struct {
		Metadata struct {
			Labels map[string]string `json:"labels"`
		} `json:"metadata"`
	}
	_ = json.Unmarshal(doc.raw, &obj)
	return obj.Metadata.Labels
}
