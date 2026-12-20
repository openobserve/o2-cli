package commands

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// storedAlert is an alert as the server returns it, with settings beyond the CRD defaults
var storedAlert = map[string]interface{}{
	"id": "a1", "name": "cpu", "org_id": "default", "stream_type": "logs", "stream_name": "app", "is_real_time": false,
	"query_condition": map[string]interface{}{
		"type": "custom", "conditions": map[string]interface{}{"filterType": "group", "logicalOperator": "AND", "conditions": []interface{}{}},
		"aggregation":      map[string]interface{}{"group_by": []interface{}{"host"}, "function": "avg", "having": map[string]interface{}{"column": "took", "operator": ">", "value": 1.5, "ignore_case": false}, "multi_alert": true},
		"vrl_function":     "LmEgPSAxCi4=",
		"multi_time_range": []interface{}{map[string]interface{}{"offSet": "1h"}},
	},
	"trigger_condition": map[string]interface{}{"period": 10, "operator": ">=", "threshold": 3, "frequency": 5, "frequency_type": "minutes",
		"silence": 30, "timezone": "UTC", "align_time": true, "tolerance_in_secs": 60, "warning_threshold": 2},
	"destinations": []interface{}{"d1"}, "context_attributes": map[string]interface{}{"team": "ops"},
	"row_template": "{\"x\": 1}", "row_template_type": "Json", "description": "high cpu", "enabled": false, "tz_offset": 60,
	"owner": "root@example.com", "updated_at": 1700000000, "last_edited_by": "root@example.com",
	"template": "tpl", "pending_period_sec": 120, "notify_on_recovery": true, "recovery_destinations": []interface{}{"d2"},
	"warning_destinations": []interface{}{}, "keep_firing_for": 0, "suppress_repeats": false, "runbook_url": "https://example.com/rb",
	"priority": 2, "tags": []interface{}{"prod"}, "creates_incident": false, "workflows": []interface{}{},
}

// alertServerOnly are stored alert fields a create does not send
var alertServerOnly = map[string]bool{"id": true, "owner": true, "updated_at": true, "last_edited_by": true, "folder_id": true}

// exportRoutes answers the reads an export makes for one alert in folder Ops and the create of its copy
func exportRoutes(fs *fakeServer) {
	alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "f1", "folder_name": "Ops"}}, http.StatusOK,
		map[string][]map[string]string{"f1": {{"alert_id": "a1", "name": "cpu"}}, "default": {}}, "")
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []map[string]string{{"folderId": "f1", "name": "Ops"}}})
	fs.json("GET /api/v2/default/alerts/a1", storedAlert)
	fs.json("GET /api/v2/default/folders/alerts/name/Ops", map[string]string{"folderId": "f1", "name": "Ops"})
	fs.json("POST /api/v2/default/alerts", map[string]string{"id": "a9"})
}

func TestExportThenCreateReproducesTheAlert(t *testing.T) {
	fs, srv := newFakeServer(t)
	exportRoutes(fs)
	stdout, stderr, err := runCLI(t, srv.URL, "alert", "get", "cpu", "-o", "crd", "--config-ref", "prod")
	if err != nil {
		t.Fatalf("alert get -o crd: %v (%s)", err, stderr)
	}
	for _, want := range []string{"kind: Alert", "name: prod", "folderName: Ops", "vrlFunction: |", "runbookUrl: https://example.com/rb"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("export lacks %q:\n%s", want, stdout)
		}
	}
	file := writeFile(t, "alert.yaml", stdout)
	if _, stderr, err := runCLI(t, srv.URL, "create", "alert", "-f", file, "--crd"); err != nil {
		t.Fatalf("create alert --crd: %v (%s)", err, stderr)
	}
	posts := fs.find("POST", "/api/v2/default/alerts")
	if len(posts) != 1 || posts[0].Query != "folder=f1" {
		t.Fatalf("want one create in f1, got %+v", posts)
	}
	var sent map[string]interface{}
	_ = json.Unmarshal([]byte(posts[0].Body), &sent)
	stored, _ := toGeneric(storedAlert)
	if diffs := compareValues(sent, stored, compareRules{ignore: alertServerOnly}); len(diffs) != 0 {
		t.Fatalf("the created alert differs from the exported one: %v", diffs)
	}
}

