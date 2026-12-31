package commands

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	neturl "net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
)

// envShowServerErrors hands the client the reply to a refused credential-bearing write, scrubbed, instead of a sanitised one
const envShowServerErrors = "O2_SHOW_SERVER_ERRORS"

// maxKeptReply bounds the part of a refused reply read to sanitise it
const maxKeptReply = 1 << 20

// shortPiece is the length under which a piece of text is matched only as a whole word, so it cannot cut into other words
const shortPiece = 4

// guardChunk is how much of a reply the credential guard reads at a time
const guardChunk = 32 << 10

// defaultReplyLimit is the operator client's response limit when O2_MAX_RESPONSE_BYTES is unset, for a guard given none
const defaultReplyLimit = 64 << 20

// neutralWrite is the guidance a refused or cut 2xx reply to a request other than GET or HEAD ends with
const neutralWrite = "if this request was a write it may have been applied, so check before sending it again"

// escapeContext is how far the guard looks back for an escape before a piece, the length of \uXXXX
const escapeContext = 6

// minGuardedPlainWord is the length from which a letters-only or digits-only password is guarded bare, since replies rarely hold such words
const minGuardedPlainWord = 16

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

// cliRefusal is the first reply of the running command the guard refused or found cut short; Execute ends the command with it
var cliRefusal refusalLatch

// errRepeatedCredentials fails the read of a reply that holds the request's credentials, before any of them reaches the client
var errRepeatedCredentials = errors.New("the server reply repeated the request's credentials")

// plainWord is a password of only letters or only digits, which replies may hold as ordinary words, numbers and keys
var plainWord = regexp.MustCompile(`^(?:[A-Za-z]+|[0-9]+)$`)

// refusedWrite is what is kept of a refused credential-bearing write; the server's reply is never kept
type refusedWrite struct {
	// secrets are the request's credential strings, removed from every printed line
	secrets []string
	// body is the sanitised reply the client was handed, printed as summary; both are empty when the reply was shown
	body    string
	summary string
}

// Format prints a refused write with every verb, %#v included, as counts, never its credentials or reply
func (w refusedWrite) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "refusedWrite{secrets: %d withheld, body: %d bytes withheld, summary: %d bytes withheld}", len(w.secrets), len(w.body),
		len(w.summary))
}

// credentialRequest is what a sanitised reply must not show of a credential-bearing request, and the field names it may
type credentialRequest struct {
	secrets []string
	// values are every string the request carried, so no reply part equal to one is shown
	values map[string]bool
	fields []string
}

// Format prints a request with every verb, %#v included, as counts, never its credentials, values or field names
func (r credentialRequest) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "credentialRequest{secrets: %d withheld, values: %d withheld, fields: %d withheld}", len(r.secrets), len(r.values),
		len(r.fields))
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

// Format prints the log with every verb, %#v included, as a count; the mutex keeps it from being formatted by value
func (l *refusedLog) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "refusedLog{items: %d withheld}", len(l.all()))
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
	// latch, when set, makes one refused reply stop every later request through any guard sharing it
	latch *refusalLatch
	// limit is the client's response limit, which a write's reply read here must not pass; 0 is defaultReplyLimit
	limit int64
}

func (t *replyGuard) RoundTrip(req *http.Request) (*http.Response, error) {
	path := scrubSecrets(req.URL.Path, authSecrets(req.Header))
	if first := t.latch.get(); first != nil {
		// A RoundTripper owns the request body, so one it does not send is closed here.
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, notSentError{method: req.Method, path: path, first: first}
	}
	resp, sanitised, err := t.roundTrip(req)
	if err != nil || resp == nil || resp.Body == nil || resp.Body == http.NoBody {
		return resp, err
	}
	// Every reply, of any method and status, is checked; the error paths below already scrubbed what they kept.
	outcome := writeOutcome(req.Method, resp.StatusCode)
	if pieces := replyGuardPieces(req.Header); len(pieces) > 0 {
		g := newCredentialGuard(resp.Body, pieces)
		g.latch = t.latch
		g.fail = repeatedCredentialsError{method: req.Method, path: path, status: resp.StatusCode, outcome: outcome}
		resp.Body = g
	}
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		return resp, nil
	}
	return t.checkedWrite(resp, req.Method, path, outcome, sanitised)
}

