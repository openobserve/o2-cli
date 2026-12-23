package commands

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	neturl "net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/openobserve/o2-cli/v2/internal/config"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// embeddedURL finds URLs inside free text, whose userinfo or query may carry a credential
var embeddedURL = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)

// credentialProbe is a path every export treats as a credential, so FleetConfigSecretValue judges only the value there
var credentialProbe = []string{"password"}

// scrubbedError is err with credential values and URL credentials removed from its text, still unwrapping to err
type scrubbedError struct {
	err     error
	secrets []string
}

func (e scrubbedError) Error() string {
	return scrubSecrets(e.err.Error(), e.secrets)
}

func (e scrubbedError) Unwrap() error {
	return e.err
}

// Format prints the scrubbed message with every verb, %#v included, never the wrapped error or the credentials themselves
func (e scrubbedError) Format(f fmt.State, verb rune) {
	if verb == 'q' {
		fmt.Fprint(f, strconv.Quote(e.Error()))
		return
	}
	fmt.Fprint(f, e.Error())
}

// redactedPair is the compared file and server values with credentials already replaced by the kind's export redaction
type redactedPair struct {
	file   interface{}
	server interface{}
}

// shownDiff builds the difference at path holding only redacted values, so no credential can reach any output
func shownDiff(path []string, file, server interface{}, rules compareRules) fieldDiff {
	if rules.redacted != nil {
		file = redactedAt(rules.redacted.file, path, file)
		server = redactedAt(rules.redacted.server, path, server)
	}
	f := sanitizeValue(path, file, rules.secret)
	s := sanitizeValue(path, server, rules.secret)
	// The raw values differ, so redacted values that are equal differ only in a credential.
	if reflect.DeepEqual(f, s) {
		return fieldDiff{path: clonePath(path), secret: true}
	}
	return fieldDiff{path: clonePath(path), server: s, file: f}
}

// isSecretPath is true when path or any field above it holds a credential, by the kind's rule or the export classifiers
func isSecretPath(path []string, secret func([]string) bool) bool {
	for i := 1; i <= len(path); i++ {
		if secretField(path[:i], secret) {
			return true
		}
	}
	return false
}

// secretField tests only the last field of path
func secretField(path []string, secret func([]string) bool) bool {
	return (secret != nil && secret(path)) || defaultSecretPath(path)
}

// defaultSecretPath applies to every kind the export's classifier: credential key names, header values and credential lists
func defaultSecretPath(path []string) bool {
	key := strings.ToLower(path[len(path)-1])
	// Fields such as passwordSecretRef name a Kubernetes Secret rather than hold a credential.
	if strings.HasSuffix(key, "ref") || strings.HasSuffix(key, "refs") {
		return false
	}
	return openobserve.FleetConfigSecretPath(path)
}

// sanitizeValue returns a copy of v at path with every credential replaced, descending into maps and lists
func sanitizeValue(path []string, v interface{}, secret func([]string) bool) interface{} {
	if isSecretPath(path, secret) {
		return hiddenValue(v)
	}
	return sanitizeChildren(path, v, secret)
}

func sanitizeChildren(path []string, v interface{}, secret func([]string) bool) interface{} {
	switch x := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(x))
		for k, item := range x {
			out[k] = sanitizeChild(append(clonePath(path), k), item, secret)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(x))
		for i, item := range x {
			out[i] = sanitizeChild(append(clonePath(path), strconv.Itoa(i)), item, secret)
		}
		return out
	case string:
		return shownString(path, x)
	}
	return v
}

// shownString redacts URL credentials in s; a value the export still withholds after that is hidden whole
func shownString(path []string, s string) string {
	out := redactURLs(s)
	if len(path) > 0 && out == s && openobserve.FleetConfigSecretValue(path, s) {
		return openobserve.SecretPlaceholder
	}
	return out
}

// sanitizeChild tests only the last field of path, as sanitizeValue already cleared every field above it
func sanitizeChild(path []string, v interface{}, secret func([]string) bool) interface{} {
	if secretField(path, secret) {
		return hiddenValue(v)
	}
	return sanitizeChildren(path, v, secret)
}

// hiddenValue keeps only what the export would keep at a credential: unset, empty, the placeholder or a lone env or file reference
func hiddenValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	s, ok := v.(string)
	if ok && (s == openobserve.SecretPlaceholder || (!openobserve.IsSecretPlaceholder(s) && !openobserve.FleetConfigSecretValue(credentialProbe, s))) {
		return s
	}
	return openobserve.SecretPlaceholder
}

// shownEndpoint is an endpoint as it may be printed: without user, password, query or fragment, or a placeholder when it does not parse
func shownEndpoint(endpoint string) string {
	return config.ShownEndpoint(endpoint)
}

// redactURLs replaces URL passwords, token user names, credential query values and secret webhook paths in s
func redactURLs(s string) string {
	if !strings.Contains(s, "://") {
		return s
	}
	return embeddedURL.ReplaceAllStringFunc(s, func(u string) string {
		spec := o2types.OpenObserveDestinationSpec{URL: u}
		openobserve.RedactDestinationSecrets(&spec, []openobserve.ExportNote{{Path: []string{"url"}, Secret: true}})
		return spec.URL
	})
}

