package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
)

const applyManifest = `apiVersion: openobserve.ai/v1alpha1
kind: Function
metadata:
  name: f-changed
spec:
  configRef:
    name: c
  name: f_changed
  function: ".b = 2"
  params: row
---
apiVersion: openobserve.ai/v1alpha1
kind: Config
metadata:
  name: c
spec: {}
---
apiVersion: openobserve.ai/v1alpha1
kind: Function
metadata:
  name: f-same
spec:
  configRef:
    name: c
  name: f_same
  function: |
    .a = 1
  params: row
---
apiVersion: openobserve.ai/v1alpha1
kind: AlertTemplate
metadata:
  name: t-new
spec:
  configRef:
    name: c
  name: t_new
  type: http
  body: "{}"
  isDefault: false
`

// applyRoutes serves two stored functions and no templates
func applyRoutes(fs *fakeServer) {
	fs.json("GET /api/default/functions", map[string]interface{}{"list": []map[string]interface{}{
		{"name": "f_same", "function": ".a = 1", "params": "row", "numArgs": 0, "transType": 0},
		{"name": "f_changed", "function": ".b = 1", "params": "row", "numArgs": 0, "transType": 0},
	}})
	fs.json("GET /api/default/alerts/templates", []interface{}{})
	fs.json("POST /api/default/alerts/templates", map[string]string{})
	fs.json("PUT /api/default/functions/f_changed", map[string]string{})
}

func TestApplyCreatesUpdatesAndLeavesUnchangedObjectsAlone(t *testing.T) {
	fs, srv := newFakeServer(t)
	applyRoutes(fs)
	file := writeFile(t, "all.yaml", applyManifest)
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	want := "created template/t_new\nupdated function/f_changed (1 field)\nunchanged function/f_same\n"
	if stdout != want {
		t.Fatalf("want templates first, then functions in file order:\n%s\ngot:\n%s", want, stdout)
	}
	if !strings.Contains(stderr, `skipping apiVersion "openobserve.ai/v1alpha1", kind "Config"`) {
		t.Fatalf("a Config document must be skipped with a warning: %s", stderr)
	}
	if n := len(fs.find("PUT", "/api/default/functions/f_changed")); n != 1 {
		t.Fatalf("want one function update, got %d", n)
	}
	if n := len(fs.find("PUT", "/api/default/functions/f_same")); n != 0 {
		t.Fatal("an unchanged function was written")
	}
	if n := len(fs.find("POST", "/api/default/alerts/templates")); n != 1 {
		t.Fatalf("want one template create, got %d", n)
	}
}

func TestApplyDryRunChangesNothing(t *testing.T) {
	fs, srv := newFakeServer(t)
	applyRoutes(fs)
	file := writeFile(t, "all.yaml", applyManifest)
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--dry-run")
	if err != nil {
		t.Fatalf("apply --dry-run: %v (%s)", err, stderr)
	}
	for _, line := range []string{"would create template/t_new", "would update function/f_changed", `  ~ spec.function: server ".b = 1", file ".b = 2"`, "unchanged function/f_same"} {
		if !strings.Contains(stdout, line+"\n") {
			t.Fatalf("missing %q in:\n%s", line, stdout)
		}
	}
	if m := fs.methods(); m["POST"]+m["PUT"]+m["DELETE"]+m["PATCH"] != 0 {
		t.Fatalf("a dry run wrote to the server: %v", m)
	}
}

func TestDiffExitCodes(t *testing.T) {
	fs, srv := newFakeServer(t)
	applyRoutes(fs)
	same := writeFile(t, "same.yaml", strings.SplitN(applyManifest, "---\n", 4)[2])
	stdout, _, err := runCLI(t, srv.URL, "diff", "-f", same, "--crd")
	if ExitCode(err) != 0 || stdout != "function/f_same: no differences\n" {
		t.Fatalf("equal: exit %d, %q", ExitCode(err), stdout)
	}
	all := writeFile(t, "all.yaml", applyManifest)
	stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", all, "--crd")
	if ExitCode(err) != 1 || !strings.Contains(stdout, "template/t_new: not on the server") ||
		!strings.Contains(stdout, "function/f_changed: 1 difference") || strings.Contains(stderr, "Error") {
		t.Fatalf("different: exit %d\n%s\n%s", ExitCode(err), stdout, stderr)
	}
	if _, _, err := runCLI(t, srv.URL, "diff", "-f", filepath.Join(t.TempDir(), "missing.yaml"), "--crd"); ExitCode(err) != 2 {
		t.Fatalf("a missing file: exit %d, want 2", ExitCode(err))
	}
	if _, _, err := runCLI(t, srv.URL, "diff", "--no-such-flag"); ExitCode(err) != 2 {
		t.Fatalf("a usage error: exit %d, want 2", ExitCode(err))
	}
	fs.routes["GET /api/default/functions"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
	}
	if _, _, err := runCLI(t, srv.URL, "diff", "-f", same, "--crd"); ExitCode(err) != 2 {
		t.Fatalf("a server error: exit %d, want 2", ExitCode(err))
	}
	if ExitCode(nil) != 0 {
		t.Fatal("no error is exit 0")
	}
}