// checkedWrite reads a write's whole reply and fails the request itself when it is refused or shorter than its Content-Length,
// since some clients check only a write's status; a sanitised reply was already held to the limit as it came off the wire
func (t *replyGuard) checkedWrite(resp *http.Response, method, path, outcome string, sanitised bool) (*http.Response, error) {
	limit := replyLimit(t.limit)
	if sanitised {
		limit = math.MaxInt64 - 1
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	_ = resp.Body.Close()
	switch {
	case err == nil && int64(len(data)) > limit:
		err = openobserve.ErrResponseTooLarge
	case err == nil && resp.ContentLength >= 0 && int64(len(data)) != resp.ContentLength:
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		// A 2xx reply cut short still says the server took the request, so the error keeps its status and guidance.
		if !errors.Is(err, errRepeatedCredentials) && resp.StatusCode/100 == 2 {
			err = cutReplyError{method: method, path: path, status: resp.StatusCode, outcome: outcome, err: err}
			// A parse-only query check changes nothing, so its cut reply is only no answer and must not stop the writes after it.
			if !isQueryCheck(method, path) {
				t.latch.set(err)
			}
		}
		return nil, err
	}
	resp.Body = io.NopCloser(bytes.NewReader(data))
	return resp, nil
}

// isQueryCheck reports a POST to OpenObserve's parse-only query checks, result_schema and parse_tree, which write nothing
func isQueryCheck(method, path string) bool {
	return method == http.MethodPost && strings.Contains(path, "/api/") &&
		(strings.HasSuffix(path, "/result_schema") || strings.HasSuffix(path, "/prometheus/api/v1/parse_tree"))
}

// writeOutcome is the guidance for a 2xx reply to a request other than GET or HEAD, which may have changed the server
func writeOutcome(method string, status int) string {
	switch {
	case method == http.MethodGet || method == http.MethodHead || status/100 != 2:
		return ""
	case status == http.StatusAccepted:
		return "the server accepted the request for later processing (HTTP 202), so check whether it took effect before sending it again"
	}
	return fmt.Sprintf("the server answered HTTP %d: %s", status, neutralWrite)
}

// replyLimit is the response limit the guard reads with: 0 or less is defaultReplyLimit, and it leaves room for the extra byte
// that tells a larger reply
func replyLimit(limit int64) int64 {
	if limit <= 0 {
		return defaultReplyLimit
	}
	return min(limit, math.MaxInt64-1)
}

// roundTrip sends req and sanitises the reply to a refused credential-bearing write, reporting whether it replaced the reply
func (t *replyGuard) roundTrip(req *http.Request) (*http.Response, bool, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	// Every request carries the account's credentials in its headers, and a server may repeat them in an error reply.
	auth := authSecrets(req.Header)
	if req.Method == http.MethodGet || req.Method == http.MethodHead {
		resp, err := base.RoundTrip(req)
		if err != nil || resp.StatusCode < http.StatusBadRequest {
			return resp, false, err
		}
		return withoutAuthSecrets(resp, auth, t.limit)
	}
	body, err := requestBody(req)
	if err != nil {
		return nil, false, err
	}
	resp, err := base.RoundTrip(req)
	if err != nil || resp.StatusCode < http.StatusBadRequest {
		return resp, false, err
	}
	r, ok := credentialWrite(req, body)
	if !ok {
		return withoutAuthSecrets(resp, auth, t.limit)
	}
	r.secrets = append(r.secrets, auth...)
	raw, cut, err := readErrorReply(resp, t.limit)
	if err != nil {
		return nil, false, err
	}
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
	return resp, true, nil
}

// authCredential is one credential of a request's headers; chosen marks a password or cookie value, which may be an ordinary word
type authCredential struct {
	text   string
	chosen bool
}

// repeatedCredentialsError is a reply the guard refused, named by request, with what the user can do about it
type repeatedCredentialsError struct {
	method string
	path   string
	status int
	// outcome is writeOutcome's guidance, empty for a read and for a reply that is no 2xx
	outcome string
}

func (e repeatedCredentialsError) Error() string {
	msg := fmt.Sprintf("%s (%s %s): an object in it holds the password or token o2 signs in with, so it is not shown; "+
		"sign in with another account or credential to read it", errRepeatedCredentials, e.method, e.path)
	if e.outcome != "" {
		msg += "; " + e.outcome
	}
	return msg
}

func (e repeatedCredentialsError) Is(target error) bool {
	return target == errRepeatedCredentials
}

// cutReplyError is a reply that ended before its body did or exceeded the response limit
type cutReplyError struct {
	method  string
	path    string
	status  int
	outcome string
	err     error
}

func (e cutReplyError) Error() string {
	what := "was cut short"
	if errors.Is(e.err, openobserve.ErrResponseTooLarge) {
		what = "was too large"
	}
	if e.outcome == "" {
		return fmt.Sprintf("the reply (HTTP %d) to %s %s %s (%v)", e.status, e.method, e.path, what, e.err)
	}
	return fmt.Sprintf("the reply to %s %s %s (%v); %s", e.method, e.path, what, e.err, e.outcome)
}

func (e cutReplyError) Unwrap() error {
	return e.err
}

// notSentError is a request the guard did not send because an earlier reply of the same command was refused or cut short
type notSentError struct {
	method string
	path   string
	first  error
}

func (e notSentError) Error() string {
	return fmt.Sprintf("%s %s was not sent: an earlier reply of this command was refused or cut short: %v", e.method, e.path, e.first)
}

func (e notSentError) Unwrap() error {
	return e.first
}

// latchedError is a command's own error with the refused or cut reply that also ended it
type latchedError struct {
	own   error
	first error
}

func (e latchedError) Error() string {
	return fmt.Sprintf("%v; %v", e.own, e.first)
}

func (e latchedError) Unwrap() []error {
	return []error{e.own, e.first}
}

// withLatched is the error a command ends with after the latch caught first: its own when that already holds first
func withLatched(own, first error) error {
	switch {
	case own == nil:
		return first
	case errors.Is(own, first):
		return keptError{own: own, first: first}
	case strings.Contains(own.Error(), first.Error()):
		return own
	}
	return latchedError{own: own, first: first}
}

// keptError is a command's own error that already holds the latched one
type keptError struct {
	own   error
	first error
}

// Error is the command's message with the client's "failed to send" wrapper of the latched reply replaced by it, as that reply arrived
func (e keptError) Error() string {
	text := e.own.Error()
	var transport *neturl.Error
	if !errors.As(e.own, &transport) {
		return text
	}
	replacement := e.first.Error()
	// A blocked request must still say it never reached the server, which the latched reply alone does not.
	if notSent := (notSentError{}); errors.As(e.own, &notSent) {
		replacement = notSent.Error()
	}
	for _, prefix := range []string{"failed to send request: ", "failed to execute request: ", ""} {
		if wrapped := prefix + transport.Error(); strings.Contains(text, wrapped) {
			return strings.Replace(text, wrapped, replacement, 1)
		}
	}
	return text
}

func (e keptError) Unwrap() error {
	return e.own
}

// refusalLatch keeps the first refused or cut reply of one command; a nil latch keeps nothing
type refusalLatch struct {
	mu  sync.Mutex
	err error
}

func (l *refusalLatch) set(err error) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err == nil {
		l.err = err
	}
}

