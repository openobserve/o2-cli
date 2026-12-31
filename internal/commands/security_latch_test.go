package commands

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// cutReply answers with status and a body shorter than the length it declares
func cutReply(status int) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Length", "120")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"code":200,`))
	}
}

// closeTracker is a request body that records being closed
type closeTracker struct {
	io.Reader
	closed bool
}

func (c *closeTracker) Close() error {
	c.closed = true
	return nil
}

// C3, F29: the latch keeps the command's own error, which names the progress it already made, with the latched reason.
func TestSecurityLatchKeepsTheCommandsOwnError(t *testing.T) {
	fs, srv := newFakeServer(t)
	streamRoutes(fs)
	created := false
	fs.routes["POST /api/default/streams/fresh"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		created = true
		_, _ = w.Write([]byte(`{"code":200,"message":"stream created"}`))
	}
	fs.routes["GET /api/default/streams/fresh/schema"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		if !created {
			http.Error(w, `{"code":404,"message":"stream not found"}`, http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"name":"fresh","stream_type":"logs","settings":{"data_retention":0}}`))
	}
	fs.routes["PUT /api/default/streams/fresh/settings"] = cutReply(http.StatusOK)
	file := writeFile(t, "settings.json", `{"data_retention": 3}`)
	_, stderr, err := runCLI(t, srv.URL, "stream", "create", "fresh", "-f", file)
	if err == nil || !strings.Contains(stderr, "created the stream, but setting") || !strings.Contains(stderr, "was cut short") ||
		!strings.Contains(stderr, "the server answered HTTP 200") {
		t.Fatalf("the confirmed creation and the cut reply must both be named: %v %s", err, stderr)
	}

	fs, srv = newFakeServer(t)
	fs.json("GET /api/default/slos", map[string]interface{}{"list": []interface{}{storedSLO}})
	fs.routes["GET /api/default/slos/S1"] = echoJSON(http.StatusOK)
	if _, stderr, err := runCLI(t, srv.URL, "slo", "get", "avail"); err == nil || !strings.Contains(stderr, "Failed to read SLO 'avail'") ||
		!strings.Contains(stderr, guardPhrase) {
		t.Fatalf("the command's own wrapper of the refusal must be kept: %v %s", err, stderr)
	}

	fs, srv = newFakeServer(t)
	fs.routes["GET /api/default/echo"] = echoJSON(http.StatusOK)
	own := &cobra.Command{Use: "zz-own", RunE: func(*cobra.Command, []string) error {
		prof, err := loadProfile()
		if err != nil {
			return err
		}
		client := newClient(prof)
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, client.BaseURL+"/api/default/echo", nil)
		if resp, err := client.Do(context.Background(), req); err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		return errors.New("the second step found nothing to do")
	}}
	rootCmd.AddCommand(own)
	t.Cleanup(func() { rootCmd.RemoveCommand(own) })
	if _, stderr, err := runCLI(t, srv.URL, "zz-own"); err == nil || !strings.Contains(stderr, "the second step found nothing to do") ||
		!strings.Contains(stderr, guardPhrase) {
		t.Fatalf("an unrelated error of the command must be kept next to the refusal: %v %s", err, stderr)
	}
}

// C6, F31, F32: a request the latch blocks has its body closed, and the error says the earlier reply was refused or cut short.
func TestSecurityBlockedRequestClosesItsBody(t *testing.T) {
	latch := &refusalLatch{}
	latch.set(cutReplyError{method: http.MethodPost, path: "/api/default/functions", status: http.StatusCreated,
		outcome: writeOutcome(http.MethodPost, http.StatusCreated), err: io.ErrUnexpectedEOF})
	body := &closeTracker{Reader: strings.NewReader(`{"name":"next"}`)}
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1:1/api/default/functions", body)
	_, err := (&replyGuard{latch: latch}).RoundTrip(req)
	if err == nil || !body.closed || !strings.Contains(err.Error(), "was not sent: an earlier reply of this command was refused or cut short") {
		t.Fatalf("a blocked request must close its body and name both causes: closed %t, %v", body.closed, err)
	}
}

// C4: an organization list the server fails with HTTP 500 stops the documents for that organization; the others continue.
func TestSecurityOrgListFailureStopsThatOrganization(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["GET /api/organizations"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		http.Error(w, `{"code":500,"message":"temporary failure"}`, http.StatusInternalServerError)
	}
	for _, org := range []string{"default", "Sales"} {
		fs.json("GET /api/"+org+"/functions", map[string]interface{}{"list": []interface{}{}})
		fs.json("POST /api/"+org+"/functions", map[string]string{})
	}
	manifest := writeFile(t, "two.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: first}\n"+
		"spec: {name: first, org: Sales, function: \".a = 1\", params: row}\n---\n"+
		"apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: second}\nspec: {name: second, function: \".a = 1\", params: row}\n")
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", manifest, "--crd")
	if err == nil || !strings.Contains(stderr, "failed to list organizations") || len(fs.find("POST", "/api/Sales/functions")) != 0 ||
		len(fs.find("POST", "/api/default/functions")) != 1 {
		t.Fatalf("the Sales document must stop and the default one go on: %v %s (Sales %d, default %d)", err, stderr,
			len(fs.find("POST", "/api/Sales/functions")), len(fs.find("POST", "/api/default/functions")))
	}
	fn := writeFile(t, "f.json", `{"name":"fn","function":".a = 1","params":"row","transType":0}`)
	if _, stderr, err := runCLI(t, srv.URL, "function", "create", "-f", fn, "--org", "Sales"); err == nil ||
		!strings.Contains(stderr, "failed to list organizations") || len(fs.find("POST", "/api/Sales/functions")) != 0 {
		t.Fatalf("a single-organization command must stop: %v %s", err, stderr)
	}
}

// C7: a config file's YAML error names the file, document 1 and the line.
func TestSecurityConfigErrorNamesTheDocument(t *testing.T) {
	cfg := seedConfig(t, "profiles:\n  default:\n    tls_verify: !!int "+yamlCanary+"\n")
	_, stderr, err := runCLI(t, "", "--config", cfg, "configure", "list")
	if err == nil || !strings.Contains(stderr, "config.yaml: document 1, line 3") || strings.Contains(stderr, yamlCanary) {
		t.Fatalf("the config error must name file, document and line: %v %s", err, stderr)
	}
}

// #27: a silent outcome such as diff's "differences found" never hides a refused reply; the command's error exit code and line win.
func TestSecurityRefusalOverridesASilentOutcome(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["GET /api/default/echo"] = echoJSON(http.StatusOK)
	silent := &cobra.Command{Use: "zz-silent", Annotations: map[string]string{errorExitCodeAnnotation: "2"}, RunE: func(*cobra.Command, []string) error {
		prof, err := loadProfile()
		if err != nil {
			return err
		}
		client := newClient(prof)
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, client.BaseURL+"/api/default/echo", nil)
		if resp, err := client.Do(context.Background(), req); err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
		}
		return &exitError{code: 1, err: errors.New("the files differ from the server"), silent: true}
	}}
	rootCmd.AddCommand(silent)
	t.Cleanup(func() { rootCmd.RemoveCommand(silent) })
	_, stderr, err := runCLI(t, srv.URL, "zz-silent")
	if ExitCode(err) != 2 || !strings.Contains(stderr, guardPhrase) {
		t.Fatalf("a refused reply must end the command with its error code and line: exit %d, %s", ExitCode(err), stderr)
	}
}

// #27: every write's reply is read whole against its Content-Length, with or without credentials and past 16 MiB.
func TestSecurityEveryCutWriteReplyFails(t *testing.T) {
	big := strings.Repeat("x", 16<<20+10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := `{"code":200,`
		if r.URL.Path == "/big" {
			body = big
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(body)+100))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	for _, c := range []struct {
		path string
		auth bool
	}{{"/small", false}, {"/big", false}, {"/big", true}} {
		latch := &refusalLatch{}
		req, _ := http.NewRequest(http.MethodPost, srv.URL+c.path, strings.NewReader(`{}`))
		if c.auth {
			req.SetBasicAuth("root@example.com", testPassword)
		}
		resp, err := (&replyGuard{latch: latch}).RoundTrip(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		var cut cutReplyError
		if !errors.As(err, &cut) || cut.status != http.StatusOK || latch.get() == nil || !strings.Contains(err.Error(), neutralWriteHint) {
			t.Errorf("%s (credentials %t): a cut 2xx write reply must fail and latch: %v", c.path, c.auth, err)
		}
	}
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(big)) }))
	t.Cleanup(srv2.Close)
	req, _ := http.NewRequest(http.MethodPut, srv2.URL, strings.NewReader(`{}`))
	resp, err := (&replyGuard{latch: &refusalLatch{}}).RoundTrip(req)
	if err != nil {
		t.Fatalf("a whole reply must pass: %v", err)
	}
	data, _ := io.ReadAll(resp.Body)
	if len(data) != len(big) {
		t.Fatalf("a whole reply must reach the client whole: %d bytes of %d", len(data), len(big))
	}
}

// #27: a request the latch blocked keeps "was not sent" when the command's error already holds the latched reply.
func TestSecurityKeptErrorSaysTheRequestWasNotSent(t *testing.T) {
	first := cutReplyError{method: http.MethodPost, path: "/api/default/a", status: http.StatusOK,
		outcome: writeOutcome(http.MethodPost, http.StatusOK), err: io.ErrUnexpectedEOF}
	blocked := &url.Error{Op: "Post", URL: "http://127.0.0.1:1/api/default/b", Err: notSentError{method: http.MethodPost, path: "/api/default/b", first: first}}
	own := fmt.Errorf("failed to update b: failed to send request: %w", blocked)
	msg := withLatched(own, first).Error()
	if !strings.Contains(msg, "POST /api/default/b was not sent") || !strings.Contains(msg, "the reply to POST /api/default/a was cut short") ||
		!strings.HasPrefix(msg, "failed to update b: ") {
		t.Fatalf("the blocked request's wording must be kept: %s", msg)
	}
}

// fixedReply is a transport answering every request with status and body, declaring length; it counts the bytes the caller read
type fixedReply struct {
	status int
	body   string
	length int64
	read   *int64
	// calls, when set, counts the requests
	calls *int
}

func (f fixedReply) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		_ = req.Body.Close()
	}
	if f.calls != nil {
		*f.calls++
	}
	return &http.Response{StatusCode: f.status, Header: http.Header{}, ContentLength: f.length, Request: req,
		Body: io.NopCloser(countedReader{r: strings.NewReader(f.body), n: f.read})}, nil
}

// countedReader adds the bytes read from r to n
type countedReader struct {
	r io.Reader
	n *int64
}

func (c countedReader) Read(p []byte) (int, error) {
	k, err := c.r.Read(p)
	if c.n != nil {
		*c.n += int64(k)
	}
	return k, err
}

// R17: the guard itself fails a write reply that ends at a plain EOF before its Content-Length, which no transport flagged.
func TestSecurityGuardComparesTheWriteReplyWithItsContentLength(t *testing.T) {
	latch := &refusalLatch{}
	g := &replyGuard{base: fixedReply{status: http.StatusOK, body: `{"code":200,`, length: 120}, latch: latch}
	req, _ := http.NewRequest(http.MethodPost, "http://o2.test/api/default/x", strings.NewReader(`{}`))
	_, err := g.RoundTrip(req)
	var cut cutReplyError
	if !errors.As(err, &cut) || latch.get() == nil {
		t.Fatalf("a reply shorter than its Content-Length must fail and latch: %v", err)
	}
}

// R08: the guard reads a write's reply no further than the client's response limit, and the write fails as too large.
func TestSecurityWriteReplyStopsAtTheResponseLimit(t *testing.T) {
	cliRefusal.reset()
	t.Cleanup(cliRefusal.reset)
	var read int64
	client := openobserve.NewClient("http://o2.test", "", "", "", true)
	client.Log = logr.Discard()
	client.MaxResponseBytes = 1 << 20
	client.HTTPClient = &http.Client{Transport: fixedReply{status: http.StatusOK, body: strings.Repeat("x", 24<<20), length: -1, read: &read}}
	guardReplies(client)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, client.BaseURL+"/api/default/x", strings.NewReader(`{}`))
	resp, err := client.Do(context.Background(), req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, openobserve.ErrResponseTooLarge) || read > client.MaxResponseBytes+guardChunk {
		t.Fatalf("an oversized write reply must fail at the limit: read %d of the limit %d, %v", read, client.MaxResponseBytes, err)
	}
}

// R09: an error reply cut short fails the request, before sanitising could hide the cut; nothing is retried on it.
func TestSecurityCutErrorReplyFailsTheRequest(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusTooManyRequests} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			g := &replyGuard{base: fixedReply{status: status, body: `{"code":429,"message":"rate_limit_exceeded"`, length: 120}, latch: &refusalLatch{}}
			body := `{"name":"hook","headers":{"Authorization":"Bearer s3cr3t"}}`
			req, _ := http.NewRequest(method, "http://o2.test/api/default/alerts/destinations", strings.NewReader(body))
			req.SetBasicAuth("root@example.com", testPassword)
			resp, err := g.RoundTrip(req)
			if resp != nil {
				_ = resp.Body.Close()
			}
			if err == nil || !strings.Contains(err.Error(), "cut short") {
				t.Errorf("%s with HTTP %d: a cut error reply must fail the request: %v", method, status, err)
			}
		}
	}
}

// R09 (round 5): an error reply cut short past the part kept for sanitising still fails the request, so a cut 429 is never retried.
func TestSecurityLongCutErrorReplyFailsTheRequest(t *testing.T) {
	body := `{"code":429,"message":"rate_limit_exceeded"` + strings.Repeat(" ", 2<<20)
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		g := &replyGuard{base: fixedReply{status: http.StatusTooManyRequests, body: body, length: int64(len(body)) + 100}, latch: &refusalLatch{}}
		req, _ := http.NewRequest(method, "http://o2.test/api/default/alerts/destinations", strings.NewReader(`{"name":"hook","headers":{"Authorization":"Bearer s3cr3t"}}`))
		req.SetBasicAuth("root@example.com", testPassword)
		resp, err := g.RoundTrip(req)
		if resp != nil {
			_ = resp.Body.Close()
		}
		var cut cutReplyError
		if !errors.As(err, &cut) || !strings.Contains(err.Error(), "cut short") {
			t.Errorf("%s: a long cut error reply must fail the request: %v", method, err)
		}
	}
}

// R10 (round 5): an error reply over the client's response limit fails before it is sanitised, and the request is not retried.
func TestSecurityErrorReplyStopsAtTheResponseLimit(t *testing.T) {
	cliRefusal.reset()
	t.Cleanup(cliRefusal.reset)
	calls := 0
	body := `{"code":429,"message":"rate_limit_exceeded","pad":"` + strings.Repeat("x", 64000) + `"}`
	client := openobserve.NewClient("http://o2.test", "root@example.com", testPassword, "", true)
	client.Log = logr.Discard()
	client.MaxResponseBytes = 2048
	client.HTTPClient = &http.Client{Transport: fixedReply{status: http.StatusTooManyRequests, body: body, length: int64(len(body)), calls: &calls}}
	guardReplies(client)
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, client.BaseURL+"/api/default/alerts/destinations",
		strings.NewReader(`{"name":"hook","headers":{"Authorization":"Bearer s3cr3t"}}`))
	resp, err := client.Do(context.Background(), req)
	if resp != nil {
		_ = resp.Body.Close()
	}
	if !errors.Is(err, openobserve.ErrResponseTooLarge) || calls != 1 {
		t.Fatalf("an error reply over the limit must fail once, unretried: %d requests, %v", calls, err)
	}
}

// R04 (round 6): an error reply is read no further than a response limit smaller than the part kept for sanitising.
func TestSecurityErrorReplyReadStopsAtASmallLimit(t *testing.T) {
	var read int64
	g := &replyGuard{base: fixedReply{status: http.StatusTooManyRequests, body: strings.Repeat("x", 64000), length: -1, read: &read}, latch: &refusalLatch{}, limit: 2048}
	req, _ := http.NewRequest(http.MethodGet, "http://o2.test/x", nil)
	req.SetBasicAuth("root@example.com", testPassword)
	_, err := g.RoundTrip(req)
	if !errors.Is(err, openobserve.ErrResponseTooLarge) || read > 2049 {
		t.Fatalf("read %d bytes against a 2048-byte limit: %v", read, err)
	}
}

// R06 (round 6): the largest response limit the client accepts still passes whole replies, with and without a length.
func TestSecurityLargestResponseLimitKeepsWholeReplies(t *testing.T) {
	for _, length := range []int64{-1, 2} {
		g := &replyGuard{base: fixedReply{status: http.StatusOK, body: "ok", length: length}, latch: &refusalLatch{}, limit: math.MaxInt64}
		req, _ := http.NewRequest(http.MethodPost, "http://o2.test/x", strings.NewReader(`{}`))
		resp, err := g.RoundTrip(req)
		if err != nil {
			t.Fatalf("length %d: %v", length, err)
		}
		data, _ := io.ReadAll(resp.Body)
		if string(data) != "ok" {
			t.Fatalf("length %d: body %q", length, data)
		}
	}
	g := &replyGuard{base: fixedReply{status: http.StatusBadRequest, body: `{"code":400}`, length: 12}, latch: &refusalLatch{}, limit: math.MaxInt64}
	req, _ := http.NewRequest(http.MethodGet, "http://o2.test/x", nil)
	req.SetBasicAuth("root@example.com", testPassword)
	if resp, err := g.RoundTrip(req); err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("a whole error reply must pass: %v", err)
	}
}

// R07 (round 6): a sanitised error reply longer than the wire one is not held against the response limit; the status stays.
func TestSecuritySanitisedErrorReplyKeepsItsStatus(t *testing.T) {
	body := `{"code":429,"message":"rate_limit_exceeded"}`
	g := &replyGuard{base: fixedReply{status: http.StatusTooManyRequests, body: body, length: int64(len(body))}, latch: &refusalLatch{}, limit: 100}
	req, _ := http.NewRequest(http.MethodPost, "http://o2.test/api/default/alerts/destinations", strings.NewReader(`{"name":"hook","headers":{"Authorization":"Bearer s3cr3t"}}`))
	req.SetBasicAuth("root@example.com", testPassword)
	resp, err := g.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("a whole 44-byte error reply under a 100-byte limit must reach the client: %v", err)
	}
}

// R12 (round 6): a HEAD error reply has no body whatever its Content-Length, so it is not cut short.
func TestSecurityHeadErrorReplyIsWhole(t *testing.T) {
	g := &replyGuard{base: fixedReply{status: http.StatusNotFound, body: "", length: 98}, latch: &refusalLatch{}}
	req, _ := http.NewRequest(http.MethodHead, "http://o2.test/x", nil)
	req.SetBasicAuth("root@example.com", testPassword)
	if resp, err := g.RoundTrip(req); err != nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a bodyless HEAD 404 must pass: %v", err)
	}
}

// Unsigned error replies must still be complete; a synthetic transport may return plain EOF.
func TestSecurityUnsignedCutErrorReplyFailsTheRequest(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		for _, status := range []int{http.StatusBadRequest, http.StatusTooManyRequests} {
			req, _ := http.NewRequest(method, "http://o2.test/api/default/x", nil)
			g := &replyGuard{base: fixedReply{status: status, body: `{"code":400`, length: 120}}
			resp, err := g.RoundTrip(req)
			if resp != nil {
				_ = resp.Body.Close()
			}
			var cut cutReplyError
			if !errors.As(err, &cut) || !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("%s HTTP %d: expected cut reply error, got %v", method, status, err)
			}
		}
	}
}

// A complete unsigned error is returned intact (even beyond the sanitiser's retained prefix),
// and HEAD legitimately declares a length without returning that body.
func TestSecurityUnsignedCompleteErrorReplyIsUnchanged(t *testing.T) {
	body := strings.Repeat("x", maxKeptReply+10)
	for _, tc := range []struct {
		method, body string
		length       int64
	}{
		{http.MethodGet, body, int64(len(body))},
		{http.MethodPost, body, int64(len(body))},
		{http.MethodHead, "", 120},
	} {
		g := &replyGuard{base: fixedReply{status: http.StatusBadRequest, body: tc.body, length: tc.length}}
		req, _ := http.NewRequest(tc.method, "http://o2.test/api/default/x", nil)
		resp, err := g.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || string(got) != tc.body || resp.ContentLength != tc.length || resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: complete reply changed: status %d, length %d, read %d, error %v", tc.method, resp.StatusCode, resp.ContentLength, len(got), err)
		}
	}
}
