package commands

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// guardPhrase is the start of every error the reply guard returns
const guardPhrase = "the server reply repeated the request's credentials"

// answeredWriteHint is the guidance a refused HTTP 200 reply to a request other than GET or HEAD carries
const answeredWriteHint = "the server answered HTTP 200: " + neutralWrite

// acceptedWriteHint is the guidance a refused HTTP 202 reply carries
const acceptedWriteHint = "the server accepted the request for later processing (HTTP 202)"

// echoJSON answers with status and a JSON body whose message repeats the password the request signed in with
func echoJSON(status int) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprintf(w, `{"code":%d,"message":"stored for %s"}`, status, testPassword)
	}
}

// R1: a refused organization listing never falls back to the literal name, so nothing is written to another organization.
func TestSecurityRefusedOrgListSendsNoWrite(t *testing.T) {
	fn := writeFile(t, "f.json", `{"name":"fn","function":".a = 1","params":"row","transType":0}`)
	manifest := writeFile(t, "f.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: fn}\n"+
		"spec: {name: fn, function: \".a = 1\", params: row}\n")
	for _, echo := range []bool{false, true} {
		for _, args := range [][]string{{"function", "create", "-f", fn, "--org", "Sales"}, {"apply", "-f", manifest, "--crd", "--org", "Sales"}} {
			// A fresh server per command, so each one's writes are counted alone.
			fs, srv := newFakeServer(t)
			fs.routes["GET /api/organizations"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
				note := "plain"
				if echo {
					note = testPassword
				}
				_, _ = fmt.Fprintf(w, `{"data":[{"identifier":"real123","name":"Sales","note":%q},{"identifier":"Sales","name":"Other"}]}`, note)
			}
			for _, org := range []string{"real123", "Sales"} {
				fs.json("POST /api/"+org+"/functions", map[string]string{})
				fs.json("GET /api/"+org+"/functions", map[string]interface{}{"list": []interface{}{}})
			}
			_, stderr, err := runCLI(t, srv.URL, args...)
			wrong := len(fs.find("POST", "/api/Sales/functions"))
			right := len(fs.find("POST", "/api/real123/functions"))
			switch {
			case !echo && (err != nil || right != 1 || wrong != 0):
				t.Fatalf("%v with a clean listing must write once to real123: %v %s (real123 %d, Sales %d)", args, err, stderr, right, wrong)
			case echo && (err == nil || !strings.Contains(stderr, guardPhrase) || right != 0 || wrong != 0):
				t.Fatalf("%v after a refused listing must fail and write nothing: %v %s (real123 %d, Sales %d)", args, err, stderr, right, wrong)
			case echo && strings.Contains(stderr, testPassword):
				t.Fatalf("%v printed the password: %s", args, stderr)
			}
		}
	}
}

// R2: a create whose reply the guard refuses fails, though the client only checks the status of that reply.
func TestSecurityRefusedCreateReplyFailsTheCommand(t *testing.T) {
	fn := writeFile(t, "f.json", `{"name":"fn","function":".a = 1","params":"row","transType":0}`)
	dest := writeFile(t, "d.json", `{"name":"hook","type":"http","url":"https://example.com/hook","method":"post","template":"tpl"}`)
	for route, args := range map[string][]string{
		"POST /api/default/functions":           {"function", "create", "-f", fn},
		"POST /api/default/alerts/destinations": {"destination", "create", "-f", dest},
	} {
		fs, srv := newFakeServer(t)
		fs.routes[route] = echoJSON(http.StatusOK)
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, guardPhrase) || strings.Contains(stdout+stderr, "created successfully") ||
			!strings.Contains(stderr, answeredWriteHint) || strings.Contains(stdout+stderr, testPassword) {
			t.Fatalf("%v: a refused create reply must fail the command: %v\n%s%s", args, err, stdout, stderr)
		}
	}
}

