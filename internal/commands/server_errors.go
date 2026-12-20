package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// envShowServerErrors prints the server's reply to a refused credential-bearing write instead of its summary
const envShowServerErrors = "O2_SHOW_SERVER_ERRORS"

// maxKeptReply bounds the part of a refused reply kept to find it in printed messages
const maxKeptReply = 1 << 20

// shortPiece is the length under which a piece of a reply is matched only as a whole word, so it cannot cut into other words
const shortPiece = 4

// credentialSegments are API path segments of objects that carry credentials, so every write to them is credential-bearing
var credentialSegments = map[string]bool{
	"destinations": true, "synthetics": true, "fleet": true, "cipher_keys": true, "service_accounts": true,
	"ingestion-tokens": true, "integrations": true, "users": true, "rumtoken": true, "oncall": true,
}

// fixedServerMessages are OpenObserve messages built from no input; one followed by ": detail" is shown without the detail
var fixedServerMessages = []string{
	"Unauthorized Access", "Not Supported", "Access to this endpoint is blocked", "Resource not found",
	"User not found", "Organization not found", "Integration not found", "Token not found", "Folder not found",
	"Config not found", "Setting not found", "Template not found", "Destination not found",
	"Destination with the same name already exists", "Destination name cannot be empty",
	"Destination must contain either template or pipeline id", "HTTP destination must have a url",
	"Destination URL blocked by SSRF guard", "SNS destination must have Topic ARN and Region",
	"Email destination must have at least one email recipient", "Email destination recipients must be part of this org",
	"Email destination must have SMTP configured", "Alert destination must have a template",
	"Pipeline destination must have a pipeline id", "Slack app needs Enterprise",
}

// errorCodePattern is an enumerated error code such as rate_limit_exceeded, the only text form of a code shown
var errorCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,63}$`)

// traceIDPattern is a server-generated trace ID, shown so the operator of the server can find the failure
var traceIDPattern = regexp.MustCompile(`^[0-9A-Fa-f-]{16,64}$`)

// fieldNamePattern is a request field name that may be named in a summary; other keys are never shown
var fieldNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{1,63}$`)

// refusedWrites are the credential-bearing requests the server refused during the running command
var refusedWrites refusedLog

// refusedWrite is a refused credential-bearing request: its reply, and what of the request may be named in a summary
type refusedWrite struct {
	status int
	reply  string
	// secrets are the request's credential strings, removed from every printed line
	secrets []string
	// values are every string the request carried, so no part of the reply equal to one is shown
	values map[string]bool
	// fields are the request's field names, the only request text a summary may show
	fields []string
}

// summary is the allowlisted account of the reply: status, enumerated code, trace ID, a fixed message and field names
func (w refusedWrite) summary() string {
	parts := []string{fmt.Sprintf("HTTP %d %s", w.status, http.StatusText(w.status))}
	var reply map[string]interface{}
	_ = json.Unmarshal([]byte(w.reply), &reply)
	if code := w.shownCode(reply); code != "" {
		parts = append(parts, "code "+code)
	}
	if msg := w.fixedMessage(reply); msg != "" {
		parts = append(parts, "message "+strconv.Quote(msg))
	}
	if trace, ok := reply["trace_id"].(string); ok && traceIDPattern.MatchString(trace) && !w.values[trace] {
		parts = append(parts, "trace ID "+trace)
	}
	if fields := w.namedFields(reply); len(fields) > 0 {
		parts = append(parts, "fields named: "+strings.Join(fields, ", "))
	}
	return fmt.Sprintf("server reply withheld because the request carried credentials (%s; %s=true prints it)",
		strings.Join(parts, "; "), envShowServerErrors)
}

// shownCode is the reply's numeric code when it is not the status, or an enumerated code that holds no request value
func (w refusedWrite) shownCode(reply map[string]interface{}) string {
	for _, key := range []string{"code", "error_code", "error"} {
		switch v := reply[key].(type) {
		case float64:
			if int(v) != w.status && v == float64(int(v)) {
				return strconv.Itoa(int(v))
			}
		case string:
			if errorCodePattern.MatchString(v) && !w.holdsRequestValue(v) {
				return v
			}
		}
	}
	return ""
}

// fixedMessage is the reply's message when it is, or starts with, a message OpenObserve builds from no input
func (w refusedWrite) fixedMessage(reply map[string]interface{}) string {
	msg, _ := reply["message"].(string)
	for _, fixed := range fixedServerMessages {
		switch {
		case w.holdsSecret(fixed):
		case msg == fixed:
			return fixed
		case strings.HasPrefix(msg, fixed+":"):
			return fixed + ": (detail withheld)"
		}
	}
	return ""
}