func TestExportThenCreateReproducesDashboardPipelineAndFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/folders/dashboards", map[string]interface{}{"list": []map[string]string{{"folderId": "f2", "name": "Team"}}})
	fs.json("GET /api/v2/default/folders/dashboards/name/Team", map[string]string{"folderId": "f2", "name": "Team"})
	fs.routes["GET /api/default/dashboards"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []map[string]string{}
		if r.URL.Query().Get("folder") == "f2" {
			list = append(list, map[string]string{"dashboard_id": "d1", "title": "Overview", "folder_id": "f2"})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"dashboards": list})
	}
	inner := map[string]interface{}{"dashboardId": "d1", "title": "Overview", "description": "d", "owner": "me", "version": 8,
		"tabs": []interface{}{map[string]interface{}{"tabId": "default", "panels": []interface{}{map[string]interface{}{"id": "p1", "type": "line"}}}}}
	fs.json("GET /api/default/dashboards/d1", map[string]interface{}{"version": 8, "hash": "h", "v8": inner})
	fs.json("POST /api/default/dashboards", map[string]interface{}{"version": 8, "v8": map[string]string{"dashboardId": "d2"}})

	pipeline := map[string]interface{}{"pipeline_id": "p1", "version": 2, "name": "route", "description": "x", "enabled": false,
		"source": map[string]interface{}{"source_type": "realtime", "stream_name": "in", "stream_type": "logs"},
		"nodes": []interface{}{
			map[string]interface{}{"id": "src", "io_type": "input", "data": map[string]interface{}{"node_type": "stream", "stream_name": "in", "stream_type": "logs", "org_id": "default"}, "position": map[string]interface{}{"x": 1, "y": 1}},
			map[string]interface{}{"id": "fn", "io_type": "default", "meta": map[string]interface{}{"name": "Enrich"}, "data": map[string]interface{}{"node_type": "function", "name": "f1", "after_flatten": true}, "position": map[string]interface{}{"x": 1, "y": 2}},
			map[string]interface{}{"id": "out", "io_type": "output", "data": map[string]interface{}{"node_type": "stream", "stream_name": "dst", "stream_type": "logs", "org_id": "default"}, "position": map[string]interface{}{"x": 1, "y": 3}},
		},
		"edges": []interface{}{map[string]interface{}{"id": "e1", "source": "src", "target": "fn"}, map[string]interface{}{"id": "e2", "source": "fn", "target": "out"}},
	}
	fs.json("GET /api/default/pipelines", map[string]interface{}{"list": []interface{}{pipeline}})
	fs.json("POST /api/default/pipelines", map[string]string{})
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []map[string]interface{}{{"folderId": "f3", "name": "Ops", "description": "ops alerts", "icon": "🚨"}}})
	fs.json("POST /api/v2/default/folders/alerts", map[string]string{"folderId": "f4"})

	export := func(args ...string) string {
		t.Helper()
		stdout, stderr, err := runCLI(t, srv.URL, append(args, "-o", "crd")...)
		if err != nil {
			t.Fatalf("%v: %v (%s)", args, err, stderr)
		}
		return writeFile(t, args[1]+".yaml", stdout)
	}
	dash, pipe, folder := export("get", "dashboard", "d1"), export("pipeline", "get", "ROUTE"), export("folder", "get", "Ops", "--type", "alerts")

	if _, stderr, err := runCLI(t, srv.URL, "create", "dashboard", "-f", dash, "--crd"); err != nil {
		t.Fatalf("create dashboard: %v (%s)", err, stderr)
	}
	posts := fs.find("POST", "/api/default/dashboards")
	var sent map[string]interface{}
	if len(posts) != 1 || posts[0].Query != "folder=f2" || json.Unmarshal([]byte(posts[0].Body), &sent) != nil {
		t.Fatalf("want one dashboard create in f2, got %+v", posts)
	}
	want, _ := toGeneric(inner)
	if diffs := compareValues(sent, want, compareRules{ignore: map[string]bool{"dashboardId": true, "owner": true, "folder_id": true}}); len(diffs) != 0 {
		t.Fatalf("the created dashboard differs: %v", diffs)
	}

	if _, stderr, err := runCLI(t, srv.URL, "create", "pipeline", "-f", pipe, "--crd"); err != nil {
		t.Fatalf("create pipeline: %v (%s)", err, stderr)
	}
	pposts := fs.find("POST", "/api/default/pipelines")
	if len(pposts) != 1 || json.Unmarshal([]byte(pposts[0].Body), &sent) != nil {
		t.Fatalf("want one pipeline create, got %+v", pposts)
	}
	got, err := pipelineComparableOf(sent)
	if err != nil {
		t.Fatal(err)
	}
	stored, _ := toGeneric(pipeline)
	orig, _ := pipelineComparableOf(stored)
	if diffs := compareValues(got, orig, compareRules{}); len(diffs) != 0 {
		t.Fatalf("the created pipeline differs: %v", diffs)
	}

	if _, stderr, err := runCLI(t, srv.URL, "create", "folder", "-f", folder, "--crd"); err != nil {
		t.Fatalf("create folder: %v (%s)", err, stderr)
	}
	fposts := fs.find("POST", "/api/v2/default/folders/alerts")
	if len(fposts) != 1 || fposts[0].Body != `{"name":"Ops","description":"ops alerts","icon":"🚨"}` {
		t.Fatalf("want the folder recreated with its description and icon, got %+v", fposts)
	}
}