// R3: every 2xx reply to a request other than GET or HEAD gets the neutral guidance, a 202 its own, whatever the route.
func TestSecurityWriteGuidanceIsNeutral(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	fs.routes["POST /api/default/fleet/configs/validate"] = echoJSON(http.StatusOK)
	collector := writeFile(t, "c.yaml", "receivers: {}\n")
	_, stderr, err := runCLI(t, srv.URL, "fleet", "config", "create", "c2", "-f", collector, "--yes")
	if err == nil || !strings.Contains(stderr, guardPhrase) || !strings.Contains(stderr, answeredWriteHint) ||
		len(fs.find("POST", "/api/default/fleet/configs")) != 0 {
		t.Fatalf("a refused validation reply must stop the create, with the neutral guidance: %v %s", err, stderr)
	}

	fs, srv = newFakeServer(t)
	fs.json("GET /api/v2/default/folders/alerts/name/Ops", map[string]string{"folderId": "f9", "name": "Ops"})
	fs.routes["POST /api/v2/default/alerts"] = echoJSON(http.StatusAccepted)
	alert := writeFile(t, "alert.json", `{"name":"cpu","stream_name":"k8s"}`)
	_, stderr, err = runCLI(t, srv.URL, "alert", "create", "-f", alert, "--folder", "Ops")
	if err == nil || !strings.Contains(stderr, guardPhrase) || !strings.Contains(stderr, acceptedWriteHint) || strings.Contains(stderr, neutralWrite) {
		t.Fatalf("a refused 202 reply must say the request was accepted for later, nothing more: %v %s", err, stderr)
	}
}

// R4: a YAML error keeps its location: file, document and line, from the node when the decoder gives none.
func TestSecurityYAMLErrorsKeepTheirLocation(t *testing.T) {
	manifest := writeFile(t, "manifest.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nmetadata: {name: f}\nspec:\n"+
		"  function: !!int "+yamlCanary+"\n")
	_, err := loadManifests([]string{manifest}, true)
	if err == nil || !strings.Contains(err.Error(), "document 1") || !strings.Contains(err.Error(), "line 5") ||
		strings.Contains(err.Error(), yamlCanary) {
		t.Fatalf("a tag mismatch must name its line: %v", err)
	}

	binding := writeFile(t, "binding.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: PrometheusRuleBinding\nmetadata: {name: b}\n"+
		"spec:\n  configRef: {name: c}\n  foldre: "+yamlCanary+"\n")
	if _, err := loadBindingSpec(binding); err == nil || !strings.Contains(err.Error(), "unknown field spec.foldre") ||
		!strings.Contains(err.Error(), "line 6") || !strings.Contains(err.Error(), "binding.yaml") || strings.Contains(err.Error(), yamlCanary) {
		t.Fatalf("strict decoding must name the unknown field: %v", err)
	}

	broken := writeFile(t, "broken.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: Function\nspec: [unclosed\n")
	if _, err := parseFunctionFile(broken); err == nil || !strings.Contains(err.Error(), "broken.yaml: document 1, line") {
		t.Fatalf("a parse error must name the file and document: %v", err)
	}
	dup := writeFile(t, "dup.yaml", "spec:\n  configRef: {name: c}\n  org: a\n  org: b\n")
	if _, err := loadBindingSpec(dup); err == nil || !strings.Contains(err.Error(), "a key appears twice") || !strings.Contains(err.Error(), "line 4") {
		t.Fatalf("a duplicate key must be named as one: %v", err)
	}
}

// R6: the escaped-slash form of a credential holding a slash is refused; the fixture really differs from the plain form.
func TestSecurityEscapedSlashFormIsRefused(t *testing.T) {
	const password = "pa/ss-w0rd-77"
	escaped := strings.ReplaceAll(password, "/", `\/`)
	if escaped == password {
		t.Fatal("the escaped fixture must differ from the plain one")
	}
	header := http.Header{}
	header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("u@example.com:"+password)))
	for _, reply := range []string{`{"note":"` + escaped + `"}`, `{"note":"u@example.com:` + escaped + `"}`} {
		body, err := io.ReadAll(newCredentialGuard(io.NopCloser(strings.NewReader(reply)), replyGuardPieces(header)))
		if !errors.Is(err, errRepeatedCredentials) || strings.Contains(string(body), "w0rd") {
			t.Fatalf("%q was handed on: %v %q", reply, err, body)
		}
	}
}
