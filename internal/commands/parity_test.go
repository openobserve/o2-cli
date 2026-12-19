package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"golang.org/x/time/rate"
)

func TestUpdateRawIsDefaultAndSendsTheFile(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("PUT /api/default/alerts/templates/t1", map[string]string{})
	fs.json("PUT /api/default/functions/f1", map[string]string{})
	fs.json("PUT /api/default/alerts/destinations/d1", map[string]string{})

	tpl := writeFile(t, "t.json", `{"name":"t1","type":"http","body":"{}"}`)
	if _, stderr, err := runCLI(t, srv.URL, "update", "template", "-f", tpl); err != nil {
		t.Fatalf("update template: %v (%s)", err, stderr)
	}
	if puts := fs.find("PUT", "/api/default/alerts/templates/t1"); len(puts) != 1 || puts[0].Body != `{"name":"t1","type":"http","body":"{}"}` {
		t.Fatalf("want the file sent unchanged, got %+v", puts)
	}

	fn := writeFile(t, "f.json", `{"name":"f1","function":"."}`)
	if _, stderr, err := runCLI(t, srv.URL, "function", "update", "-f", fn); err != nil {
		t.Fatalf("function update: %v (%s)", err, stderr)
	}
	if len(fs.find("PUT", "/api/default/functions/f1")) != 1 {
		t.Fatal("function update sent no PUT")
	}

	dst := writeFile(t, "d.json", `{"name":"d1","type":"http","destination_type_name":"custom"}`)
	if _, stderr, err := runCLI(t, srv.URL, "destination", "update", "-f", dst); err != nil {
		t.Fatalf("destination update: %v (%s)", err, stderr)
	}
	if puts := fs.find("PUT", "/api/default/alerts/destinations/d1"); len(puts) != 1 || puts[0].Query != "module=pipeline" {
		t.Fatalf("a pipeline destination must be updated with module=pipeline, got %+v", puts)
	}
}

func TestUpdateRawRefusesCRDWithoutFlag(t *testing.T) {
	fs, srv := newFakeServer(t)
	file := writeFile(t, "t.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: AlertTemplate\nspec:\n  name: t1\n")
	_, _, err := runCLI(t, srv.URL, "template", "update", "-f", file)
	if err == nil || !strings.Contains(err.Error(), "pass --crd") {
		t.Fatalf("want a pass --crd error, got %v", err)
	}
	if len(fs.requests) != 0 {
		t.Fatalf("sent %d requests for a refused file", len(fs.requests))
	}
}

func TestUpdatePipelineRawAddsIDAndVersion(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/pipelines", map[string]interface{}{"list": []map[string]interface{}{
		{"pipeline_id": "p9", "name": "route-errors", "version": 4},
	}})
	fs.json("PUT /api/default/pipelines", map[string]string{})
	file := writeFile(t, "p.json", `{"name":"Route-Errors","enabled":false,"nodes":[],"edges":[]}`)
	if _, stderr, err := runCLI(t, srv.URL, "update", "pipeline", "-f", file); err != nil {
		t.Fatalf("update pipeline: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/pipelines")
	if len(puts) != 1 {
		t.Fatalf("want one PUT, got %+v", puts)
	}
	var body map[string]interface{}
	_ = json.Unmarshal([]byte(puts[0].Body), &body)
	if body["pipeline_id"] != "p9" || body["version"] != float64(4) || body["enabled"] != false {
		t.Fatalf("unexpected body %s", puts[0].Body)
	}
}

func TestUpdateAlertRawKeepsFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "f1"}}, http.StatusOK,
		map[string][]map[string]string{"f1": {{"alert_id": "a1", "name": "cpu"}}, "default": {}}, "")
	fs.json("PUT /api/v2/default/alerts/a1", map[string]string{})
	file := writeFile(t, "a.json", `{"name":"cpu","folder_id":"elsewhere","enabled":false}`)
	if _, stderr, err := runCLI(t, srv.URL, "alert", "update", "-f", file); err != nil {
		t.Fatalf("alert update: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/v2/default/alerts/a1")
	if len(puts) != 1 || puts[0].Query != "folder=f1" || !strings.Contains(puts[0].Body, `"folder_id":"f1"`) {
		t.Fatalf("want an in-place PUT in f1, got %+v", puts)
	}
	if n := fs.methods()["PATCH"]; n != 0 {
		t.Fatalf("a raw update must not move the alert (%d PATCH)", n)
	}
}

