package commands

import (
	"bytes"
	"encoding/base64"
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

// envShowServerErrors hands the client the reply to a refused credential-bearing write, scrubbed, instead of a sanitised one
const envShowServerErrors = "O2_SHOW_SERVER_ERRORS"

// maxKeptReply bounds the part of a refused reply read to sanitise it
const maxKeptReply = 1 << 20

// shortPiece is the length under which a piece of text is matched only as a whole word, so it cannot cut into other words
const shortPiece = 4

// withheldValue stands for a value of a refused reply that the client reads but whose content is not allowlisted
const withheldValue = "withheld"

// withheldIssueText stands for the text of a refused publish's findings, which may quote the YAML
const withheldIssueText = "finding text withheld because the request carried credentials"

// cipherKeyNotFound keeps the "Key NAME not found" shape by which the client tells a missing cipher key from a missing API
const cipherKeyNotFound = "Key (name withheld) not found"

// credentialSegments are API path segments of objects that carry credentials, so every write to them is credential-bearing
var credentialSegments = map[string]bool{
	"destinations": true, "synthetics": true, "fleet": true, "cipher_keys": true, "service_accounts": true,
	"ingestion-tokens": true, "integrations": true, "users": true, "rumtoken": true, "oncall": true, "status_pages": true,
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
	"Pipeline destination must have a pipeline id", "Slack app needs Enterprise", "Function already exist",
	// pkg/openobserve compares these whole: the 500 messages of an Enterprise server without OpenFGA.
	"Failed to list roles", "Something went wrong", "Failed to get role permissions", "Failed to update role",
	"Failed to delete role", "Failed to list groups", "Failed to create group", "Failed to update group",
	"Failed to get group", "Failed to delete group",
	// Several routes answer a missing object with exactly this; the status page client confirms a 404 by a listing instead.
	"not found",
}

// replyMarkers are the phrases pkg/openobserve and the CLI look for in an error reply; a sanitised reply keeps each it held
var replyMarkers = []string{
	"rate_limit_exceeded", "already exists", "already started", "already", "unique", "duplicate", "references",
	"is currently in use", "is in use for", "is being deleted", "does not exist", "associated with streams",
	"Access to this endpoint is blocked", "No valid field found", "Cannot delete pattern, associated with",
	"Pattern with id", "corrected SLO slices", "not supported", "unauthorized access",
	"Alert calibration is disabled", "Anomaly detection is disabled", "Cipher keys are not enabled",
	"Downtimes are not enabled", "fleet management is disabled", "External alert sources not enabled",
	"Anomaly config not found", "downtime not found", "integration not found", "report not found",
	"child_referenced", "child_not_eligible", "child_is_composite", "composite_too_deep", "composite_cycle",
	"child_not_accessible", "composite_writes_disabled", "composite_super_cluster_unsupported",
	"composite_graph_lock_unavailable", "(status 400)", "(status 403)", "(status 404)", "(status 409)", "status 403",
	"require an enterprise license", "not enabled on this installation", "being set up for this region", "need an active subscription",
}

// replyMarkerPatterns find each marker in any case, since some checks lower-case the reply and others do not
var replyMarkerPatterns = func() []*regexp.Regexp {
	out := make([]*regexp.Regexp, len(replyMarkers))
	for i, m := range replyMarkers {
		out[i] = regexp.MustCompile("(?i)" + regexp.QuoteMeta(m))
	}
	return out
}()

// errorCodePattern is an enumerated error code such as rate_limit_exceeded, the only text form of a code shown
var errorCodePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{2,63}$`)

// traceIDPattern is a server-generated trace ID, shown so the operator of the server can find the failure
var traceIDPattern = regexp.MustCompile(`^[0-9A-Fa-f-]{16,64}$`)

// fieldNamePattern is a request field name that may be named in a summary; other keys are never shown
var fieldNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{1,63}$`)

