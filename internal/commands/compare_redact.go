package commands

import (
	neturl "net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// minScrubbedSecret is the shortest credential value removed from error messages
const minScrubbedSecret = 4

// credentialReference is a value that only names where a credential lives, such as ${env:TOKEN}
var credentialReference = regexp.MustCompile(`^\$\{(env|file):[^${}]+\}$`)

// embeddedURL finds URLs inside free text, whose userinfo or query may carry a credential
var embeddedURL = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s"'<>]+`)

// plainHeaders are header names whose values are never credentials
var plainHeaders = map[string]bool{"content-type": true, "accept": true, "user-agent": true, "accept-encoding": true, "content-encoding": true}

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
	if isSecretPath(path, rules.secret) || reflect.DeepEqual(f, s) {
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

// defaultSecretPath applies to every kind: credential key names as exports classify them, and non-plain header values
func defaultSecretPath(path []string) bool {
	key := strings.ToLower(path[len(path)-1])
	for i := 0; i+1 < len(path); i++ {
		if strings.EqualFold(path[i], "headers") && !plainHeaders[strings.ToLower(path[i+1])] {
			return true
		}
	}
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
		return redactURLs(x)
	}
	return v
}

// sanitizeChild tests only the last field of path, as sanitizeValue already cleared every field above it
func sanitizeChild(path []string, v interface{}, secret func([]string) bool) interface{} {
	if secretField(path, secret) {
		return hiddenValue(v)
	}
	return sanitizeChildren(path, v, secret)
}

// hiddenValue keeps only what tells nothing about a credential: unset, empty, the placeholder or a whole env or file reference
func hiddenValue(v interface{}) interface{} {
	if v == nil {
		return nil
	}
	if s, ok := v.(string); ok && (s == "" || s == openobserve.SecretPlaceholder || credentialReference.MatchString(s)) {
		return s
	}
	return openobserve.SecretPlaceholder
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

// scrubSecrets replaces every listed credential in msg with the placeholder, longest first, then URL credentials
func scrubSecrets(msg string, secrets []string) string {
	sorted := append([]string(nil), secrets...)
	sort.Slice(sorted, func(i, j int) bool { return len(sorted[i]) > len(sorted[j]) })
	for _, s := range sorted {
		// Very short values would garble the message and are no meaningful leak on their own.
		if len(s) < minScrubbedSecret || s == openobserve.SecretPlaceholder {
			continue
		}
		msg = strings.ReplaceAll(msg, s, openobserve.SecretPlaceholder)
	}
	return redactURLs(msg)
}