func TestUpdateDashboardRawUsesHashAndMovesWithFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/folders/dashboards/name/Team", map[string]string{"folderId": "f2", "name": "Team"})
	fs.json("GET /api/default/dashboards/d1", map[string]interface{}{
		"version": 8, "hash": "h1", "v8": map[string]string{"dashboardId": "d1", "title": "Overview"},
	})
	fs.json("GET /api/v2/default/folders/dashboards", map[string]interface{}{"list": []map[string]string{{"folderId": "f1", "name": "Old"}}})
	fs.routes["GET /api/default/dashboards"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []map[string]string{}
		if r.URL.Query().Get("folder") == "f1" {
			list = append(list, map[string]string{"dashboard_id": "d1", "title": "Overview"})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"dashboards": list})
	}
	fs.json("PUT /api/default/dashboards/d1", map[string]string{})
	fs.json("PUT /api/default/folders/dashboards/d1", map[string]string{})

	file := writeFile(t, "d.json", `{"version":8,"title":"Overview","tabs":[]}`)
	if _, stderr, err := runCLI(t, srv.URL, "dashboard", "update", "d1", "-f", file, "--folder", "Team"); err != nil {
		t.Fatalf("dashboard update: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/dashboards/d1")
	if len(puts) != 1 || !strings.Contains(puts[0].Query, "hash=h1") || !strings.Contains(puts[0].Query, "folder=f1") ||
		!strings.Contains(puts[0].Body, `"dashboardId":"d1"`) {
		t.Fatalf("want a PUT in f1 with the hash and dashboardId, got %+v", puts)
	}
	if len(fs.find("PUT", "/api/default/folders/dashboards/d1")) != 1 {
		t.Fatal("--folder did not move the dashboard")
	}
}

func TestAlertMoveKeepsID(t *testing.T) {
	fs, srv := newFakeServer(t)
	alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "f1"}}, http.StatusOK,
		map[string][]map[string]string{"f1": {{"alert_id": "a1", "name": "cpu"}}, "default": {}}, "")
	fs.json("GET /api/v2/default/folders/alerts/name/Ops", map[string]string{"folderId": "f2", "name": "Ops"})
	fs.json("PATCH /api/v2/default/alerts/move", map[string]string{})
	if _, stderr, err := runCLI(t, srv.URL, "alert", "move", "cpu", "--to-folder", "Ops"); err != nil {
		t.Fatalf("alert move: %v (%s)", err, stderr)
	}
	moves := fs.find("PATCH", "/api/v2/default/alerts/move")
	if len(moves) != 1 || moves[0].Query != "folder=f1" {
		t.Fatalf("want one move from f1, got %+v", moves)
	}
	var body map[string]interface{}
	_ = json.Unmarshal([]byte(moves[0].Body), &body)
	ids, _ := body["alert_ids"].([]interface{})
	if body["dst_folder_id"] != "f2" || len(ids) != 1 || ids[0] != "a1" {
		t.Fatalf("unexpected move body %s", moves[0].Body)
	}
	for _, m := range []string{"POST", "PUT", "DELETE"} {
		if n := fs.methods()[m]; n != 0 {
			t.Fatalf("move issued %d %s requests", n, m)
		}
	}
}

func TestAlertMoveNeverCreatesFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "f1"}}, http.StatusOK,
		map[string][]map[string]string{"f1": {{"alert_id": "a1", "name": "cpu"}}, "default": {}}, "")
	_, _, err := runCLI(t, srv.URL, "alert", "move", "cpu", "--to-folder", "Nope")
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("want a folder-not-found error, got %v", err)
	}
	if n := fs.methods()["POST"] + fs.methods()["PATCH"]; n != 0 {
		t.Fatalf("issued %d write requests", n)
	}
}

func TestValidateCompositeWrapsConditionAndFailsWhenInvalid(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("POST /api/v2/default/alerts/composites/validate", map[string]interface{}{
		"valid": false, "children": []interface{}{}, "warnings": []map[string]string{{"code": "child_not_found", "alert_id": "x"}},
	})
	file := writeFile(t, "c.json", `{"expression":"x AND y"}`)
	stdout, _, err := runCLI(t, srv.URL, "alert", "validate-composite", "-f", file, "-o", "json")
	if err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Fatalf("an invalid condition must fail, got %v", err)
	}
	if !strings.Contains(stdout, "child_not_found") {
		t.Fatalf("the result must still be printed: %q", stdout)
	}
	reqs := fs.find("POST", "/api/v2/default/alerts/composites/validate")
	if len(reqs) != 1 || reqs[0].Body != `{"composite_condition":{"expression":"x AND y"}}` {
		t.Fatalf("unexpected request %+v", reqs)
	}
}