func TestApplyAlertKeepsUnsetSettingsAndUpdatesInPlace(t *testing.T) {
	fs, srv := newFakeServer(t)
	exportRoutes(fs)
	fs.json("PUT /api/v2/default/alerts/a1", map[string]string{})
	stdout, stderr, err := runCLI(t, srv.URL, "alert", "get", "cpu", "-o", "crd")
	if err != nil {
		t.Fatalf("export: %v (%s)", err, stderr)
	}
	if !strings.Contains(stdout, "  runbookUrl: https://example.com/rb\n") || !strings.Contains(stdout, "  tags:\n    - prod\n") {
		t.Fatalf("export lacks the runbook or tags:\n%s", stdout)
	}
	// A file that leaves the runbook and tags out keeps them, so it still matches the server.
	trimmed := strings.Replace(strings.Replace(stdout, "  runbookUrl: https://example.com/rb\n", "", 1), "  tags:\n    - prod\n", "", 1)
	file := writeFile(t, "alert.yaml", trimmed)
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil || out != "unchanged alert/cpu\n" {
		t.Fatalf("apply of the export: %v %q (%s)", err, out, stderr)
	}
	file = writeFile(t, "alert2.yaml", strings.Replace(trimmed, "threshold: 3", "threshold: 9", 1))
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil || out != "updated alert/cpu (1 field)\n" {
		t.Fatalf("apply of a changed threshold: %v %q (%s)", err, out, stderr)
	}
	puts := fs.find("PUT", "/api/v2/default/alerts/a1")
	var body map[string]interface{}
	if len(puts) != 1 || puts[0].Query != "folder=f1" || json.Unmarshal([]byte(puts[0].Body), &body) != nil {
		t.Fatalf("want one in-place update in f1, got %+v", puts)
	}
	tc, _ := body["trigger_condition"].(map[string]interface{})
	if tc["threshold"] != float64(9) || body["runbook_url"] != "https://example.com/rb" {
		t.Fatalf("the update must change the threshold and keep the runbook: %s", puts[0].Body)
	}
	if fs.methods()["PATCH"] != 0 || len(fs.find("POST", "/api/v2/default/alerts")) != 0 {
		t.Fatal("an alert in its folder must be neither moved nor recreated")
	}
}