// pipelineComparableOf reads a stored or sent pipeline body the way diff compares pipelines
func pipelineComparableOf(body map[string]interface{}) (map[string]interface{}, error) {
	spec, _, err := openobserve.PipelineSpecFromServer(body)
	if err != nil {
		return nil, err
	}
	return openobserve.PipelineComparable(spec)
}

func TestExportedDestinationNeverHoldsSecretsAndCreateRefusesThePlaceholder(t *testing.T) {
	fs, srv := newFakeServer(t)
	dest := map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in?token=t0p", "method": "post",
		"template": "tpl", "headers": map[string]string{"Authorization": "Bearer s3cr3t"}, "metadata": map[string]string{"routing_key": "rk9"}}
	fs.routes["GET /api/default/alerts/destinations"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []interface{}{}
		if r.URL.Query().Get("module") == "alert" {
			list = append(list, dest)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
	fs.json("POST /api/default/alerts/destinations", map[string]string{})
	stdout, stderr, err := runCLI(t, srv.URL, "export", "--kind", "destination")
	if err != nil {
		t.Fatalf("export: %v (%s)", err, stderr)
	}
	for _, leak := range []string{"s3cr3t", "rk9", "t0p"} {
		if strings.Contains(stdout+stderr, leak) {
			t.Fatalf("secret %q exported:\n%s", leak, stdout)
		}
	}
	if !strings.Contains(stdout, "Authorization: "+openobserve.SecretPlaceholder+" # secret not exported") {
		t.Fatalf("want a placeholder with a comment:\n%s", stdout)
	}
	file := writeFile(t, "dest.yaml", stdout)
	_, _, err = runCLI(t, srv.URL, "create", "destination", "-f", file, "--crd")
	if err == nil || !strings.Contains(err.Error(), openobserve.SecretPlaceholder) {
		t.Fatalf("create must refuse a placeholder, got %v", err)
	}
	if len(fs.find("POST", "/api/default/alerts/destinations")) != 0 {
		t.Fatal("a placeholder was sent to the server")
	}
	filled := strings.ReplaceAll(stdout, openobserve.SecretPlaceholder, "real")
	file = writeFile(t, "dest2.yaml", filled)
	if _, stderr, err := runCLI(t, srv.URL, "create", "destination", "-f", file, "--crd"); err != nil {
		t.Fatalf("create with real values: %v (%s)", err, stderr)
	}
	posts := fs.find("POST", "/api/default/alerts/destinations")
	if len(posts) != 1 || !strings.Contains(posts[0].Body, `"template":"tpl"`) || !strings.Contains(posts[0].Body, `"Authorization":"real"`) {
		t.Fatalf("unexpected create %+v", posts)
	}
}

func TestExportDirWritesPrivateFilesAndUniqueNames(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/functions", map[string]interface{}{"list": []map[string]interface{}{
		{"name": "Parse_Logs", "function": ".a = 1", "params": "row"}, {"name": "parse-logs", "function": ".b = 2", "params": "row"}, {"name": "other", "function": "."},
	}})
	fs.json("GET /api/default/alerts/templates", []map[string]interface{}{
		{"name": "prebuilt_slack", "isPrebuilt": true, "type": "http", "body": "{}"}, {"name": "mine", "type": "email", "title": "T", "body": "b"},
	})
	dir := filepath.Join(t.TempDir(), "out")
	if _, stderr, err := runCLI(t, srv.URL, "export", "--kind", "function,template", "--dir", dir, "--namespace", "obs"); err != nil {
		t.Fatalf("export: %v (%s)", err, stderr)
	}
	for _, name := range []string{"functions/parse-logs.yaml", "functions/parse-logs-2.yaml", "functions/other.yaml", "templates/mine.yaml"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("%s has mode %v, want 0600", name, info.Mode().Perm())
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "templates", "prebuilt-slack.yaml")); err == nil {
		t.Fatal("a prebuilt template was exported")
	}
	data, _ := os.ReadFile(filepath.Join(dir, "functions", "parse-logs-2.yaml"))
	if !strings.Contains(string(data), "name: parse-logs-2\n  namespace: obs") || !strings.Contains(string(data), "name: parse-logs\n") {
		t.Fatalf("unexpected metadata or spec name:\n%s", data)
	}
	stdout, _, err := runCLI(t, srv.URL, "export", "--kind", "function", "--name-prefix", "oth")
	if err != nil || strings.Count(stdout, "kind: Function") != 1 {
		t.Fatalf("--name-prefix: %v\n%s", err, stdout)
	}
}