// namedFields are the request field names the reply's text mentions as whole words
func (w refusedWrite) namedFields(reply map[string]interface{}) []string {
	text := strings.ToLower(w.reply)
	if reply != nil {
		var b strings.Builder
		for _, key := range []string{"message", "error", "error_detail", "hint"} {
			if s, ok := reply[key].(string); ok {
				b.WriteString(s + "\n")
			}
		}
		text = strings.ToLower(b.String())
	}
	var out []string
	for _, f := range w.fields {
		if len(out) == 8 {
			break
		}
		if fieldNamePattern.MatchString(f) && !w.values[f] && !w.holdsRequestValue(f) && len(tokenIndexes(text, strings.ToLower(f))) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// holdsSecret is true when s contains a credential of the request as a whole word
func (w refusedWrite) holdsSecret(s string) bool {
	for _, secret := range w.secrets {
		if secret != "" && len(tokenIndexes(s, secret)) > 0 {
			return true
		}
	}
	return false
}

// holdsRequestValue is true when s contains a credential of the request, or equals or contains another value it carried
func (w refusedWrite) holdsRequestValue(s string) bool {
	if w.holdsSecret(s) {
		return true
	}
	for v := range w.values {
		if v == s || (len(v) >= shortPiece && strings.Contains(s, v)) {
			return true
		}
	}
	return false
}

// pieces are the forms in which the client or the CLI may have put the reply, or a part of it, into a message
func (w refusedWrite) pieces() []string {
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		for _, form := range []string{s, strings.TrimSpace(s), oneLine(s), quotedInner(s), quotedInner(oneLine(s))} {
			if form != "" && !seen[form] {
				seen[form] = true
				out = append(out, form)
			}
		}
	}
	add(w.reply)
	// A client that shortens the reply still prints its start.
	const head = 64
	if len(w.reply) > head {
		add(w.reply[:head])
		add(oneLine(w.reply)[:min(head, len(oneLine(w.reply)))])
	}
	var reply interface{}
	if json.Unmarshal([]byte(w.reply), &reply) == nil {
		for _, leaf := range stringLeaves(reply) {
			// A leaf equal to a plain request value, such as the object's name, is already in the CLI's own text.
			if !w.values[leaf] || w.isSecret(leaf) {
				add(leaf)
			}
		}
	}
	return out
}

func (w refusedWrite) isSecret(s string) bool {
	for _, secret := range w.secrets {
		if s == secret {
			return true
		}
	}
	return false
}

// refusedLog collects refused writes; the transport records from the client's goroutines
type refusedLog struct {
	mu    sync.Mutex
	items []refusedWrite
}

func (l *refusedLog) add(w refusedWrite) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, w)
}

func (l *refusedLog) all() []refusedWrite {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]refusedWrite(nil), l.items...)
}

func (l *refusedLog) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = nil
}

// replyGuard records the replies the server sends to credential-bearing writes it refuses, leaving every reply unchanged
type replyGuard struct {
	base http.RoundTripper
}

func (t *replyGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		return base.RoundTrip(req)
	}
	body, err := requestBody(req)
	if err != nil {
		return nil, err
	}
	resp, err := base.RoundTrip(req)
	if err != nil || resp.StatusCode < http.StatusBadRequest {
		return resp, err
	}
	w, ok := credentialWrite(req, body)
	if !ok {
		return resp, nil
	}
	// A failed read still records what arrived, since the client may print that part.
	kept, _ := io.ReadAll(io.LimitReader(resp.Body, maxKeptReply))
	// The client reads the same bytes, followed by whatever was not kept, so its own size limit still applies.
	resp.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(kept), resp.Body), resp.Body}
	w.status = resp.StatusCode
	w.reply = string(kept)
	refusedWrites.add(w)
	return resp, nil
}

// guardReplies installs the reply guard; the client's own HTTP client is copied, never shared
func guardReplies(client *openobserve.Client) {
	if client.HTTPClient == nil {
		return
	}
	copied := *client.HTTPClient
	copied.Transport = &replyGuard{base: copied.Transport}
	client.HTTPClient = &copied
}

// requestBody reads the body the request will send, leaving it readable for the transport
func requestBody(req *http.Request) ([]byte, error) {
	if req.Body == nil || req.Body == http.NoBody {
		return nil, nil
	}
	if req.GetBody != nil {
		rc, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}
	data, err := io.ReadAll(req.Body)
	_ = req.Body.Close()
	req.Body = io.NopCloser(bytes.NewReader(data))
	return data, err
}