func TestApplyKeepsDestinationSecretsTheFileDoesNotHave(t *testing.T) {
	fs, srv := newFakeServer(t)
	dest := map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/a", "method": "post", "template": "tpl",
		"headers": map[string]string{"Authorization": "Bearer s3cr3t"}, "output_format": "json"}
	fs.routes["GET /api/default/alerts/destinations"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []interface{}{}
		if r.URL.Query().Get("module") != "pipeline" {
			list = append(list, dest)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
	fs.json("GET /api/default/alerts/destinations/hook", dest)
	fs.json("PUT /api/default/alerts/destinations/hook", map[string]string{})
	exported, _, err := runCLI(t, srv.URL, "get", "destination", "hook", "-o", "crd")
	if err != nil || strings.Contains(exported, "s3cr3t") {
		t.Fatalf("export: %v\n%s", err, exported)
	}
	file := writeFile(t, "d.yaml", strings.Replace(exported, "https://example.com/a", "https://example.com/b", 1))
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--dry-run")
	if err != nil || !strings.Contains(stdout, `spec.url: server "https://example.com/a", file "https://example.com/b"`) || strings.Contains(stdout, "headers") {
		t.Fatalf("dry run must show the URL and not the placeholder header: %v\n%s%s", err, stdout, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/alerts/destinations/hook")
	if len(puts) != 1 || !strings.Contains(puts[0].Body, `"Authorization":"Bearer s3cr3t"`) || strings.Contains(puts[0].Body, openobserve.SecretPlaceholder) {
		t.Fatalf("the update must keep the server's header: %+v", puts)
	}
}

func TestLoadManifestsReadsDirectoriesInApplyOrder(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"a-pipeline.json":    `{"name":"p","source":{},"nodes":[],"edges":[]}`,
		"b-dashboard.json":   `{"title":"d","tabs":[]}`,
		"c-alert.json":       `{"name":"a","query_condition":{},"trigger_condition":{}}`,
		"d-destination.json": `{"name":"d","url":"https://example.com"}`,
		"e-function.json":    `{"name":"f","function":"."}`,
		"f-template.json":    `{"name":"t","body":"{}"}`,
		"notes.txt":          `ignored`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	docs, err := loadManifests([]string{dir}, false)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, d := range docs {
		order = append(order, d.kind.name)
	}
	if got := strings.Join(order, ","); got != "template,destination,function,alert,pipeline,dashboard" {
		t.Fatalf("apply order: %s", got)
	}
	if _, err := loadManifests([]string{writeFile(t, "x.json", `{"name":"x"}`)}, false); err == nil || !strings.Contains(err.Error(), "cannot tell") {
		t.Fatalf("an unknown raw body must be refused, got %v", err)
	}
	if _, err := loadManifests([]string{writeFile(t, "c.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: Function\n")}, false); err == nil ||
		!strings.Contains(err.Error(), "pass --crd") {
		t.Fatalf("a CRD without --crd must ask for it, got %v", err)
	}
	if _, err := loadManifests([]string{writeFile(t, "r.yaml", "name: x\n")}, true); err == nil || !strings.Contains(err.Error(), "no apiVersion") {
		t.Fatalf("a document without apiVersion under --crd must be refused, got %v", err)
	}
}

func TestCompareValuesRules(t *testing.T) {
	server := map[string]interface{}{"a": 1.0, "b": "x\n", "c": map[string]interface{}{"d": true, "e": "kept"}, "f": []interface{}{1.0, 2.0}, "h": "secret1"}
	file := map[string]interface{}{"a": json.Number("1"), "b": "x", "c": map[string]interface{}{"d": true}, "f": []interface{}{1.0}, "g": false, "h": "secret2"}
	diffs := o2plan.Compare(file, server, o2plan.Rules{
		Partial: func(p []string) bool { return len(p) == 2 && p[0] == "c" },
		Secret:  func(p []string) bool { return p[0] == "h" },
	})
	var got []string
	for _, d := range diffs {
		got = append(got, o2plan.FormatDiff("spec", d))
	}
	want := []string{"spec.f: server [1,2], file [1]", "spec.h: differs (secret, not shown)"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q, want %q", got, want)
	}
	if d := o2plan.Compare(map[string]interface{}{"k": "v"}, map[string]interface{}{"k": "v", "z": 1.0}, o2plan.Rules{KeepUnset: map[string]bool{"z": true}}); len(d) != 0 {
		t.Fatalf("a keep-unset field must not differ: %v", d)
	}
	if d := o2plan.Compare(map[string]interface{}{"u": openobserve.SecretPlaceholder}, map[string]interface{}{"u": "real"}, o2plan.Rules{}); len(d) != 0 {
		t.Fatalf("a placeholder stands for the server's value: %v", d)
	}
}

// alertStore is a stateful alerts API: folders by name, and alerts that create, move and update change
type alertStore struct {
	mu sync.Mutex
	// org is the organization the store answers for, "default" when empty
	org     string
	folders map[string]string
	alerts  []map[string]interface{}
	events  []string
}

func (st *alertStore) serve(w http.ResponseWriter, r *http.Request) {
	st.mu.Lock()
	defer st.mu.Unlock()
	raw, _ := io.ReadAll(r.Body)
	folder := r.URL.Query().Get("folder")
	reply := func(v interface{}) { _ = json.NewEncoder(w).Encode(v) }
	org := st.org
	if org == "" {
		org = "default"
	}
	folders, alerts := "/api/v2/"+org+"/folders/alerts", "/api/v2/"+org+"/alerts"
	switch {
	case r.Method == "GET" && r.URL.Path == folders:
		list := []map[string]string{}
		for name, id := range st.folders {
			list = append(list, map[string]string{"folderId": id, "name": name})
		}
		reply(map[string]interface{}{"list": list})
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, folders+"/"):
		ref := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, folders+"/"), "name/")
		for name, id := range st.folders {
			if ref == name && strings.Contains(r.URL.Path, "/name/") || ref == id && !strings.Contains(r.URL.Path, "/name/") {
				reply(map[string]string{"folderId": id, "name": name})
				return
			}
		}
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	case r.Method == "POST" && r.URL.Path == folders:
		var body map[string]string
		_ = json.Unmarshal(raw, &body)
		st.folders[body["name"]] = "F-" + body["name"]
		reply(map[string]string{"folderId": "F-" + body["name"], "name": body["name"]})
	case r.Method == "GET" && r.URL.Path == alerts:
		list := []map[string]interface{}{}
		for _, a := range st.alerts {
			if folder == "" || a["folder_id"] == folder {
				list = append(list, map[string]interface{}{"alert_id": a["id"], "name": a["name"], "folder_id": a["folder_id"]})
			}
		}
		reply(map[string]interface{}{"list": list})
	case r.Method == "POST" && r.URL.Path == alerts:
		var a map[string]interface{}
		_ = json.Unmarshal(raw, &a)
		a["id"], a["folder_id"] = fmt.Sprintf("a%d", len(st.alerts)+1), folder
		st.alerts = append(st.alerts, a)
		st.events = append(st.events, fmt.Sprintf("create %s/%s", folder, a["name"]))
		reply(map[string]interface{}{"id": a["id"]})
	case r.Method == "PATCH" && r.URL.Path == alerts+"/move":
		st.events = append(st.events, "move from "+folder)
		reply(map[string]string{})
	case strings.HasPrefix(r.URL.Path, alerts+"/"):
		for _, a := range st.alerts {
			if a["id"] == strings.TrimPrefix(r.URL.Path, alerts+"/") {
				if r.Method == "PUT" {
					st.events = append(st.events, fmt.Sprintf("update %s", a["id"]))
				}
				reply(a)
				return
			}
		}
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	default:
		http.Error(w, `{"message":"not found"}`, http.StatusNotFound)
	}
}

