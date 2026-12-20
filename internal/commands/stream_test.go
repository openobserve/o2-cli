package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// storedStream is the schema endpoint's answer for the logs stream app
var storedStream = map[string]interface{}{
	"name": "app", "stream_type": "logs", "storage_type": "disk",
	"settings": map[string]interface{}{
		"partition_keys":        map[string]interface{}{"L0": map[string]interface{}{"field": "level", "types": "value"}},
		"full_text_search_keys": []string{"message", "old"}, "index_fields": []string{}, "bloom_filter_fields": []string{},
		"distinct_value_fields": []string{}, "data_retention": 7, "max_query_range": 0, "enable_distinct_fields": true,
		"index_updated_at": 0, "extended_retention_days": []string{},
	},
}

// streamRoutes serves the stream app and accepts settings updates
func streamRoutes(fs *fakeServer) {
	fs.json("GET /api/default/streams/app/schema", storedStream)
	fs.json("GET /api/default/streams", map[string]interface{}{"list": []interface{}{storedStream}})
	fs.json("PUT /api/default/streams/app/settings", map[string]interface{}{"code": 200})
}

func TestStreamDeleteRefusesWithoutYes(t *testing.T) {
	fs, srv := newFakeServer(t)
	streamRoutes(fs)
	_, stderr, err := runCLI(t, srv.URL, "stream", "delete", "app")
	if err == nil || !strings.Contains(stderr, "pass --yes") {
		t.Fatalf("delete without --yes must fail, got %v: %s", err, stderr)
	}
	if len(fs.requests) != 0 {
		t.Fatalf("delete without --yes sent requests: %+v", fs.requests)
	}
	fs.json("DELETE /api/default/streams/app", map[string]interface{}{"code": 200})
	if _, stderr, err := runCLI(t, srv.URL, "stream", "delete", "app", "--yes"); err != nil {
		t.Fatalf("delete --yes: %v (%s)", err, stderr)
	}
	if n := len(fs.find("DELETE", "/api/default/streams/app")); n != 1 {
		t.Fatalf("want one delete, got %d", n)
	}
}

func TestStreamUpdateSettingsSendsOnlyTheDelta(t *testing.T) {
	fs, srv := newFakeServer(t)
	streamRoutes(fs)
	file := writeFile(t, "settings.json", `{"data_retention": 30, "full_text_search_keys": ["message", "log"], "index_updated_at": 5}`)
	if _, stderr, err := runCLI(t, srv.URL, "stream", "update-settings", "app", "-f", file); err != nil {
		t.Fatalf("update-settings: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/streams/app/settings")
	if len(puts) != 1 {
		t.Fatalf("want one settings update, got %d", len(puts))
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(puts[0].Body), &body); err != nil {
		t.Fatal(err)
	}
	fts := body["full_text_search_keys"].(map[string]interface{})
	if body["data_retention"] != float64(30) || !sameJSON(fts["add"], []interface{}{"log"}) || !sameJSON(fts["remove"], []interface{}{"old"}) {
		t.Fatalf("want retention 30, add log, remove old; got %s", puts[0].Body)
	}
	if _, ok := body["enable_distinct_fields"]; ok {
		t.Fatalf("a setting the file leaves out must not be sent: %s", puts[0].Body)
	}
	if pk := body["partition_keys"].(map[string]interface{}); len(pk["add"].([]interface{}))+len(pk["remove"].([]interface{})) != 0 {
		t.Fatalf("partition keys the file leaves out must be kept: %s", puts[0].Body)
	}
	bad := writeFile(t, "bad.json", `{"data_retension": 30}`)
	_, stderr, err := runCLI(t, srv.URL, "stream", "update-settings", "app", "-f", bad)
	if err == nil || !strings.Contains(stderr, "data_retension") {
		t.Fatalf("a misspelt key must be refused, got %v: %s", err, stderr)
	}
}

func TestStreamCreateRefusesAnExistingStreamAndCreatesWithSettings(t *testing.T) {
	fs, srv := newFakeServer(t)
	streamRoutes(fs)
	_, stderr, err := runCLI(t, srv.URL, "stream", "create", "app")
	if err == nil || !strings.Contains(stderr, "already exists") {
		t.Fatalf("creating an existing stream must fail, got %v: %s", err, stderr)
	}
	if m := fs.methods(); m["POST"]+m["PUT"] != 0 {
		t.Fatalf("an existing stream was written: %v", m)
	}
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
	fs.json("PUT /api/default/streams/fresh/settings", map[string]interface{}{"code": 200})
	file := writeFile(t, "settings.json", `{"data_retention": 3}`)
	if _, stderr, err := runCLI(t, srv.URL, "stream", "create", "fresh", "-f", file); err != nil {
		t.Fatalf("create: %v (%s)", err, stderr)
	}
	if puts := fs.find("PUT", "/api/default/streams/fresh/settings"); len(puts) != 1 || !strings.Contains(puts[0].Body, `"data_retention":3`) {
		t.Fatalf("the new stream must get its settings: %+v", puts)
	}
	if _, stderr, err := runCLI(t, srv.URL, "stream", "create", "bad-name"); err == nil || !strings.Contains(stderr, "letters, digits") {
		t.Fatalf("a name the server would rewrite must be refused, got %v: %s", err, stderr)
	}
}

func TestStreamExportedCRDAppliesUnchanged(t *testing.T) {
	fs, srv := newFakeServer(t)
	streamRoutes(fs)
	stdout, stderr, err := runCLI(t, srv.URL, "stream", "get", "app", "-o", "crd")
	if err != nil {
		t.Fatalf("get -o crd: %v (%s)", err, stderr)
	}
	for _, want := range []string{"kind: Stream", "streamType: logs", "dataRetentionDays: 7", "- field: level", "enableDistinctFields: true"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("export lacks %q:\n%s", want, stdout)
		}
	}
	file := writeFile(t, "stream.yaml", stdout)
	out, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil || out != "unchanged stream/app (logs)\n" {
		t.Fatalf("apply of the export: %v %q %s", err, out, stderr)
	}
	changed := writeFile(t, "changed.yaml", strings.Replace(stdout, "dataRetentionDays: 7", "dataRetentionDays: 9", 1))
	out, _, err = runCLI(t, srv.URL, "diff", "-f", changed, "--crd")
	if ExitCode(err) != 1 || !strings.Contains(out, "spec.dataRetentionDays: server 7, file 9") {
		t.Fatalf("diff of a change: exit %d %q", ExitCode(err), out)
	}
	if m := fs.methods(); m["PUT"]+m["POST"] != 0 {
		t.Fatalf("an unchanged apply or a diff wrote to the server: %v", m)
	}
}