func TestMaxRetriesFlagAndEnv(t *testing.T) {
	cases := []struct {
		flag    int
		changed bool
		env     string
		want    int
		set     bool
		errPart string
	}{
		{0, false, "", 0, false, ""},
		{0, false, "7", 7, true, ""},
		{3, true, "7", 3, true, ""},
		{0, true, "", 0, true, ""},
		{101, true, "", 0, false, "from 0 to 100"},
		{0, false, "-1", 0, false, "from 0 to 100"},
		{0, false, "many", 0, false, "whole number"},
	}
	for _, tc := range cases {
		t.Setenv(config.EnvMaxRetries, tc.env)
		got, set, err := config.MaxRetries(tc.flag, tc.changed)
		if tc.errPart != "" {
			if err == nil || !strings.Contains(err.Error(), tc.errPart) {
				t.Fatalf("%+v: want error %q, got %v", tc, tc.errPart, err)
			}
			continue
		}
		if err != nil || got != tc.want || set != tc.set {
			t.Fatalf("%+v: got %d %v %v", tc, got, set, err)
		}
	}
	if clientRetries(0) != -1 || clientRetries(4) != 4 {
		t.Fatal("0 retries must turn retries off in the client, other counts pass through")
	}
}

func TestMaxRetriesBoundsRateLimitRetries(t *testing.T) {
	for _, tc := range []struct {
		args []string
		env  string
		want int
	}{
		{[]string{"--max-retries", "0"}, "", 1},
		{[]string{"--max-retries", "2"}, "9", 3},
		{nil, "1", 2},
	} {
		fs, srv := newFakeServer(t)
		fs.routes["GET /api/default/functions"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
			w.Header().Set("Retry-After", "0")
			http.Error(w, `{"code":429,"message":"rate_limit_exceeded"}`, http.StatusTooManyRequests)
		}
		t.Setenv(config.EnvMaxRetries, tc.env)
		args := append([]string{"function", "list"}, tc.args...)
		if _, _, err := runCLI(t, srv.URL, args...); err == nil {
			t.Fatalf("%v: a request refused every time must fail", tc.args)
		}
		if n := len(fs.find("GET", "/api/default/functions")); n != tc.want {
			t.Fatalf("%v env %q: sent %d requests, want %d", tc.args, tc.env, n, tc.want)
		}
	}
}