func (l *refusalLatch) get() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.err
}

func (l *refusalLatch) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.err = nil
}

// guardPiece is one form of a credential; a whole one fails a reply only where neither neighbour is a letter or digit
type guardPiece struct {
	text  []byte
	whole bool
}

// credentialGuard passes a reply on while it holds none of the request's credentials, and fails every read once it does
type credentialGuard struct {
	body   io.ReadCloser
	pieces []guardPiece
	// hold is the longest piece: that many scanned bytes stay back, so a credential cut by a read is seen whole before any passes
	hold    int
	pending []byte
	chunk   []byte
	// back is the tail of what was passed on, so an escape such as \n or %0A before a piece reads as its boundary
	back []byte
	eof  bool
	err  error
	// fail is the error a refused reply returns from every read
	fail error
	// latch is told of a refusal, so the command stops sending
	latch *refusalLatch
}

func newCredentialGuard(body io.ReadCloser, pieces []guardPiece) *credentialGuard {
	g := &credentialGuard{body: body, pieces: pieces, fail: errRepeatedCredentials}
	for _, p := range pieces {
		g.hold = max(g.hold, len(p.text))
	}
	return g
}

func (g *credentialGuard) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	for {
		if g.err != nil {
			return 0, g.err
		}
		ready := len(g.pending) - g.hold
		if g.eof {
			ready = len(g.pending)
		}
		if ready > 0 {
			n := copy(p, g.pending[:ready])
			g.back = append(g.back, g.pending[max(0, n-escapeContext):n]...)
			g.back = g.back[max(0, len(g.back)-escapeContext):]
			g.pending = g.pending[n:]
			return n, nil
		}
		if g.eof {
			return 0, io.EOF
		}
		g.fill()
	}
}