func TestApplySameNameAlertsInTwoFoldersCreatesBoth(t *testing.T) {
	st := &alertStore{folders: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(st.serve))
	t.Cleanup(srv.Close)
	doc := func(meta, folder string) string {
		return "apiVersion: openobserve.ai/v1alpha1\nkind: Alert\nmetadata:\n  name: " + meta + "\nspec:\n  name: cpu\n  streamName: k8s\n  streamType: logs\n  folderName: " + folder + "\n"
	}
	file := writeFile(t, "alerts.yaml", doc("cpu", "west")+"---\n"+doc("cpu-2", "east"))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	if got := strings.Join(st.events, ", "); got != "create F-west/cpu, create F-east/cpu" {
		t.Fatalf("want one cpu alert created in each folder, got %s", got)
	}
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err != nil || strings.Contains(out, "not on the server") {
		t.Fatalf("a second pass must find each alert in its own folder: %v %q (%s)", err, out, stderr)
	}
}

func TestApplySameNameAlertsWithOrgOverrideCreatesBoth(t *testing.T) {
	st := &alertStore{org: "stage", folders: map[string]string{}}
	srv := httptest.NewServer(http.HandlerFunc(st.serve))
	t.Cleanup(srv.Close)
	doc := func(meta, org, folder string) string {
		return "apiVersion: openobserve.ai/v1alpha1\nkind: Alert\nmetadata:\n  name: " + meta + "\nspec:\n  org: " + org + "\n  name: cpu\n  streamName: k8s\n  streamType: logs\n  folderName: " + folder + "\n"
	}
	file := writeFile(t, "alerts.yaml", doc("cpu", "source1", "frontend")+"---\n"+doc("cpu-2", "source2", "backend"))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--org", "stage"); err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	if got := strings.Join(st.events, ", "); got != "create F-frontend/cpu, create F-backend/cpu" {
		t.Fatalf("--org stage puts both documents in one organization, so each keeps its folder; got %s", got)
	}
}

func TestCompareValuesKeepsTypesOfPresentValues(t *testing.T) {
	server := map[string]interface{}{"data": map[string]interface{}{"value": 0.0, "list": []interface{}{}, "text": ""}}
	file := map[string]interface{}{"data": map[string]interface{}{"value": false, "list": map[string]interface{}{}, "text": 0.0}}
	if d := o2plan.Compare(file, server, o2plan.Rules{}); len(d) != 3 {
		t.Fatalf("present values of different JSON types must differ, got %v", d)
	}
	if d := o2plan.Compare(map[string]interface{}{"data": map[string]interface{}{}}, server, o2plan.Rules{}); len(d) != 0 {
		t.Fatalf("a field the file leaves out equals the server's zero value: %v", d)
	}
	if d := o2plan.Compare(map[string]interface{}{"n": json.Number("0"), "s": "x\n"}, map[string]interface{}{"n": 0.0, "s": "x", "b": false}, o2plan.Rules{}); len(d) != 0 {
		t.Fatalf("numbers compare by value and a missing value equals false: %v", d)
	}
}