func TestAlertReferencesListsAndCountsHidden(t *testing.T) {
	fs, srv := newFakeServer(t)
	alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "default"}}, http.StatusOK,
		map[string][]map[string]string{"default": {{"alert_id": "a1", "name": "cpu"}}}, "")
	fs.json("GET /api/v2/default/alerts/a1/composite-references", map[string]interface{}{
		"references": []map[string]string{{"alert_id": "c1", "name": "parent", "folder_id": "default"}}, "hidden_reference_count": 1,
	})
	stdout, stderr, err := runCLI(t, srv.URL, "alert", "references", "cpu")
	if err != nil {
		t.Fatalf("references: %v", err)
	}
	if !strings.Contains(stdout, "parent") || !strings.Contains(stderr, "1 more composite") {
		t.Fatalf("stdout %q stderr %q", stdout, stderr)
	}
}

func TestRumTokenGet(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/rumtoken", map[string]interface{}{"data": map[string]string{"user": "root@example.com", "rum_token": "rum123"}})
	stdout, _, err := runCLI(t, srv.URL, "rum-token", "get")
	if err != nil || strings.TrimSpace(stdout) != "rum123" {
		t.Fatalf("got %q, %v", stdout, err)
	}
	stdout, _, err = runCLI(t, srv.URL, "rum-token", "get", "-o", "json")
	if err != nil || !strings.Contains(stdout, `"rum_token": "rum123"`) {
		t.Fatalf("json output %q, %v", stdout, err)
	}
}

func TestMaxRPSFlagAndEnv(t *testing.T) {
	cases := []struct {
		flag    int
		changed bool
		env     string
		want    int
		set     bool
		errText string
	}{
		{changed: false, env: "", set: false},
		{changed: false, env: "25", want: 25, set: true},
		{flag: 3, changed: true, env: "25", want: 3, set: true},
		{flag: 0, changed: true, want: 0, set: true},
		{changed: false, env: "fast", errText: "whole number"},
		{flag: 10001, changed: true, errText: "from 0 to 10000"},
	}
	for _, tc := range cases {
		t.Setenv(config.EnvMaxRPS, tc.env)
		got, set, err := config.MaxRPS(tc.flag, tc.changed)
		if tc.errText != "" {
			if err == nil || !strings.Contains(err.Error(), tc.errText) {
				t.Fatalf("%+v: want error %q, got %v", tc, tc.errText, err)
			}
			continue
		}
		if err != nil || got != tc.want || set != tc.set {
			t.Fatalf("%+v: got %d %v %v", tc, got, set, err)
		}
	}
	if l := requestLimiter(0); l.Limit() != rate.Inf {
		t.Fatalf("0 must mean no bound, got %v", l.Limit())
	}
	if l := requestLimiter(5); l.Limit() != 5 || l.Burst() != 5 {
		t.Fatalf("5 rps limiter is %v/%d", l.Limit(), l.Burst())
	}
}

func TestMaxRPSReachesTheClient(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/rumtoken", map[string]interface{}{"data": map[string]string{"user": "u", "rum_token": "t"}})
	if _, _, err := runCLI(t, srv.URL, "rum-token", "get", "--max-rps", "7"); err != nil {
		t.Fatal(err)
	}
	if rateOverride == nil || rateOverride.Limit() != 7 {
		t.Fatalf("--max-rps 7 did not set the client limiter: %+v", rateOverride)
	}
	_, _, err := runCLI(t, srv.URL, "rum-token", "get", "--max-rps", "-1")
	if err == nil || !strings.Contains(err.Error(), "from 0 to 10000") {
		t.Fatalf("want a range error, got %v", err)
	}
}

func TestErrorHintsForCloudAndEnterprise403s(t *testing.T) {
	blocked := errorMessage("o2 function test", fail(errTest(`function test failed: status 403, body: {"error":"Access to this endpoint is blocked"}`), "Failed to test function: function test failed: status 403, body: {\"error\":\"Access to this endpoint is blocked\"}"))
	if !strings.Contains(blocked, "does not allow function test runs") {
		t.Fatalf("blocked: %q", blocked)
	}
	gone := errorMessage("o2 dashboard get", errTest("Failed to get dashboard: failed to get dashboard: Unauthorized Access (status 403)"))
	if !strings.Contains(gone, "may have been deleted, or the account may lack access") {
		t.Fatalf("unauthorized: %q", gone)
	}
	list := errorMessage("o2 list dashboard", errTest("Failed to list dashboards: Unauthorized Access (status 403)"))
	if strings.Contains(list, "deleted") {
		t.Fatalf("a list refusal is not about a missing object: %q", list)
	}
}

type errTest string

func (e errTest) Error() string { return string(e) }