func (g *credentialGuard) Close() error {
	return g.body.Close()
}

// fill reads the next chunk and scans everything held back, failing the reply at the first credential
func (g *credentialGuard) fill() {
	if g.chunk == nil {
		g.chunk = make([]byte, guardChunk)
	}
	n, err := g.body.Read(g.chunk)
	g.pending = append(g.pending, g.chunk[:n]...)
	switch {
	case errors.Is(err, io.EOF):
		g.eof = true
	case err != nil:
		g.err = err
	}
	if g.holdsCredential() {
		g.err, g.pending = g.fail, nil
		g.latch.set(g.fail)
	}
}

// holdsCredential is true when the held-back bytes contain a piece; a whole piece whose right neighbour is unread waits
func (g *credentialGuard) holdsCredential() bool {
	for _, p := range g.pieces {
		for from := 0; ; {
			i := bytes.Index(g.pending[from:], p.text)
			if i < 0 {
				break
			}
			at := from + i
			if !p.whole || g.wholeAt(at, len(p.text)) {
				return true
			}
			from = at + 1
		}
	}
	return false
}

// wholeAt is true when the n bytes at at have no letter or digit on either side, an escape before them counting as a boundary
func (g *credentialGuard) wholeAt(at, n int) bool {
	if !g.boundaryBefore(at) {
		return false
	}
	if end := at + n; end < len(g.pending) {
		return !guardWordByte(g.pending[end])
	}
	return g.eof
}

// boundaryBefore is true when the byte before at is no letter or digit, or ends a JSON escape or a %XX URL escape
func (g *credentialGuard) boundaryBefore(at int) bool {
	var ctx []byte
	if at >= escapeContext {
		ctx = g.pending[at-escapeContext : at]
	} else {
		ctx = append(append([]byte(nil), g.back...), g.pending[:at]...)
		ctx = ctx[max(0, len(ctx)-escapeContext):]
	}
	if len(ctx) == 0 || !guardWordByte(ctx[len(ctx)-1]) {
		return true
	}
	k := len(ctx)
	switch {
	// Any backslash counts, escaped or not, so a password after \\n in JSON nested inside a JSON string still fails the reply.
	case k >= 2 && ctx[k-2] == '\\' && strings.IndexByte("bfnrt", ctx[k-1]) >= 0:
		return true
	case k >= 6 && ctx[k-6] == '\\' && ctx[k-5] == 'u' && isHex(ctx[k-4:]):
		return true
	case k >= 3 && ctx[k-3] == '%' && isHex(ctx[k-2:]):
		return true
	}
	return false
}

// withoutAuthSecrets replaces the request's header credentials in an error reply, and has every later printed line scrubbed of them
func withoutAuthSecrets(resp *http.Response, auth []string, limit int64) (*http.Response, bool, error) {
	if resp.Body == nil {
		return resp, false, nil
	}
	if len(auth) == 0 {
		// No credentials to scrub, but errors must still be complete before the
		// caller sees their status (which might cause a retry). Keep the whole
		// original body rather than shortening an unsigned reply.
		limit = replyLimit(limit)
		data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
		_ = resp.Body.Close()
		if err := errorReplyFailure(resp, int64(len(data)), limit, err); err != nil {
			return nil, false, err
		}
		resp.Body = io.NopCloser(bytes.NewReader(data))
		return resp, false, nil
	}
	raw, cut, err := readErrorReply(resp, limit)
	if err != nil {
		return nil, false, err
	}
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
	return resp, true, nil
}

// readErrorReply reads an error reply to its end within limit (0 is defaultReplyLimit), keeping its first maxKeptReply bytes, and
// fails one cut short or too large before the sanitised reply replaces its body and length and would hide that
func readErrorReply(resp *http.Response, limit int64) ([]byte, bool, error) {
	limit = replyLimit(limit)
	var head bytes.Buffer
	n, err := io.Copy(&head, io.LimitReader(resp.Body, min(maxKeptReply, limit)+1))
	if err == nil && n > maxKeptReply && n <= limit {
		var rest int64
		rest, err = io.Copy(io.Discard, io.LimitReader(resp.Body, limit+1-n))
		n += rest
	}
	_ = resp.Body.Close()
	if err := errorReplyFailure(resp, n, limit, err); err != nil {
		return nil, false, err
	}
	raw := head.Bytes()
	return raw[:min(len(raw), maxKeptReply)], len(raw) > maxKeptReply, nil
}

