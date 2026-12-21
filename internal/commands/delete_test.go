package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// twinOrgServer holds the same alert, dashboard, destination, function and pipeline in organizations default and stage
func twinOrgServer(t *testing.T) (*fakeServer, string) {
	t.Helper()
	fs, srv := newFakeServer(t)
	for _, org := range []string{"default", "stage"} {
		for _, kind := range []string{"alerts", "dashboards"} {
			f := map[string]string{"folderId": org + "-ops", "name": "ops"}
			fs.json("GET /api/v2/"+org+"/folders/"+kind+"/name/ops", f)
			fs.json("GET /api/v2/"+org+"/folders/"+kind+"/"+org+"-ops", f)
		}
		fs.json("GET /api/v2/"+org+"/alerts", map[string]interface{}{"list": []map[string]string{{"alert_id": org + "-cpu", "name": "cpu", "folder_id": org + "-ops"}}})
		fs.json("GET /api/"+org+"/dashboards", map[string]interface{}{"dashboards": []map[string]string{{"dashboard_id": org + "-dash", "title": "Overview", "folder_id": org + "-ops"}}})
		fs.json("GET /api/"+org+"/pipelines", map[string]interface{}{"list": []map[string]string{{"pipeline_id": org + "-pipe", "name": "pipe"}}})
		for _, p := range []string{"/api/v2/" + org + "/alerts/" + org + "-cpu", "/api/" + org + "/dashboards/" + org + "-dash", "/api/" + org + "/alerts/destinations/dest", "/api/" + org + "/functions/fn", "/api/" + org + "/pipelines/" + org + "-pipe"} {
			fs.json("DELETE "+p, map[string]string{})
		}
	}
	return fs, srv.URL
}

func deletesOf(fs *fakeServer) []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var out []string
	for _, r := range fs.requests {
		if r.Method == http.MethodDelete {
			out = append(out, r.Path)
		}
	}
	return out
}

func TestDeleteFromFileUsesFileOrg(t *testing.T) {
	files := map[string]string{
		"alert":       "kind: OpenObserveAlert\nmetadata: {name: cpu}\nspec:\n  org: stage\n  name: cpu\n  folderName: ops\n",
		"dashboard":   "kind: OpenObserveDashboard\nmetadata: {name: overview}\nspec:\n  org: stage\n  title: Overview\n  folderName: ops\n  dashboard: {title: Overview}\n",
		"destination": "kind: OpenObserveDestination\nmetadata: {name: dest}\nspec:\n  org: stage\n  name: dest\n  type: http\n  url: https://x\n",
		"function":    "kind: OpenObserveFunction\nmetadata: {name: fn}\nspec:\n  org: stage\n  name: fn\n  function: .\n",
		"pipeline":    "kind: OpenObservePipeline\nmetadata: {name: pipe}\nspec:\n  org: stage\n  name: pipe\n",
	}
	for kind, body := range files {
		for _, form := range [][]string{{"delete", kind}, {kind, "delete"}} {
			if kind == "dashboard" && form[0] == kind {
				continue
			}
			t.Run(strings.Join(form, " "), func(t *testing.T) {
				file := writeFile(t, kind+".yaml", "apiVersion: openobserve.ai/v1alpha1\n"+body)
				fs, url := twinOrgServer(t)
				if _, stderr, err := runCLI(t, url, append(form, "-f", file)...); err != nil {
					t.Fatalf("delete from file: %v (stderr %q)", err, stderr)
				}
				if d := deletesOf(fs); len(d) != 1 || !strings.Contains(d[0], "/stage/") {
					t.Fatalf("file org stage with profile org default sent DELETE %v", d)
				}

				fs, url = twinOrgServer(t)
				if _, stderr, err := runCLI(t, url, append(form, "-f", file, "--org", "default")...); err != nil {
					t.Fatalf("delete from file with --org: %v (stderr %q)", err, stderr)
				}
				if d := deletesOf(fs); len(d) != 1 || !strings.Contains(d[0], "/default/") {
					t.Fatalf("--org default over file org stage sent DELETE %v", d)
				}
			})
		}
	}
}