// issueKeyPattern is a pipeline ID, by which fleet validation keys its findings
var issueKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_./-]{1,128}$`)

// severityPattern is a finding's enumerated severity, by which the client counts errors
var severityPattern = regexp.MustCompile(`^[a-z]{1,16}$`)

// refusedWrites are the credential-bearing requests the server refused during the running command
var refusedWrites refusedLog

// refusedWrite is what is kept of a refused credential-bearing write; the server's reply is never kept
type refusedWrite struct {
	// secrets are the request's credential strings, removed from every printed line
	secrets []string
	// body is the sanitised reply the client was handed, printed as summary; both are empty when the reply was shown
	body    string
	summary string
}

// credentialRequest is what a sanitised reply must not show of a credential-bearing request, and the field names it may
type credentialRequest struct {
	secrets []string
	// values are every string the request carried, so no reply part equal to one is shown
	values map[string]bool
	fields []string
}

// sanitise builds the reply the client is handed: allowlisted parts and every marker it branches on, in the reply's JSON shape
func (r credentialRequest) sanitise(status int, raw []byte) (body, summary string) {
	reply, isObject := replyObject(raw)
	summary = r.summary(status, reply, string(raw), markersIn(scrubSecrets(string(raw), r.secrets)))
	if !isObject {
		return summary, summary
	}
	out := safeReply{Code: r.safeCode(status, reply), TraceID: r.traceID(reply), Issues: r.safeIssues(reply)}
	if msg, _ := reply["message"].(string); msg != "" {
		out.Message = summary
		if shown, whole := r.fixedMessage(reply); whole {
			out.Message = shown
		}
	}
	if out.Message != summary {
		out.Summary = summary
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(out) != nil {
		return summary, summary
	}
	return strings.TrimSuffix(b.String(), "\n"), summary
}

// summary is the allowlisted account of the reply: status, enumerated code, fixed message, markers, trace ID and field names
func (r credentialRequest) summary(status int, reply map[string]interface{}, raw string, markers []string) string {
	head := fmt.Sprintf("HTTP %d", status)
	if text := http.StatusText(status); text != "" && len(markersIn(text)) == 0 {
		head += " " + text
	}
	parts := []string{head}
	shown := ""
	if code := r.shownCode(status, reply); code != "" {
		parts = append(parts, "code "+code)
		shown += code + "\n"
	}
	if msg, _ := r.fixedMessage(reply); msg != "" {
		parts = append(parts, "message "+strconv.Quote(msg))
		shown += msg
	}
	var mentioned []string
	for _, m := range markers {
		if !strings.Contains(shown, m) {
			mentioned = append(mentioned, `"`+m+`"`)
		}
	}
	if len(mentioned) > 0 {
		parts = append(parts, "mentions "+strings.Join(mentioned, ", "))
	}
	if trace := r.traceID(reply); trace != "" {
		parts = append(parts, "trace ID "+trace)
	}
	if fields := r.namedFields(reply, raw); len(fields) > 0 {
		parts = append(parts, "fields named: "+strings.Join(fields, ", "))
	}
	return fmt.Sprintf("server reply withheld because the request carried credentials (%s; %s=true prints it)",
		strings.Join(parts, "; "), envShowServerErrors)
}

// shownCode is the reply's numeric code when it is not the status, or an enumerated code that holds no request value
func (r credentialRequest) shownCode(status int, reply map[string]interface{}) string {
	for _, key := range []string{"code", "error_code", "error"} {
		switch v := reply[key].(type) {
		case json.Number:
			if n, err := v.Int64(); err == nil && n != int64(status) && !r.holdsRequestValue(v.String()) {
				return strconv.FormatInt(n, 10)
			}
		case string:
			if errorCodePattern.MatchString(v) && !r.holdsRequestValue(v) {
				return v
			}
		}
	}
	return ""
}

// safeCode is the reply's code with its JSON type kept, since the client tells a feature's own 404 by the code's presence
func (r credentialRequest) safeCode(status int, reply map[string]interface{}) json.RawMessage {
	v, ok := reply["code"]
	if !ok {
		return nil
	}
	switch c := v.(type) {
	case nil:
		return json.RawMessage("null")
	case json.Number:
		if r.holdsRequestValue(c.String()) {
			return json.RawMessage(strconv.Itoa(status))
		}
		return json.RawMessage(c.String())
	case string:
		if errorCodePattern.MatchString(c) && !r.holdsRequestValue(c) {
			return json.RawMessage(strconv.Quote(c))
		}
	}
	return json.RawMessage(strconv.Quote(withheldValue))
}

// fixedMessage is the shown form of a message OpenObserve builds from no input; whole is true when it is the message itself
func (r credentialRequest) fixedMessage(reply map[string]interface{}) (shown string, whole bool) {
	msg, _ := reply["message"].(string)
	if strings.HasPrefix(msg, "Key ") && strings.HasSuffix(msg, " not found") {
		return cipherKeyNotFound, true
	}
	for _, fixed := range fixedServerMessages {
		switch {
		case r.holdsSecret(fixed):
		case msg == fixed:
			return fixed, true
		case strings.HasPrefix(msg, fixed+":"):
			return fixed + ": (detail withheld)", false
		}
	}
	return "", false
}

// traceID is the reply's trace ID when it has the form of one and is no request value
func (r credentialRequest) traceID(reply map[string]interface{}) string {
	trace, _ := reply["trace_id"].(string)
	if !traceIDPattern.MatchString(trace) || r.values[trace] || r.holdsSecret(trace) {
		return ""
	}
	return trace
}

// safeIssues keeps the keys and severities of fleet validation findings, which the client counts, without their text
func (r credentialRequest) safeIssues(reply map[string]interface{}) json.RawMessage {
	v, ok := reply["issues"]
	if !ok || v == nil {
		return nil
	}
	var issues openobserve.FleetConfigIssues
	data, err := json.Marshal(v)
	if err != nil || json.Unmarshal(data, &issues) != nil {
		return json.RawMessage(strconv.Quote(withheldValue))
	}
	keys := make([]string, 0, len(issues))
	for k := range issues {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make(openobserve.FleetConfigIssues, len(issues))
	for n, k := range keys {
		key := k
		if k != "" && (!issueKeyPattern.MatchString(k) || r.holdsSecret(k)) {
			key = fmt.Sprintf("%s-%d", withheldValue, n+1)
		}
		list := out[key]
		for _, i := range issues[k] {
			severity := i.Severity
			if !severityPattern.MatchString(severity) || r.holdsSecret(severity) {
				severity = withheldValue
			}
			list = append(list, openobserve.FleetConfigIssue{Severity: severity, Text: withheldIssueText})
		}
		out[key] = list
	}
	if data, err = json.Marshal(out); err != nil {
		return json.RawMessage(strconv.Quote(withheldValue))
	}
	return data
}

// namedFields are the request field names the reply's text mentions as whole words, except those holding a marker
func (r credentialRequest) namedFields(reply map[string]interface{}, raw string) []string {
	text := strings.ToLower(raw)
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
	for _, f := range r.fields {
		if len(out) == 8 {
			break
		}
		if fieldNamePattern.MatchString(f) && !r.values[f] && !r.holdsRequestValue(f) && len(markersIn(f)) == 0 &&
			len(tokenIndexes(text, strings.ToLower(f))) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// holdsSecret is true when s contains a credential of the request as a whole word
func (r credentialRequest) holdsSecret(s string) bool {
	for _, secret := range r.secrets {
		if secret != "" && len(tokenIndexes(s, secret)) > 0 {
			return true
		}
	}
	return false
}

// holdsRequestValue is true when s contains a credential of the request, or equals or contains another value it carried
func (r credentialRequest) holdsRequestValue(s string) bool {
	if r.holdsSecret(s) {
		return true
	}
	for v := range r.values {
		if v == s || (len(v) >= shortPiece && strings.Contains(s, v)) {
			return true
		}
	}
	return false
}

// scrubbedReply is the reply without the request's credentials; a cut reply loses a tail that could end inside one
func (r credentialRequest) scrubbedReply(raw []byte, cut bool) string {
	if cut {
		tail := 0
		for _, s := range r.secrets {
			for _, f := range secretForms(s) {
				tail = max(tail, len(f))
			}
		}
		raw = raw[:max(0, len(raw)-tail)]
	}
	return scrubSecrets(string(raw), r.secrets)
}

// safeReply is the JSON a refused credential-bearing write's JSON reply is replaced with
type safeReply struct {
	Code    json.RawMessage `json:"code,omitempty"`
	Message string          `json:"message,omitempty"`
	Summary string          `json:"summary,omitempty"`
	TraceID string          `json:"trace_id,omitempty"`
	Issues  json.RawMessage `json:"issues,omitempty"`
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

// replyGuard replaces the reply to a refused credential-bearing write with a sanitised one before the client reads it
type replyGuard struct {
	base http.RoundTripper
}

func (t *replyGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	// Every request carries the account's credentials in its headers, and a server may repeat them in an error reply.
	auth := authSecrets(req.Header)
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		resp, err := base.RoundTrip(req)
		if err != nil || resp.StatusCode < http.StatusBadRequest {
			return resp, err
		}
		return withoutAuthSecrets(resp, auth), nil
	}
	body, err := requestBody(req)
	if err != nil {
		return nil, err
	}
	resp, err := base.RoundTrip(req)
	if err != nil || resp.StatusCode < http.StatusBadRequest {
		return resp, err
	}
	r, ok := credentialWrite(req, body)
	if !ok {
		return withoutAuthSecrets(resp, auth), nil
	}
	r.secrets = append(r.secrets, auth...)
	// A failed read sanitises what arrived; nothing past the limit reaches the client.
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxKeptReply+1))
	_ = resp.Body.Close()
	cut := len(raw) > maxKeptReply
	raw = raw[:min(len(raw), maxKeptReply)]
	w := refusedWrite{secrets: r.secrets}
	var reply string
	if showServerErrors() {
		reply = r.scrubbedReply(raw, cut)
	} else {
		w.body, w.summary = r.sanitise(resp.StatusCode, raw)
		reply = w.body
	}
	refusedWrites.add(w)
	resp.Body = io.NopCloser(strings.NewReader(reply))
	resp.ContentLength = int64(len(reply))
	if resp.Header != nil {
		resp.Header.Set("Content-Length", strconv.Itoa(len(reply)))
		resp.Header.Del("Content-Encoding")
	}
	return resp, nil
}

// withoutAuthSecrets replaces the request's header credentials in an error reply, and has every later printed line scrubbed of them
func withoutAuthSecrets(resp *http.Response, auth []string) *http.Response {
	if len(auth) == 0 || resp.Body == nil {
		return resp
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, maxKeptReply+1))
	_ = resp.Body.Close()
	cut := len(raw) > maxKeptReply
	raw = raw[:min(len(raw), maxKeptReply)]
	reply := credentialRequest{secrets: auth}.scrubbedReply(raw, cut)
	if reply != string(raw) {
		refusedWrites.add(refusedWrite{secrets: auth})
	}
	resp.Body = io.NopCloser(strings.NewReader(reply))
	resp.ContentLength = int64(len(reply))
	if resp.Header != nil {
		resp.Header.Set("Content-Length", strconv.Itoa(len(reply)))
		resp.Header.Del("Content-Encoding")
	}
	return resp
}

// authSecrets are the credentials of a request's authentication headers in every form a server may repeat: the header value,
// its token, and a Basic token's decoded user:password and password
func authSecrets(h http.Header) []string {
	var out []string
	for _, name := range []string{"Authorization", "Proxy-Authorization"} {
		for _, v := range h.Values(name) {
			out = append(out, v)
			scheme, token, ok := strings.Cut(strings.TrimSpace(v), " ")
			if !ok {
				continue
			}
			token = strings.TrimSpace(token)
			out = append(out, token)
			if !strings.EqualFold(scheme, "basic") {
				continue
			}
			if decoded, err := base64.StdEncoding.DecodeString(token); err == nil {
				out = append(out, string(decoded))
				if _, pass, ok := strings.Cut(string(decoded), ":"); ok {
					out = append(out, pass)
				}
			}
		}
	}
	out = append(out, readCookies(h)...)
	var kept []string
	for _, s := range out {
		if s != "" {
			kept = append(kept, s)
		}
	}
	return kept
}

// readCookies is every Cookie header and each cookie's value
func readCookies(h http.Header) []string {
	var out []string
	for _, v := range h.Values("Cookie") {
		out = append(out, v)
		for _, part := range strings.Split(v, ";") {
			if _, value, ok := strings.Cut(part, "="); ok {
				out = append(out, strings.TrimSpace(value))
			}
		}
	}
	return out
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
func credentialWrite(req *http.Request, body []byte) (credentialRequest, bool) {
	r := credentialRequest{values: map[string]bool{}}
	var v interface{}
	if len(body) > 0 && json.Unmarshal(body, &v) != nil {
		v = string(body)
	}
	leaves := stringLeaves(v)
	for _, s := range leaves {
		r.values[s] = true
	}
	r.fields = fieldNames(v)
	r.secrets = requestSecrets(req.URL.Path, v)
	for _, vals := range req.URL.Query() {
		for _, val := range vals {
			r.values[val] = true
		}
	}
	segment, statusPage := false, false
	for _, s := range strings.Split(req.URL.Path, "/") {
		segment = segment || credentialSegments[s]
		statusPage = statusPage || s == "status_pages"
	}
	// A status page write is withheld whenever it has a body, as documented, even one without strings such as components [].
	bodied := statusPage && len(bytes.TrimSpace(body)) > 0
	return r, (segment && (len(leaves) > 0 || bodied)) || len(r.secrets) > 0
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
	if pw, ok := m["password"].(string); ok && pw != "" && strings.Contains(path, "/status_pages") {
		out = append(out, pw)
	}
	if text, ok := m["yaml"].(string); ok {
		out = append(out, collectorYAMLSecrets(text)...)
	}
	return out
}

// replyObject decodes a reply that is exactly one JSON object, keeping numbers as written
func replyObject(raw []byte) (map[string]interface{}, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]interface{}
	if dec.Decode(&m) != nil || m == nil {
		return nil, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, false
	}
	return m, true
}

// markersIn lists, cased as in text, the reply markers text holds, leaving out any that another one found contains
func markersIn(text string) []string {
	seen := map[string]bool{}
	var found []string
	for _, p := range replyMarkerPatterns {
		for _, m := range p.FindAllString(text, -1) {
			if !seen[m] {
				seen[m] = true
				found = append(found, m)
			}
		}
	}
	var out []string
	for i, m := range found {
		inner := false
		for j, other := range found {
			inner = inner || (i != j && len(other) > len(m) && strings.Contains(other, m))
		}
		if !inner {
			out = append(out, m)
		}
	}
	return out
}

// guardMessage prints each sanitised reply as its summary and removes every refused write's credentials from a line
func guardMessage(line string) string {
	for _, w := range refusedWrites.all() {
		if w.body != "" && w.body != w.summary {
			line = strings.ReplaceAll(line, w.body, w.summary)
		}
		line = scrubSecrets(line, w.secrets)
	}
	return redactURLs(line)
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