// errorReplyFailure checks the complete wire length for signed and unsigned error replies.
func errorReplyFailure(resp *http.Response, n, limit int64, err error) error {
	switch {
	case err == nil && n > limit:
		err = openobserve.ErrResponseTooLarge
	case err == nil && resp.ContentLength >= 0 && n != resp.ContentLength && (resp.Request == nil || resp.Request.Method != http.MethodHead):
		// A HEAD reply never has a body, whatever length it declares.
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		method, path := "", ""
		if resp.Request != nil {
			method, path = resp.Request.Method, scrubSecrets(resp.Request.URL.Path, authSecrets(resp.Request.Header))
		}
		return cutReplyError{method: method, path: path, status: resp.StatusCode, err: err}
	}
	return nil
}

// authSecrets are the credentials of a request's authentication headers in every form a server may repeat: the header value,
// its token, and a Basic token's decoded user:password and password
func authSecrets(h http.Header) []string {
	var out []string
	for _, c := range authCredentials(h) {
		out = append(out, c.text)
	}
	return out
}

// authCredentials are authSecrets, each marked when a user chose it, so a short one may also be an ordinary word
func authCredentials(h http.Header) []authCredential {
	var out []authCredential
	for _, name := range []string{"Authorization", "Proxy-Authorization"} {
		for _, v := range h.Values(name) {
			out = append(out, authCredential{text: v})
			scheme, token, ok := strings.Cut(strings.TrimSpace(v), " ")
			if !ok {
				continue
			}
			token = strings.TrimSpace(token)
			out = append(out, authCredential{text: token})
			if !strings.EqualFold(scheme, "basic") {
				continue
			}
			if decoded, err := base64.StdEncoding.DecodeString(token); err == nil {
				out = append(out, authCredential{text: string(decoded)})
				if _, pass, ok := strings.Cut(string(decoded), ":"); ok {
					out = append(out, authCredential{text: pass, chosen: true})
				}
			}
		}
	}
	for _, v := range h.Values("Cookie") {
		out = append(out, authCredential{text: v})
		for _, part := range strings.Split(v, ";") {
			if _, value, ok := strings.Cut(part, "="); ok {
				out = append(out, authCredential{text: strings.TrimSpace(value), chosen: true})
			}
		}
	}
	var kept []authCredential
	for _, c := range out {
		if c.text != "" {
			kept = append(kept, c)
		}
	}
	return kept
}

// replyGuardPieces are the forms of the request's credentials a reply must not hold; a password or cookie value matches only as a
// whole word, and one of only letters or only digits shorter than 16 bytes only in its encoded forms
func replyGuardPieces(h http.Header) []guardPiece {
	whole := map[string]bool{}
	var order []string
	for _, c := range authCredentials(h) {
		for _, f := range secretForms(c.text) {
			if c.chosen && f == c.text && len(c.text) < minGuardedPlainWord && plainWord.MatchString(c.text) {
				continue
			}
			w := c.chosen || len(f) < shortPiece
			if prev, seen := whole[f]; !seen {
				order = append(order, f)
				whole[f] = w
			} else {
				whole[f] = prev && w
			}
		}
	}
	out := make([]guardPiece, 0, len(order))
	for _, f := range order {
		out = append(out, guardPiece{text: []byte(f), whole: whole[f]})
	}
	return out
}

// guardReplies installs the reply guard; the client's own HTTP client is copied, never shared
func guardReplies(client *openobserve.Client) {
	if client.HTTPClient == nil {
		return
	}
	copied := *client.HTTPClient
	copied.Transport = &replyGuard{base: copied.Transport, latch: &cliRefusal, limit: client.MaxResponseBytes}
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
	out := o2plan.SecretStrings(v, nil, nil)
	m, ok := v.(map[string]interface{})
	if !ok {
		return out
	}
	if strings.Contains(path, "/synthetics") {
		out = append(out, o2plan.SyntheticSecrets(m)...)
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
	return o2plan.RedactURLs(line)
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
	return i >= 0 && i < len(text) && isWordByte(text[i])
}

// guardWordByte is an ASCII letter or digit; the guard treats every other byte, multi-byte characters included, as a boundary
func guardWordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// isHex is true when every byte of b is a hexadecimal digit
func isHex(b []byte) bool {
	for _, c := range b {
		if strings.IndexByte("0123456789abcdefABCDEF", c) < 0 {
			return false
		}
	}
	return true
}

// isWordByte is a letter, digit or byte of a multi-byte character
func isWordByte(c byte) bool {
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