func TestSavedViewCreateUpdateAndApply(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/savedviews", map[string]interface{}{"views": []map[string]string{{"view_id": "V1", "view_name": "Errors", "view_type": "traces"}}})
	fs.json("GET /api/default/savedviews/V1", map[string]interface{}{"view_id": "V1", "view_name": "Errors", "view_type": "traces", "data": map[string]interface{}{"q": 1}})
	fs.json("PUT /api/default/savedviews/V1", map[string]string{"view_id": "V1"})
	fs.json("POST /api/default/savedviews", map[string]string{"view_id": "V2"})
	dup := writeFile(t, "dup.json", `{"view_name": "errors", "view_type": "traces", "data": {"q": 2}}`)
	if _, stderr, err := runCLI(t, srv.URL, "saved-view", "create", "-f", dup); err == nil || !strings.Contains(stderr, "already exists with ID V1") {
		t.Fatalf("a taken name must be refused, got %v: %s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "saved-view", "update", "-f", dup); err != nil {
		t.Fatalf("update by the file's name: %v (%s)", err, stderr)
	}
	if puts := fs.find("PUT", "/api/default/savedviews/V1"); len(puts) != 1 || puts[0].Body != `{"data":{"q":2},"view_name":"errors"}` {
		t.Fatalf("update must PUT the view's ID without a type: %+v", puts)
	}
	logs := writeFile(t, "logs.json", `{"view_name": "Errors", "view_type": "logs", "data": {}}`)
	if _, stderr, err := runCLI(t, srv.URL, "saved-view", "update", "V1", "-f", logs); err == nil || !strings.Contains(stderr, "keeps a view's type") {
		t.Fatalf("changing the type must be refused, got %v: %s", err, stderr)
	}
	crd, stderr, err := runCLI(t, srv.URL, "saved-view", "get", "Errors", "-o", "crd")
	if err != nil || !strings.Contains(crd, "kind: SavedView") || !strings.Contains(crd, "viewType: traces") {
		t.Fatalf("get -o crd: %v %s %s", err, crd, stderr)
	}
	file := writeFile(t, "view.yaml", crd)
	if out, _, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil || out != "unchanged saved-view/Errors (V1)\n" {
		t.Fatalf("apply of the export: %v %q", err, out)
	}
	changed := writeFile(t, "changed.yaml", strings.Replace(crd, "q: 1", "q: 5", 1))
	if out, _, err := runCLI(t, srv.URL, "apply", "-f", changed, "--crd"); err != nil || out != "updated saved-view/Errors (V1) (1 field)\n" {
		t.Fatalf("apply of a change: %v %q", err, out)
	}
	if n := len(fs.find("POST", "/api/default/savedviews")); n != 0 {
		t.Fatalf("no view may be created, got %d", n)
	}
}

func TestReportCreateSetsTheOrgAndDropsServerFields(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("POST /api/v2/default/reports", map[string]string{"message": "Report saved"})
	fs.json("GET /api/v2/default/reports", []map[string]interface{}{{"report_id": "R1", "folder_id": "default", "folder_name": "default", "name": "daily"}})
	file := writeFile(t, "report.json", `{"name": "daily", "orgId": "other", "owner": "someone@example.com", "enabled": false,
		"createdAt": "2026-01-01T00:00:00Z", "last_run_at": null, "dashboards": [{"dashboard": "d1"}]}`)
	_, stderr, err := runCLI(t, srv.URL, "report", "create", "-f", file)
	if err != nil || !strings.Contains(stderr, "with ID R1") {
		t.Fatalf("create: %v (%s)", err, stderr)
	}
	posts := fs.find("POST", "/api/v2/default/reports")
	var body map[string]interface{}
	if len(posts) != 1 || posts[0].Query != "folder=default" || json.Unmarshal([]byte(posts[0].Body), &body) != nil {
		t.Fatalf("posts: %+v", posts)
	}
	if body["orgId"] != "default" || body["owner"] != nil || body["createdAt"] != nil || body["last_run_at"] != nil || body["enabled"] != false {
		t.Fatalf("body: %s", posts[0].Body)
	}
	if _, stderr, err := runCLI(t, srv.URL, "report", "get", "nightly"); err == nil || !strings.Contains(stderr, "not found") {
		t.Fatalf("a missing report: %v %s", err, stderr)
	}
}

// sameJSON compares a decoded JSON value with an expected one
func sameJSON(got, want interface{}) bool {
	a, _ := json.Marshal(got)
	b, _ := json.Marshal(want)
	return string(a) == string(b)
}
