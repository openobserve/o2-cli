package commands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
	k8syaml "sigs.k8s.io/yaml"
)

// maxSkipWarnings is how many skipped documents of other API groups one command names before it prints only their total
const maxSkipWarnings = 3

// maxOwnSkipWarnings is the same for skipped openobserve.ai documents, which are more likely a typo the user must see
const maxOwnSkipWarnings = 10

// yamlLinePattern is the line of a YAML syntax error, matched only where the library's own format puts it
var yamlLinePattern = regexp.MustCompile(`^yaml: line (\d+): `)

// yamlTypeLinePattern is the line of one entry of a YAML type error, each entry starting its own line
var yamlTypeLinePattern = regexp.MustCompile(`^  line (\d+): `)

// fieldPathPattern is a key or dotted key path an error may print as it is
var fieldPathPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.\[\]-]{0,127}$`)

// jsonUnmarshalerType marks a type that decodes its own JSON, so any key under it is its own business
var jsonUnmarshalerType = reflect.TypeOf((*json.Unmarshaler)(nil)).Elem()

// errYAMLTooLarge stops a walk whose document expands past its limit; the caller names the limit
var errYAMLTooLarge = errors.New("the YAML expands past its limit")

// yamlBudget is what every YAML stream of one command may still use, and how many documents it skipped
type yamlBudget struct {
	// documents counts down every document read, empty and skipped ones included
	documents int
	// bytes counts down the expanded size of every document: scalar bytes, again for each alias use, plus one per node
	bytes   int64
	skipped int
	// foreign and own count the skipped documents outside and inside the openobserve.ai group, each against its own cap
	foreign int
	own     int
}

// yamlLimits bounds one YAML stream: its own expanded size and the budget it shares with the command's other streams
type yamlLimits struct {
	source string
	bytes  int64
	budget *yamlBudget
}

// yamlDocument is one document of a stream that passed the alias and size checks, numbered from 1 with empty ones counted
type yamlDocument struct {
	number int
	line   int
	node   *yaml.Node
}

// yamlProblem is a refused document: the line of the node at fault and a fixed description
type yamlProblem struct {
	line int
	text string
}

func (p yamlProblem) Error() string {
	return fmt.Sprintf("line %d: %s", p.line, p.text)
}

// yamlFault is a value-free YAML error: fixed text and the line when known
type yamlFault struct {
	line int
	text string
	// tagged marks a value its explicit tag does not fit, and unknown names a field strict decoding refused, so either can be located
	tagged  bool
	unknown string
}

func (f yamlFault) Error() string {
	if f.line > 0 {
		return fmt.Sprintf("line %d: %s", f.line, f.text)
	}
	return f.text
}

// locate fills in the line, and an unknown field's path, from the document the decoder read
func (f yamlFault) locate(root *yaml.Node) yamlFault {
	return f.locateFor(root, nil, false)
}

// locateFor is locate checked against target, the type strict decoding filled, so a valid key of the same name is not named
func (f yamlFault) locateFor(root *yaml.Node, target reflect.Type, kubernetes bool) yamlFault {
	switch {
	case f.tagged:
		f.line = yamlTaggedLine(root, kubernetes)
	case f.unknown != "":
		var hits []yamlKeyHit
		for _, h := range yamlKeyHits(root, f.unknown, nil) {
			if target == nil || unknownIn(target, h.path) {
				hits = append(hits, h)
			}
		}
		// Only a key the decoder must have meant is named; otherwise the field is named without a place.
		if len(hits) == 1 {
			f.line, f.text = hits[0].line, "unknown field "+shownKey(hits[0].dotted())
		} else {
			f.text = "an unknown field " + shownKey(f.unknown)
		}
	}
	return f
}

// at is the fault with the file and document it is in
func (f yamlFault) at(source string, document int) error {
	if f.line > 0 {
		return fmt.Errorf("%s: document %d, line %d: %s", source, document, f.line, f.text)
	}
	return fmt.Errorf("%s: document %d: %s", source, document, f.text)
}

// yamlPathStep is one step from a document's root: a mapping key, or an index into a list
type yamlPathStep struct {
	key    string
	index  int
	inList bool
}

// yamlKeyHit is one key of a document, by its path and line
type yamlKeyHit struct {
	path []yamlPathStep
	line int
}

// dotted is the hit's path as keys joined by dots, with list indexes in brackets
func (h yamlKeyHit) dotted() string {
	var b strings.Builder
	for _, step := range h.path {
		switch {
		case step.inList:
			fmt.Fprintf(&b, "[%d]", step.index)
		case b.Len() > 0:
			b.WriteString("." + step.key)
		default:
			b.WriteString(step.key)
		}
	}
	return b.String()
}

// yamlWalk measures one document; only its own anchors may be aliased, since a yaml.v3 Decoder keeps anchors across documents
type yamlWalk struct {
	anchored map[*yaml.Node]bool
	open     map[*yaml.Node]bool
	sizes    map[*yaml.Node]int64
	limit    int64
	// aliases is true when the document defines or uses an anchor
	aliases bool
}

// size is n's expanded size, refusing an alias to another document's anchor or to its own container, and a size over limit
func (w *yamlWalk) size(n *yaml.Node) (int64, error) {
	if n.Kind == yaml.AliasNode {
		w.aliases = true
		switch {
		case n.Alias == nil || !w.anchored[n.Alias]:
			return 0, yamlProblem{line: n.Line, text: "an alias refers to an anchor outside its document"}
		case w.open[n.Alias]:
			return 0, yamlProblem{line: n.Line, text: "an alias refers to a node that holds it"}
		}
		return w.sizes[n.Alias], nil
	}
	if n.Anchor != "" {
		w.aliases = true
		w.anchored[n], w.open[n] = true, true
	}
	total := int64(1 + len(n.Value))
	for _, c := range n.Content {
		s, err := w.size(c)
		if err != nil {
			return 0, err
		}
		if total += s; total > w.limit {
			return 0, errYAMLTooLarge
		}
	}
	if total > w.limit {
		return 0, errYAMLTooLarge
	}
	if n.Anchor != "" {
		delete(w.open, n)
		w.sizes[n] = total
	}
	return total, nil
}

// newYAMLBudget is the budget of the files one command reads
func newYAMLBudget() *yamlBudget {
	return &yamlBudget{documents: maxManifestDocuments, bytes: maxManifestTotal}
}

// decodeYAMLDocuments hands each document of data to each after refusing cross-document aliases, aliases in a Secret, and
// expansion past the limits; every document read, empty or not, counts toward the budget
func decodeYAMLDocuments(data []byte, limits yamlLimits, each func(yamlDocument) error) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	left := limits.bytes
	for number := 1; ; number++ {
		var root yaml.Node
		err := dec.Decode(&root)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%s: document %d is not valid YAML: %w", limits.source, number, yamlValueFreeError(err))
		}
		if limits.budget.documents <= 0 {
			return fmt.Errorf("%s: the files hold more than %d documents; apply them in parts", limits.source, maxManifestDocuments)
		}
		limits.budget.documents--
		line := yamlDocumentLine(&root)
		w := yamlWalk{anchored: map[*yaml.Node]bool{}, open: map[*yaml.Node]bool{}, sizes: map[*yaml.Node]int64{},
			limit: min(left, limits.budget.bytes)}
		size, err := w.size(&root)
		switch {
		case errors.Is(err, errYAMLTooLarge) && left <= limits.budget.bytes:
			return fmt.Errorf("%s: document %d, line %d: the file expands to more than %d MiB", limits.source, number, line,
				maxManifestBytes>>20)
		case errors.Is(err, errYAMLTooLarge):
			return fmt.Errorf("%s: document %d, line %d: the files expand to more than %d MiB; apply them in parts", limits.source,
				number, line, maxManifestTotal>>20)
		case err != nil:
			return fmt.Errorf("%s: document %d, %w", limits.source, number, err)
		}
		left -= size
		limits.budget.bytes -= size
		if w.aliases && yamlDocumentKind(&root) == secretKind.kind {
			return fmt.Errorf("%s: document %d, line %d: a Secret may not use YAML anchors or aliases", limits.source, number, line)
		}
		if err := each(yamlDocument{number: number, line: line, node: &root}); err != nil {
			return err
		}
	}
}

// yamlDocumentLine is the line a document's content starts on
func yamlDocumentLine(root *yaml.Node) int {
	if len(root.Content) > 0 {
		return root.Content[0].Line
	}
	return root.Line
}

// yamlDocumentKind is the kind a document declares, as decoding resolves it through aliases and merge keys
func yamlDocumentKind(root *yaml.Node) string {
	var probe struct {
		Kind interface{} `yaml:"kind"`
	}
	_ = root.Decode(&probe)
	kind, _ := probe.Kind.(string)
	return kind
}

// yamlValueFreeError describes a YAML error by its line and kind only, since the library's text can quote a value
func yamlValueFreeError(err error) error {
	var path *fs.PathError
	var jsonType *json.UnmarshalTypeError
	var jsonSyntax *json.SyntaxError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &path):
		return path
	case errors.As(err, &jsonType) && jsonType.Field != "" && jsonType.Type != nil:
		if integerOutOfRange(jsonType) {
			return yamlFault{text: fmt.Sprintf("a whole number at or under field %s is outside the range its field accepts", jsonType.Field)}
		}
		return yamlFault{text: fmt.Sprintf("a value at or under field %s is not the %s it needs to be", jsonType.Field, kindWord(jsonType.Type))}
	case errors.As(err, &jsonType):
		return yamlFault{text: "a value does not have the type its field needs"}
	case errors.As(err, &jsonSyntax):
		return yamlFault{text: "the YAML could not be converted to JSON"}
	}
	for inner := errors.Unwrap(err); inner != nil; inner = errors.Unwrap(err) {
		err = inner
	}
	text := err.Error()
	if m := yamlLinePattern.FindStringSubmatch(text); m != nil {
		return yamlFault{line: atoi(m[1]), text: "the YAML is not valid"}
	}
	if rest, ok := strings.CutPrefix(text, "yaml: unmarshal errors:\n"); ok {
		return yamlTypeErrors(rest)
	}
	if name, ok := strings.CutPrefix(text, "json: unknown field "); ok {
		if unquoted, err := strconv.Unquote(name); err == nil {
			return yamlFault{text: "unknown field " + shownKey(unquoted), unknown: unquoted}
		}
		return yamlFault{text: "unknown field"}
	}
	switch {
	case strings.HasPrefix(text, "yaml: cannot decode "):
		return yamlFault{text: "a value does not have the type its YAML tag names", tagged: true}
	case strings.HasPrefix(text, "yaml: unknown anchor "):
		return yamlFault{text: "an alias names an anchor that is not defined before it"}
	}
	return yamlFault{text: "the YAML could not be processed"}
}

// yamlTypeErrors classifies the first entry of a YAML type error list, each entry starting its own line
func yamlTypeErrors(entries string) yamlFault {
	for _, entry := range strings.Split(entries, "\n") {
		m := yamlTypeLinePattern.FindStringSubmatch(entry)
		if m == nil {
			continue
		}
		// Strict decoding reports a repeated key in these words: yaml v2 "already set in map", yaml v3 "already defined".
		detail := entry[len(m[0]):]
		if (strings.HasPrefix(detail, "key ") && strings.HasSuffix(detail, " already set in map")) ||
			(strings.HasPrefix(detail, "mapping key ") && strings.Contains(detail, " already defined at line ")) {
			return yamlFault{line: atoi(m[1]), text: "a key appears twice in one map"}
		}
		return yamlFault{line: atoi(m[1]), text: "a value does not have the type its field needs"}
	}
	return yamlFault{text: "a value does not have the type its field needs"}
}

// yamlErrorFor is yamlValueFreeError located in data's first document for a decoder that gives no line, checked against target when set
func yamlErrorFor(data []byte, err error, target reflect.Type, kubernetes bool) error {
	free := yamlValueFreeError(err)
	fault, ok := free.(yamlFault)
	if !ok || fault.line > 0 || (!fault.tagged && fault.unknown == "") {
		return free
	}
	var root yaml.Node
	if yaml.Unmarshal(data, &root) != nil {
		return free
	}
	return fault.locateFor(&root, target, kubernetes)
}

// yamlFileError is a YAML error of the file at path, whose parsers read only its first document, with file, document and line
func yamlFileError(path string, data []byte, err error) error {
	return yamlLocatedFileError(path, data, err, nil, false)
}

// yamlKubernetesFileError locates errors from the Kubernetes YAML 1.1 decoder.
func yamlKubernetesFileError(path string, data []byte, err error) error {
	return yamlLocatedFileError(path, data, err, nil, true)
}

// yamlStrictFileError locates errors from strict Kubernetes decoding, including unknown fields checked against target.
func yamlStrictFileError(path string, data []byte, err error, target reflect.Type) error {
	return yamlLocatedFileError(path, data, err, target, true)
}

func yamlLocatedFileError(path string, data []byte, err error, target reflect.Type, kubernetes bool) error {
	located := yamlErrorFor(data, err, target, kubernetes)
	if fault, ok := located.(yamlFault); ok {
		return fault.at(path, 1)
	}
	return located
}

// atoi is a line number the library printed, digits only by the pattern that found it
func atoi(digits string) int {
	n, _ := strconv.Atoi(digits)
	return n
}

// shownKey is a key from a file as an error names it: plain when it is a field-like name, quoted otherwise
func shownKey(key string) string {
	if fieldPathPattern.MatchString(key) {
		return key
	}
	return strconv.Quote(shortText(key))
}

// yamlTaggedLine is the line of the first scalar whose explicit tag its value does not fit, or 0
func yamlTaggedLine(n *yaml.Node, kubernetes bool) int {
	if n.Kind == yaml.ScalarNode && n.Style&yaml.TaggedStyle != 0 {
		if kubernetes {
			// The original Kubernetes decoder accepts YAML 1.1 scalars (e.g. !!bool yes).
			// Check the tagged scalar with the same rules, not yaml.v3's YAML 1.2 rules.
			if data, err := yaml.Marshal(n); err == nil {
				if _, err := k8syaml.YAMLToJSON(data); err != nil && strings.HasPrefix(err.Error(), "yaml: cannot decode ") {
					return n.Line
				}
			}
		} else {
			var v interface{}
			if n.Decode(&v) != nil {
				return n.Line
			}
		}
	}
	for _, c := range n.Content {
		if line := yamlTaggedLine(c, kubernetes); line > 0 {
			return line
		}
	}
	return 0
}

// yamlKeyHits are the mapping keys named name, each with its path of keys and list indexes and its line
func yamlKeyHits(n *yaml.Node, name string, prefix []yamlPathStep) []yamlKeyHit {
	var out []yamlKeyHit
	switch n.Kind {
	case yaml.DocumentNode:
		for _, c := range n.Content {
			out = append(out, yamlKeyHits(c, name, prefix)...)
		}
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			key := n.Content[i]
			path := append(append([]yamlPathStep(nil), prefix...), yamlPathStep{key: key.Value})
			if key.Value == name {
				out = append(out, yamlKeyHit{path: path, line: key.Line})
			}
			out = append(out, yamlKeyHits(n.Content[i+1], name, path)...)
		}
	case yaml.SequenceNode:
		for i, c := range n.Content {
			out = append(out, yamlKeyHits(c, name, append(append([]yamlPathStep(nil), prefix...), yamlPathStep{index: i, inList: true}))...)
		}
	}
	return out
}

// unknownIn is true when the last key of path is no field of the struct type its parent keys lead to from t
func unknownIn(t reflect.Type, path []yamlPathStep) bool {
	for i, step := range path {
		t = derefType(t)
		if reflect.PointerTo(t).Implements(jsonUnmarshalerType) {
			return false
		}
		switch {
		case step.inList && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array):
			t = t.Elem()
		case step.inList:
			return false
		case t.Kind() == reflect.Map:
			t = t.Elem()
		case t.Kind() == reflect.Struct:
			field, ok := jsonField(t, step.key)
			if !ok {
				return i == len(path)-1
			}
			t = field
		default:
			return false
		}
	}
	return false
}

// jsonField is the type of the field encoding/json fills for key in struct t, embedded structs included, matched without case
func jsonField(t reflect.Type, key string) (reflect.Type, bool) {
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		name, _, _ := strings.Cut(tag, ",")
		if tag == "-" || (f.PkgPath != "" && !f.Anonymous) {
			continue
		}
		if f.Anonymous && name == "" && derefType(f.Type).Kind() == reflect.Struct {
			if ft, ok := jsonField(derefType(f.Type), key); ok {
				return ft, true
			}
			continue
		}
		if name == "" {
			name = f.Name
		}
		if strings.EqualFold(name, key) {
			return f.Type, true
		}
	}
	return nil, false
}

// derefType is t without its pointers
func derefType(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t
}

// integerOutOfRange identifies a whole-number overflow without exposing the number itself.
func integerOutOfRange(err *json.UnmarshalTypeError) bool {
	number, ok := strings.CutPrefix(err.Value, "number ")
	digits := strings.TrimPrefix(number, "-")
	if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
		return false
	}
	switch err.Type.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		_, parseErr := strconv.ParseInt(number, 10, err.Type.Bits())
		return errors.Is(parseErr, strconv.ErrRange)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if magnitude, negative := strings.CutPrefix(number, "-"); negative {
			value, parseErr := strconv.ParseUint(magnitude, 10, err.Type.Bits())
			return errors.Is(parseErr, strconv.ErrRange) || (parseErr == nil && value > 0)
		}
		_, parseErr := strconv.ParseUint(number, 10, err.Type.Bits())
		return errors.Is(parseErr, strconv.ErrRange)
	}
	return false
}

// kindWord names the kind of value a Go type holds in the words of a YAML file
func kindWord(t reflect.Type) string {
	switch t.Kind() {
	case reflect.String:
		return "text"
	case reflect.Bool:
		return "true or false"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "whole number"
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "whole number of 0 or more"
	case reflect.Float32, reflect.Float64:
		return "number"
	case reflect.Slice:
		// encoding/json reads a []byte field from base64 text.
		if t.Elem().Kind() == reflect.Uint8 {
			return "text"
		}
		return "list"
	case reflect.Array:
		return "list"
	case reflect.Map, reflect.Struct, reflect.Pointer, reflect.Interface:
		return "object"
	}
	return "value"
}
