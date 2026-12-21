package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestApplyRawDashboardStaysInFileFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/folders/dashboards/staging", map[string]string{"folderId": "staging", "name": "staging"})
	fs.json("GET /api/v2/default/folders/dashboards", map[string]interface{}{"list": []map[string]string{{"folderId": "staging", "name": "staging"}}})
	fs.routes["GET /api/default/dashboards"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		folder := r.URL.Query().Get("folder")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"dashboards": []map[string]string{{"dashboard_id": folder + "-id", "title": "CPU", "folder_id": folder}}})
	}
	for _, folder := range []string{"default", "staging"} {
		fs.json("GET /api/default/dashboards/"+folder+"-id", map[string]interface{}{"version": 8, "hash": "h", "v8": map[string]interface{}{"dashboardId": folder + "-id", "title": "CPU", "description": "old"}})
		fs.json("PUT /api/default/dashboards/"+folder+"-id", map[string]interface{}{"version": 8, "v8": map[string]string{"dashboardId": folder + "-id"}})
	}
	fs.json("POST /api/default/dashboards", map[string]interface{}{"version": 8, "v8": map[string]string{"dashboardId": "new"}})
	file := writeFile(t, "dash.json", `{"title":"CPU","description":"new","folder_id":"staging","tabs":[]}`)

	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file); err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	if puts := fs.find(http.MethodPut, "/api/default/dashboards/staging-id"); len(puts) != 1 || fs.methods()["PUT"] != 1 || fs.methods()["POST"] != 0 {
		t.Fatalf("a raw dashboard with folder_id staging must update only staging's CPU, got %v, %d PUTs of default's", fs.methods(), len(fs.find(http.MethodPut, "/api/default/dashboards/default-id")))
	}

	fs.routes["GET /api/default/dashboards"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"dashboards": []interface{}{}})
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file); err != nil {
		t.Fatalf("apply create: %v (%s)", err, stderr)
	}
	posts := fs.find(http.MethodPost, "/api/default/dashboards")
	if len(posts) != 1 || !strings.Contains(posts[0].Query, "folder=staging") {
		t.Fatalf("a new raw dashboard must be created in the file's folder, got %+v", posts)
	}
}

func TestApplyRawMixedCasePipelineIsUnchanged(t *testing.T) {
	fs, srv := newFakeServer(t)
	stored := map[string]interface{}{"pipeline_id": "p1", "version": 2, "name": "route-errors", "enabled": true,
		"source": map[string]interface{}{"source_type": "realtime"}, "nodes": []interface{}{}, "edges": []interface{}{}}
	fs.json("GET /api/default/pipelines", map[string]interface{}{"list": []interface{}{stored}})
	fs.json("PUT /api/default/pipelines", map[string]string{})
	file := writeFile(t, "pipe.json", `{"name":"Route-Errors","enabled":true,"source":{"source_type":"realtime"},"nodes":[],"edges":[]}`)

	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file)
	if err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	if !strings.Contains(stdout, "unchanged pipeline/Route-Errors") || fs.methods()["PUT"] != 0 {
		t.Fatalf("the server's lower-case name must match the file's, got %q and %v", stdout, fs.methods())
	}

	file = writeFile(t, "pipe.json", `{"name":"Route-Errors","enabled":false,"source":{"source_type":"realtime"},"nodes":[],"edges":[]}`)
	if stdout, stderr, err = runCLI(t, srv.URL, "apply", "-f", file, "--dry-run"); err != nil {
		t.Fatalf("apply --dry-run: %v (%s)", err, stderr)
	}
	if !strings.Contains(stdout, "would update pipeline/Route-Errors") || strings.Contains(stdout, "name") {
		t.Fatalf("only enabled differs, got %q", stdout)
	}
}
