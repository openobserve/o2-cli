package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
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

func TestRawDiffComparesAnExplicitNull(t *testing.T) {
	stored := map[string]interface{}{"panels": []interface{}{map[string]interface{}{"id": "p1", "map_view": map[string]interface{}{"zoom": 10.0}}}}
	for _, c := range []struct {
		file string
		want int
	}{
		{`{"panels":[{"id":"p1","map_view":null}]}`, 1},
		{`{"panels":[{"id":"p1"}]}`, 0},
		{`{"panels":[{"id":"p1","map_view":{}}]}`, 0},
		{`{"panels":[null]}`, 2},
	} {
		body := map[string]interface{}{}
		if err := json.Unmarshal([]byte(c.file), &body); err != nil {
			t.Fatal(err)
		}
		if d := o2plan.RawDiffs(body, stored, nil, nil); len(d) != c.want {
			t.Errorf("%s against map_view {zoom: 10}: want %d differences, got %+v", c.file, c.want, d)
		}
	}
	if d := o2plan.RawDiffs(map[string]interface{}{"m": nil}, map[string]interface{}{"m": map[string]interface{}{"zoom": 0.0}}, nil, nil); len(d) != 0 {
		t.Errorf("a null equals an object of zero values, as a left-out field does: %+v", d)
	}

	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/dashboards/d1", map[string]interface{}{"version": 8, "hash": "h", "v8": map[string]interface{}{"dashboardId": "d1", "title": "Map",
		"tabs": []interface{}{map[string]interface{}{"tabId": "t", "panels": []interface{}{map[string]interface{}{"id": "p1", "map_view": map[string]interface{}{"zoom": 10}}}}}}})
	file := writeFile(t, "dash.json", `{"dashboardId":"d1","title":"Map","tabs":[{"tabId":"t","panels":[{"id":"p1","map_view":null}]}]}`)
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--dry-run")
	if err != nil || !strings.Contains(stdout, "would update dashboard/Map") || !strings.Contains(stdout, "map_view.zoom") {
		t.Fatalf("a panel's map_view set to null must differ from the stored one: %v %q %s", err, stdout, stderr)
	}
}

func TestRawFilesRefuseAJSONCRD(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/alerts/templates", []interface{}{map[string]interface{}{"name": "t1", "body": "old", "type": "http"}})
	fs.json("PUT /api/default/alerts/templates/t1", map[string]interface{}{"code": 200})
	fs.json("POST /api/default/alerts/templates", map[string]interface{}{"code": 200})
	file := writeFile(t, "template.json", `{"apiVersion":"openobserve.ai/v1alpha1","kind":"AlertTemplate","metadata":{"name":"t1"},"spec":{"name":"t1","body":"test","type":"http"}}`)
	for _, args := range [][]string{{"update", "template", "t1", "-f", file}, {"template", "update", "t1", "-f", file}, {"template", "create", "-f", file}} {
		_, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, "is a Kubernetes CRD, so pass --crd") || len(fs.requests) != 0 {
			t.Fatalf("%v: a JSON CRD without --crd must be refused before any request: %v %s, sent %+v", args, err, stderr, fs.requests)
		}
	}
}