// redactedAt is the value at path in a redacted tree; a value the redaction dropped is shown as the placeholder
func redactedAt(root interface{}, path []string, raw interface{}) interface{} {
	v, ok := valueAt(root, path)
	if raw != nil && (!ok || v == nil) {
		return openobserve.SecretPlaceholder
	}
	return v
}

// valueAt walks maps and lists along path; ok is false when the path leaves the tree
func valueAt(root interface{}, path []string) (interface{}, bool) {
	v := root
	for _, p := range path {
		switch x := v.(type) {
		case map[string]interface{}:
			v = x[p]
		case []interface{}:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		case nil:
			return nil, true
		default:
			return nil, false
		}
	}
	return v, true
}

// secretStrings lists the credential strings of v, as the sanitizer or the redacted tree hides them, with their URL parts
func secretStrings(v, redacted interface{}, secret func([]string) bool) []string {
	var out []string
	var walk func(path []string, x interface{})
	walk = func(path []string, x interface{}) {
		switch t := x.(type) {
		case map[string]interface{}:
			for k, item := range t {
				walk(append(clonePath(path), k), item)
			}
		case []interface{}:
			for i, item := range t {
				walk(append(clonePath(path), strconv.Itoa(i)), item)
			}
		case string:
			r, ok := valueAt(redacted, path)
			if sanitizeValue(path, t, secret) != t || (redacted != nil && ok && r != t) {
				out = append(out, credentialPieces(t)...)
			}
		}
	}
	walk(nil, v)
	return out
}

// credentialPieces is s and, for each URL in it, the user name or password and query values a redaction would hide
func credentialPieces(s string) []string {
	out := []string{s}
	for _, raw := range embeddedURL.FindAllString(s, -1) {
		u, err := neturl.Parse(raw)
		if err != nil {
			continue
		}
		if u.User != nil {
			pw, ok := u.User.Password()
			if !ok {
				pw = u.User.Username()
			}
			out = append(out, pw)
		}
		for _, values := range u.Query() {
			out = append(out, values...)
		}
	}
	return out
}

// scrubSecrets replaces every listed credential in msg, in each form a server may echo it in, then URL credentials
func scrubSecrets(msg string, secrets []string) string {
	var forms []string
	for _, s := range secrets {
		if s != "" && s != openobserve.SecretPlaceholder {
			forms = append(forms, secretForms(s)...)
		}
	}
	sort.Slice(forms, func(i, j int) bool { return len(forms[i]) > len(forms[j]) })
	for _, f := range forms {
		msg = replacePiece(msg, f, openobserve.SecretPlaceholder)
	}
	return redactURLs(msg)
}

// secretForms is s as sent and as a reply may carry it: JSON- or Go-quoted, with escaped slashes or \u escapes, URL-encoded, base64
func secretForms(s string) []string {
	plain, _ := json.Marshal(s)
	var noHTML bytes.Buffer
	enc := json.NewEncoder(&noHTML)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	quoted := []string{s, unquoted(string(plain)), unquoted(strings.TrimSpace(noHTML.String())), quotedInner(s),
		unquoted(strconv.QuoteToASCII(s)), unicodeEscaped(s, "%04x"), unicodeEscaped(s, "%04X")}
	raw := []byte(s)
	forms := append(quoted, neturl.QueryEscape(s), neturl.PathEscape(s), base64.StdEncoding.EncodeToString(raw),
		base64.URLEncoding.EncodeToString(raw), base64.RawStdEncoding.EncodeToString(raw), base64.RawURLEncoding.EncodeToString(raw))
	for _, f := range quoted {
		forms = append(forms, strings.ReplaceAll(f, "/", `\/`))
	}
	seen := map[string]bool{}
	var out []string
	for _, f := range forms {
		if f != "" && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// unquoted drops the quotes around a quoted string
func unquoted(q string) string {
	if len(q) < 2 {
		return q
	}
	return q[1 : len(q)-1]
}

// unicodeEscaped is s with every character written as a JSON \u escape in hex digits of format, as some serializers echo strings
func unicodeEscaped(s, format string) string {
	var b strings.Builder
	for _, r := range s {
		units := []rune{r}
		if r > 0xFFFF {
			r1, r2 := utf16.EncodeRune(r)
			units = []rune{r1, r2}
		}
		for _, u := range units {
			b.WriteString(`\u` + fmt.Sprintf(format, u))
		}
	}
	return b.String()
}

// replacePiece replaces piece in msg with repl; a short piece only where it is a whole word, so it cannot garble other words
func replacePiece(msg, piece, repl string) string {
	at := pieceIndexes(msg, piece)
	if len(at) == 0 {
		return msg
	}
	var b strings.Builder
	last := 0
	for _, i := range at {
		if i < last {
			continue
		}
		b.WriteString(msg[last:i])
		b.WriteString(repl)
		last = i + len(piece)
	}
	b.WriteString(msg[last:])
	return b.String()
}
