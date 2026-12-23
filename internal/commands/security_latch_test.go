package commands

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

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
