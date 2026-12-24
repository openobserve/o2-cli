package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// maxShownValue is how much of a differing value a diff line shows
const maxShownValue = 120

// fieldDiff is one field whose value in the file differs from the server's; compareValues stores only redacted values
type fieldDiff struct {
	path   []string
	server interface{}
	file   interface{}
	// secret hides both values, which may be credentials
	secret bool
}

// compareRules say which fields of a kind are compared and how
type compareRules struct {
	// partial is true for paths whose fields the file leaves out are not compared, such as a dashboard's
	// server-filled settings
	partial func(path []string) bool
	// keepUnset lists dotted paths an update leaves as stored when the file does not set them
	keepUnset map[string]bool
	// ignore lists dotted paths never compared, such as server-maintained IDs
	ignore map[string]bool
	// secret is true for paths whose values must not be printed, along with everything below them
	secret func(path []string) bool
	// redacted, when set, supplies the values a difference shows, so value-based export redaction applies too
	redacted *redactedPair
	// nullSet compares a null the file sets with the whole server value, as the update sends it, instead of as a left-out field
	nullSet bool
	// exact is true for paths whose strings are compared byte for byte, without the trim of a final newline
	exact func(path []string) bool
}

// forSet returns the rules for a value the file sets: under nullSet, a null drops the rules that skip left-out fields below it
func (r compareRules) forSet(v interface{}) compareRules {
	if r.nullSet && v == nil {
		r.partial, r.keepUnset = nil, nil
	}
	return r
}

// compareValues lists the fields where file differs from server; a field one side leaves out equals a zero value of any type
func compareValues(file, server interface{}, rules compareRules) []fieldDiff {
	var out []fieldDiff
	compareAt(nil, file, server, rules, &out)
	sort.SliceStable(out, func(i, j int) bool { return strings.Join(out[i].path, ".") < strings.Join(out[j].path, ".") })
	return out
}

func compareAt(path []string, file, server interface{}, rules compareRules, out *[]fieldDiff) {
	if s, ok := file.(string); ok && openobserve.IsSecretPlaceholder(s) {
		// A placeholder stands for the server's secret, which an apply keeps; a URL around one is still compared, as its endpoint may have moved.
		if sv, _ := server.(string); !strings.Contains(s, "://") || s == redactURLs(sv) {
			return
		}
	}
	fm, fIsMap := file.(map[string]interface{})
	sm, sIsMap := server.(map[string]interface{})
	if fIsMap && (sIsMap || server == nil) {
		compareMaps(path, fm, sm, rules, out)
		return
	}
	if sIsMap && file == nil {
		compareMaps(path, map[string]interface{}{}, sm, rules, out)
		return
	}
	fl, fIsList := file.([]interface{})
	sl, sIsList := server.([]interface{})
	if fIsList && sIsList && len(fl) == len(sl) {
		for i := range fl {
			compareAt(append(clonePath(path), strconv.Itoa(i)), fl[i], sl[i], rules.forSet(fl[i]), out)
		}
		return
	}
	if rules.exact != nil && rules.exact(path) {
		if reflect.DeepEqual(file, server) {
			return
		}
	} else if sameValue(file, server) {
		return
	}
	*out = append(*out, shownDiff(path, file, server, rules))
}

func compareMaps(path []string, file, server map[string]interface{}, rules compareRules, out *[]fieldDiff) {
	keys := map[string]bool{}
	for k := range file {
		keys[k] = true
	}
	for k := range server {
		keys[k] = true
	}
	for k := range keys {
		p := append(clonePath(path), k)
		dotted := strings.Join(p, ".")
		if rules.ignore[dotted] {
			continue
		}
		fv, inFile := file[k]
		if !inFile && (rules.keepUnset[dotted] || (rules.partial != nil && rules.partial(p))) {
			continue
		}
		r := rules
		if inFile {
			r = rules.forSet(fv)
		}
		compareAt(p, fv, server[k], r, out)
	}
}

func clonePath(path []string) []string {
	return append([]string(nil), path...)
}

// sameValue compares scalars, taking a missing value as equal to a zero one and numbers by value
func sameValue(a, b interface{}) bool {
	// Two values that are both present must agree in type too, so 0 and false still differ.
	if a == nil || b == nil {
		return isZeroValue(a) && isZeroValue(b)
	}
	if af, ok := number(a); ok {
		bf, ok := number(b)
		return ok && af == bf
	}
	// The server drops the final newline a YAML block adds to code and templates.
	if as, ok := a.(string); ok {
		bs, ok := b.(string)
		return ok && strings.TrimRight(as, "\n") == strings.TrimRight(bs, "\n")
	}
	return reflect.DeepEqual(a, b)
}

// isZeroValue is true for null, false, 0, "" and empty lists and maps
func isZeroValue(v interface{}) bool {
	switch x := v.(type) {
	case nil:
		return true
	case bool:
		return !x
	case string:
		return x == ""
	case []interface{}:
		return len(x) == 0
	case map[string]interface{}:
		return len(x) == 0
	}
	f, ok := number(v)
	return ok && f == 0
}

func number(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	}
	return 0, false
}

// toGeneric turns v into plain JSON values (maps, lists, float64), the form compareValues reads
func toGeneric(v interface{}) (map[string]interface{}, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	out := map[string]interface{}{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// formatDiff renders one field difference for a person, hiding secret values
func formatDiff(prefix string, d fieldDiff) string {
	path := strings.Join(d.path, ".")
	if prefix != "" {
		path = prefix + "." + path
	}
	// Differences built outside compareValues reach here unredacted, so the export classifiers run again.
	server, file := sanitizeValue(d.path, d.server, nil), sanitizeValue(d.path, d.file, nil)
	if d.secret || reflect.DeepEqual(server, file) {
		return fmt.Sprintf("%s: differs (secret, not shown)", path)
	}
	ss, sok := server.(string)
	fs, fok := file.(string)
	if sok && fok {
		server, file = differingPart(ss, fs)
	}
	return fmt.Sprintf("%s: server %s, file %s", path, showValue(server), showValue(file))
}

// differingPart cuts two long strings to the stretch around where they first differ
func differingPart(a, b string) (string, string) {
	if len(a) <= maxShownValue && len(b) <= maxShownValue {
		return a, b
	}
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	start := max(i-maxShownValue/4, 0)
	cut := func(s string) string {
		if start >= len(s) {
			return "..."
		}
		return "..." + s[start:]
	}
	return cut(a), cut(b)
}

// showValue is a value as compact JSON, shortened to maxShownValue characters
func showValue(v interface{}) string {
	if v == nil {
		return "(unset)"
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	// Expressions such as a && b read better unescaped.
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return fmt.Sprintf("%v", v)
	}
	s := strings.TrimSuffix(buf.String(), "\n")
	if len(s) > maxShownValue {
		s = s[:maxShownValue] + "..."
	}
	return s
}
