package commands

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// neutralWriteHint is the guidance a refused or cut reply to a 2xx non-GET request carries
const neutralWriteHint = "if this request was a write it may have been applied, so check before sending it again"

// F1: a refused by-ID folder read never falls back to the name, so the alert is not created in another folder.
func TestSecurityRefusedFolderLookupSendsNoWrite(t *testing.T) {
	alert := writeFile(t, "alert.json", `{"name":"cpu","stream_name":"k8s"}`)
	for _, echo := range []bool{false, true} {
		fs, srv := newFakeServer(t)
		if echo {
			fs.routes["GET /api/v2/default/folders/alerts/f1"] = echoJSON(http.StatusOK)
		} else {
			fs.json("GET /api/v2/default/folders/alerts/f1", map[string]string{"folderId": "f1", "name": "Ops"})
		}
		fs.json("GET /api/v2/default/folders/alerts/name/f1", map[string]string{"folderId": "f2", "name": "f1"})
		fs.json("POST /api/v2/default/alerts", map[string]string{"id": "a1"})
		_, stderr, err := runCLI(t, srv.URL, "alert", "create", "-f", alert, "--folder", "f1")
		posts := fs.find("POST", "/api/v2/default/alerts")
		switch {
		case !echo && (err != nil || len(posts) != 1 || posts[0].Query != "folder=f1"):
			t.Fatalf("a clean folder read must create in f1: %v %s %+v", err, stderr, posts)
		case echo && (err == nil || !strings.Contains(stderr, guardPhrase) || len(posts) != 0 || strings.Contains(stderr, testPassword)):
			t.Fatalf("a refused folder read must stop the create: %v %s %+v", err, stderr, posts)
		}
	}
}

// F4: a refused SLO detail read fails the command instead of printing the listing's older definition.
func TestSecurityRefusedSLODetailIsNotReplacedByTheList(t *testing.T) {
	for _, echo := range []bool{false, true} {
		fs, srv := newFakeServer(t)
		fs.json("GET /api/default/slos", map[string]interface{}{"list": []interface{}{storedSLO}})
		detail := map[string]interface{}{}
		for k, v := range storedSLO {
			detail[k] = v
		}
		detail["target"], detail["definition_generation"] = 99.9, 2
		if echo {
			detail["description"] = testPassword
		}
		fs.json("GET /api/default/slos/S1", detail)
		stdout, stderr, err := runCLI(t, srv.URL, "slo", "get", "avail")
		switch {
		case !echo && (err != nil || !strings.Contains(stdout, "Target:      99.9%")):
			t.Fatalf("a clean detail read must print it: %v %s%s", err, stdout, stderr)
		case echo && (err == nil || ExitCode(err) == 0 || !strings.Contains(stderr, guardPhrase) || strings.Contains(stdout, "99.5")):
			t.Fatalf("a refused detail read must fail, not print the list: %v\n%s%s", err, stdout, stderr)
		}
	}
}

// A command that swallows a refused read still ends with the guard's error, and sends nothing after it.
func TestSecurityRefusalEndsTheCommandWhateverTheCaller(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["GET /api/default/echo"] = echoJSON(http.StatusOK)
	fs.json("POST /api/default/after", map[string]string{})
	swallow := &cobra.Command{Use: "zz-swallow", RunE: func(cmd *cobra.Command, _ []string) error {
		prof, err := loadProfile()
		if err != nil {
			return err
		}
		client := newClient(prof)
		ctx := context.Background()
		for _, r := range []struct{ method, path string }{{http.MethodGet, "/api/default/echo"}, {http.MethodPost, "/api/default/after"}} {
			req, _ := http.NewRequestWithContext(ctx, r.method, client.BaseURL+r.path, strings.NewReader("{}"))
			if resp, err := client.Do(ctx, req); err == nil {
				_, _ = io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
			}
		}
		return nil
	}}
	rootCmd.AddCommand(swallow)
	t.Cleanup(func() { rootCmd.RemoveCommand(swallow) })
	_, stderr, err := runCLI(t, srv.URL, "zz-swallow")
	if err == nil || ExitCode(err) == 0 || !strings.Contains(stderr, guardPhrase) || len(fs.find("POST", "/api/default/after")) != 0 {
		t.Fatalf("a swallowed refusal must end the command and block later requests: %v %s (POSTs %d)", err, stderr,
			len(fs.find("POST", "/api/default/after")))
	}
	if _, _, err := runCLI(t, srv.URL, "configure", "list"); err != nil {
		t.Fatalf("the refusal must not outlive its command: %v", err)
	}
}

// F2: a 2xx write reply cut short keeps its status and the neutral guidance, never "failed to send".
func TestSecurityCutWriteReplyKeepsItsStatus(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["POST /api/default/functions"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Length", "120")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"code":201,`))
	}
	fn := writeFile(t, "f.json", `{"name":"fn","function":".a = 1","params":"row","transType":0}`)
	_, stderr, err := runCLI(t, srv.URL, "function", "create", "-f", fn)
	if err == nil || !strings.Contains(stderr, "HTTP 201") || !strings.Contains(stderr, neutralWriteHint) || strings.Contains(stderr, "failed to send") {
		t.Fatalf("a cut 201 reply must keep its status and guidance: %v %s", err, stderr)
	}
}

// F3: a write to an object named like a check route still gets the guidance.
func TestSecurityWriteGuidanceDoesNotDependOnTheName(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["PUT /api/default/functions/test"] = echoJSON(http.StatusOK)
	fn := writeFile(t, "f.json", `{"name":"test","function":"."}`)
	_, stderr, err := runCLI(t, srv.URL, "function", "update", "-f", fn)
	if err == nil || !strings.Contains(stderr, guardPhrase) || !strings.Contains(stderr, "the server answered HTTP 200: "+neutralWriteHint) {
		t.Fatalf("a refused update of function test must carry the guidance: %v %s", err, stderr)
	}
}

// F6: strict decoding names the field the decoder refused, not an earlier valid one of the same name.
func TestSecurityUnknownFieldNamesTheRefusedOne(t *testing.T) {
	binding := writeFile(t, "binding.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: PrometheusRuleBinding\nmetadata:\n  name: b\n"+
		"spec:\n  name: "+yamlCanary+"\n  configRef: {name: c}\n")
	_, err := loadBindingSpec(binding)
	if err == nil || !strings.Contains(err.Error(), "line 6: unknown field spec.name") || strings.Contains(err.Error(), "metadata.name") ||
		strings.Contains(err.Error(), yamlCanary) {
		t.Fatalf("the unknown field must be spec.name on line 6: %v", err)
	}
}