// credentialWrite describes a write of any string to a credential-bearing API, or one whose body the export classifiers flag
func credentialWrite(req *http.Request, body []byte) (refusedWrite, bool) {
	w := refusedWrite{values: map[string]bool{}}
	var v interface{}
	if len(body) > 0 && json.Unmarshal(body, &v) != nil {
		v = string(body)
	}
	leaves := stringLeaves(v)
	for _, s := range leaves {
		w.values[s] = true
	}
	w.fields = fieldNames(v)
	w.secrets = requestSecrets(req.URL.Path, v)
	for _, vals := range req.URL.Query() {
		for _, val := range vals {
			w.values[val] = true
		}
	}
	segment := false
	for _, s := range strings.Split(req.URL.Path, "/") {
		segment = segment || credentialSegments[s]
	}
	return w, (segment && len(leaves) > 0) || len(w.secrets) > 0
}

// requestSecrets lists the credential strings of a request body by the export classifiers, and those of its kind
func requestSecrets(path string, v interface{}) []string {
	out := secretStrings(v, nil, nil)
	m, ok := v.(map[string]interface{})
	if !ok {
		return out
	}
	if strings.Contains(path, "/synthetics") {
		out = append(out, syntheticSecrets(m)...)
	}
	if text, ok := m["yaml"].(string); ok {
		out = append(out, collectorYAMLSecrets(text)...)
	}
	return out
}

// guardMessage replaces in a printed line every refused credential-bearing reply with its summary, then scrubs credentials
func guardMessage(line string) string {
	writes := refusedWrites.all()
	show := showServerErrors()
	for _, w := range writes {
		if !show {
			line = withholdReply(line, w)
		}
		line = scrubSecrets(line, w.secrets)
	}
	return redactURLs(line)
}

// withholdReply replaces the span of line holding w's reply, from its first to its last piece, with w's summary
func withholdReply(line string, w refusedWrite) string {
	start, end := -1, -1
	for _, piece := range w.pieces() {
		for _, at := range pieceIndexes(line, piece) {
			if start < 0 || at < start {
				start = at
			}
			end = max(end, at+len(piece))
		}
	}
	if start < 0 {
		return line
	}
	// Reply text the client changed beyond recognition sits between the status and the first piece found.
	marker := regexp.MustCompile(fmt.Sprintf(`status(?: code)? %d\)?(?:, body)?: ?`, w.status))
	for _, m := range marker.FindAllStringIndex(line[:start], -1) {
		start = m[1]
	}
	return line[:start] + w.summary() + line[end:]
}

// pieceIndexes finds piece in line, short pieces only as whole words
func pieceIndexes(line, piece string) []int {
	if len(piece) < shortPiece {
		return tokenIndexes(line, piece)
	}
	var out []int
	for from := 0; ; {
		i := strings.Index(line[from:], piece)
		if i < 0 {
			return out
		}
		out = append(out, from+i)
		from += i + 1
	}
}

// tokenIndexes finds s in text where neither neighbour is a letter or digit
func tokenIndexes(text, s string) []int {
	var out []int
	if s == "" {
		return out
	}
	for from := 0; ; {
		i := strings.Index(text[from:], s)
		if i < 0 {
			return out
		}
		at := from + i
		if !wordByte(text, at-1) && !wordByte(text, at+len(s)) {
			out = append(out, at)
		}
		from = at + 1
	}
}

func wordByte(text string, i int) bool {
	if i < 0 || i >= len(text) {
		return false
	}
	c := text[i]
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// showServerErrors is O2_SHOW_SERVER_ERRORS; anything but a true value keeps replies withheld
func showServerErrors() bool {
	on, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(envShowServerErrors)))
	return err == nil && on
}

// quotedInner is s as %q or a JSON string would print it, without the quotes
func quotedInner(s string) string {
	q := strconv.Quote(s)
	return q[1 : len(q)-1]
}

// stringLeaves lists every string in a decoded JSON value, at any depth
func stringLeaves(v interface{}) []string {
	var out []string
	switch x := v.(type) {
	case string:
		out = append(out, x)
	case map[string]interface{}:
		for _, item := range x {
			out = append(out, stringLeaves(item)...)
		}
	case []interface{}:
		for _, item := range x {
			out = append(out, stringLeaves(item)...)
		}
	}
	return out
}

// fieldNames lists, sorted and once each, the object keys of a decoded JSON value at any depth
func fieldNames(v interface{}) []string {
	seen := map[string]bool{}
	var walk func(x interface{})
	walk = func(x interface{}) {
		switch t := x.(type) {
		case map[string]interface{}:
			for k, item := range t {
				seen[k] = true
				walk(item)
			}
		case []interface{}:
			for _, item := range t {
				walk(item)
			}
		}
	}
	walk(v)
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