func TestDeleteRefusesNameAndFile(t *testing.T) {
	alert := writeFile(t, "alert.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveAlert\nmetadata: {name: cpu}\nspec:\n  name: cpu\n  folderName: staging\n")
	dash := writeFile(t, "dash.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveDashboard\nmetadata: {name: overview}\nspec:\n  title: Overview\n  folderName: staging\n  dashboard: {title: Overview}\n")
	fn := writeFile(t, "fn.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveFunction\nmetadata: {name: fn}\nspec:\n  name: fn\n  function: .\n")
	cases := [][]string{
		{"delete", "alert", "cpu", "-f", alert, "--folder", "ops"},
		{"alert", "delete", "cpu", "-f", alert, "--folder", "ops"},
		{"delete", "dashboard", "default-dash", "-f", dash, "--folder", "ops"},
		{"delete", "function", "other", "-f", fn},
		{"function", "delete", "other", "-f", fn},
	}
	for _, args := range cases {
		t.Run(strings.Join(args[:3], " "), func(t *testing.T) {
			fs, url := twinOrgServer(t)
			fs.routes["GET /api/default/dashboards/default-dash"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"v8": map[string]string{"dashboardId": "default-dash", "title": "Overview"}})
			}
			_, stderr, err := runCLI(t, url, args...)
			if err == nil || !strings.Contains(err.Error()+stderr, "not both") {
				t.Fatalf("a name and --file together must be refused: err=%v stderr=%q", err, stderr)
			}
			if d := deletesOf(fs); len(d) != 0 {
				t.Fatalf("a name and --file together still sent DELETE %v", d)
			}
		})
	}
}

func TestPipelineCommandsUseTheAlternateID(t *testing.T) {
	pipe := writeFile(t, "pipe.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObservePipeline\nmetadata:\n  name: critical\nspec:\n  name: critical\n  source:\n    sourceType: realtime\n    streamName: logs\n    streamType: logs\n")
	raw := writeFile(t, "pipe.json", `{"name":"critical","enabled":false,"source":{"source_type":"realtime"},"nodes":[],"edges":[]}`)
	commands := []struct {
		args  []string
		write string
	}{
		{[]string{"pipeline", "pause", "critical"}, "PUT /api/default/pipelines/p2/enable"},
		{[]string{"pipeline", "delete", "critical"}, "DELETE /api/default/pipelines/p2"},
		{[]string{"delete", "pipeline", "critical"}, "DELETE /api/default/pipelines/p2"},
		{[]string{"pipeline", "update", "-f", pipe, "--crd"}, "PUT /api/default/pipelines"},
		{[]string{"pipeline", "update", "-f", raw}, "PUT /api/default/pipelines"},
		{[]string{"apply", "-f", raw}, "PUT /api/default/pipelines"},
	}
	for _, c := range commands {
		fs, srv := newFakeServer(t)
		fs.json("GET /api/default/pipelines", map[string]interface{}{"list": []interface{}{map[string]interface{}{"id": "p2", "name": "critical", "version": 3,
			"enabled": true, "source": map[string]interface{}{"source_type": "realtime"}, "nodes": []interface{}{}, "edges": []interface{}{}}}})
		for _, route := range []string{"PUT /api/default/pipelines/p2/enable", "DELETE /api/default/pipelines/p2", "PUT /api/default/pipelines"} {
			fs.json(route, map[string]interface{}{"code": 200})
		}
		_, stderr, err := runCLI(t, srv.URL, c.args...)
		w := fs.writes()
		if err != nil || len(w) != 1 || w[0].Method+" "+w[0].Path != c.write || (w[0].Method == http.MethodPut && w[0].Path == "/api/default/pipelines" && !strings.Contains(w[0].Body, `"p2"`)) {
			t.Fatalf("%v: a pipeline listed with only id p2 must be addressed by it: %v %s, writes %+v", c.args, err, stderr, w)
		}

		fs, srv = newFakeServer(t)
		fs.json("GET /api/default/pipelines", map[string]interface{}{"list": []interface{}{map[string]interface{}{"name": "critical", "version": 3}}})
		if _, stderr, err := runCLI(t, srv.URL, c.args...); err == nil || !strings.Contains(stderr, "without an ID") || len(fs.writes()) != 0 {
			t.Fatalf("%v: a pipeline listed without an ID must be refused: %v %s, writes %+v", c.args, err, stderr, fs.writes())
		}
	}
}
