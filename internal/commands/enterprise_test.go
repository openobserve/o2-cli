package commands

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	k8syaml "sigs.k8s.io/yaml"
)

// fakeIntegrationValue is the integration token the fake server hands out; no output may contain it unless asked
const fakeIntegrationValue = "fake-integration-value"

// enterpriseRoutes serves one object of every Enterprise kind as an Enterprise server stores it
func enterpriseRoutes(fs *fakeServer) {
	fs.json("GET /config", map[string]string{"build_type": "enterprise"})
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []interface{}{map[string]string{"folderId": "f1", "name": "Team"}}})
	fs.json("GET /api/v2/default/folders/alerts/f1", map[string]string{"folderId": "f1", "name": "Team"})
	fs.json("GET /api/v2/default/folders/alerts/name/Team", map[string]string{"folderId": "f1", "name": "Team"})
	fs.json("GET /api/v2/default/folders/downtimes", map[string]interface{}{"list": []interface{}{map[string]string{"folderId": "d1", "name": "Ops"}}})
	fs.json("GET /api/v2/default/folders/downtimes/d1", map[string]string{"folderId": "d1", "name": "Ops"})
	fs.json("GET /api/v2/default/folders/downtimes/name/Ops", map[string]string{"folderId": "d1", "name": "Ops"})
	anomaly := map[string]interface{}{"anomaly_id": "A1", "name": "an", "description": "d", "stream_name": "s", "stream_type": "logs",
		"query_mode": "filters", "filters": []interface{}{map[string]interface{}{"field": "service", "operator": "=", "value": "api"}},
		"detection_function": "count(*)", "histogram_interval": "5m", "schedule_interval": "1h", "detection_window_seconds": 3900,
		"training_window_days": 1, "retrain_interval_days": 0, "alert_direction": "both", "alert_window_buckets": 1, "alert_window_fire_pct": 100,
		"alert_enabled": true, "alert_destinations": []interface{}{}, "enabled": false, "folder_id": "f1", "owner": "o@example.com", "status": "waiting"}
	fs.json("GET /api/default/anomaly_detection", []interface{}{anomaly})
	fs.json("GET /api/default/anomaly_detection/A1", anomaly)
	fs.json("PUT /api/default/anomaly_detection/A1", map[string]string{})
	fs.json("DELETE /api/default/anomaly_detection/A1", map[string]string{})
	fs.json("POST /api/default/anomaly_detection", map[string]string{"anomaly_id": "A2"})
	end := int64(1801216865000000)
	downtime := map[string]interface{}{"id": "D1", "folder_id": "d1", "name": "dt", "reason": "r", "version": 3, "status": "scheduled",
		"targets":     []interface{}{map[string]interface{}{"module": "alerts", "folders": map[string]interface{}{"kind": "some", "folder_ids": []string{"f1"}}}},
		"schedule":    map[string]interface{}{"repeat": "none", "starts_at": 1801213265000000, "ends_at": end, "timezone": "UTC", "duration_secs": 3600, "weekdays": []int{}},
		"show_banner": false}
	fs.json("GET /api/v2/default/downtimes", map[string]interface{}{"items": []interface{}{downtime}})
	fs.json("GET /api/v2/default/downtimes/D1", downtime)
	fs.json("PUT /api/v2/default/downtimes/D1", map[string]string{})
	fs.json("POST /api/v2/default/downtimes/D1/cancel", map[string]string{})
	fs.json("DELETE /api/v2/default/downtimes/D1", map[string]string{})
	fs.json("PATCH /api/v2/default/downtimes/move", map[string]string{})
	fs.json("POST /api/v2/default/downtimes", map[string]string{"id": "D2"})
	fs.json("GET /api/default/re_patterns", map[string]interface{}{"patterns": []interface{}{map[string]string{"id": "P1", "name": "emails", "description": "e", "pattern": "[a-z]+"}}})
	fs.json("PUT /api/default/re_patterns/P1", map[string]string{})
	fs.json("DELETE /api/default/re_patterns/P1", map[string]string{})
	assoc := map[string]interface{}{"field": "message", "pattern_name": "emails", "description": "e", "pattern": "[a-z]+", "pattern_id": "P1", "policy": "Redact", "apply_at": "AtIngestion"}
	fs.routes["GET /api/default/streams"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []interface{}{}
		if r.URL.Query().Get("type") == "logs" {
			list = append(list, map[string]interface{}{"name": "s", "stream_type": "logs", "pattern_associations": []interface{}{assoc}})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"list": list})
	}
	fs.json("GET /api/default/streams/s/schema", map[string]interface{}{"name": "s", "pattern_associations": []interface{}{assoc}})
	fs.json("PUT /api/default/streams/s/settings", map[string]string{})
	fs.json("GET /api/default/oncall/teams", []interface{}{map[string]interface{}{"id": "T1", "name": "team", "timezone": "UTC", "description": "x"}})
	fs.json("GET /api/default/oncall/teams/T1/members", []interface{}{map[string]string{"user_email": "a@example.com"}})
	fs.json("POST /api/default/oncall/teams/T1/members", []interface{}{})
	fs.json("DELETE /api/default/oncall/teams/T1/members", map[string]string{})
	fs.json("GET /api/default/oncall/teams/T1/schedule", nil)
	fs.json("GET /api/default/oncall/teams/T1/policy", map[string]interface{}{"rungs": []interface{}{}, "destinations": []interface{}{}, "ladder_is_generated": true,
		"l0": map[string]interface{}{"mode": map[string]string{"P1": "parallel", "P2": "gate", "P3": "gate", "P4": "only"}}})
	fs.json("GET /api/default/oncall/teams/T1/channel", map[string]interface{}{"destinations": []string{"hook"}, "source": "team"})
	fs.json("PUT /api/default/oncall/teams/T1/schedule", map[string]string{})
	fs.json("PUT /api/default/oncall/teams/T1", map[string]string{})
	fs.json("DELETE /api/default/oncall/teams/T1", map[string]string{})
	fs.json("POST /api/default/oncall/teams", map[string]string{"id": "T2", "name": "new"})
	fs.json("GET /api/default/oncall/teams/T2/members", []interface{}{map[string]string{"user_email": "a@example.com"}})
	fs.json("GET /api/default/oncall/ownership", []interface{}{map[string]interface{}{"id": "R1", "team_id": "T1", "dimensions": map[string]string{"service": "api"}}})
	fs.json("POST /api/default/oncall/ownership", map[string]string{"id": "R2"})
	fs.json("PUT /api/default/oncall/ownership/R1", map[string]string{})
	fs.json("DELETE /api/default/oncall/ownership/R1", map[string]string{})
	fs.json("GET /api/v2/default/incidents/integrations", map[string]interface{}{"integrations": []interface{}{
		map[string]interface{}{"id": "I0", "name": "default", "source_type": "auto", "token": fakeIntegrationValue, "enabled": true, "config": map[string]string{}, "destinations": []string{}, "url": "/api/v2/default/incidents/events/" + fakeIntegrationValue},
		map[string]interface{}{"id": "I1", "name": "ii", "source_type": "grafana", "token": fakeIntegrationValue, "enabled": true, "config": map[string]string{}, "destinations": []string{"hook"}, "url": "/api/v2/default/incidents/events/" + fakeIntegrationValue}}})
	fs.json("POST /api/v2/default/incidents/integrations", map[string]interface{}{"id": "I2", "name": "new", "token": fakeIntegrationValue, "url": "/api/v2/default/incidents/events/" + fakeIntegrationValue})
	fs.json("PATCH /api/v2/default/incidents/integrations/I1", map[string]string{})
	fs.json("PATCH /api/v2/default/incidents/integrations/I1/enable", map[string]string{})
	fs.json("PATCH /api/v2/default/incidents/integrations/I2/enable", map[string]string{})
	fs.json("POST /api/v2/default/incidents/integrations/I1/rotate", map[string]string{"token": fakeIntegrationValue + "2"})
	fs.json("GET /api/v2/default/incidents/integrations/I1/senders", map[string]interface{}{"senders": []interface{}{}})
	fs.json("DELETE /api/v2/default/incidents/integrations/I1", map[string]string{})
}

// writes are the requests other than GET and HEAD the fake server received
func (fs *fakeServer) writes() []recordedRequest {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var out []recordedRequest
	for _, r := range fs.requests {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			out = append(out, r)
		}
	}
	return out
}

func TestEnterpriseCommandsSendTheRightRequests(t *testing.T) {
	dir := t.TempDir()
	raw := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cases := []struct {
		args         []string
		method, path string
		body         []string
	}{
		{[]string{"anomaly-alert", "create", "-f", raw("a.json", `{"name":"new","stream_name":"s"}`), "--folder", "Team"}, "POST", "/api/default/anomaly_detection", []string{`"folder_id":"f1"`, `"name":"new"`}},
		{[]string{"anomaly-alert", "update", "an", "-f", raw("a2.json", `{"name":"an","stream_name":"s","description":"v2"}`)}, "PUT", "/api/default/anomaly_detection/A1", []string{`"folder_id":"f1"`, `"description":"v2"`}},
		{[]string{"anomaly", "enable", "A1"}, "PUT", "/api/default/anomaly_detection/A1", []string{`"enabled":true`, `"folder_id":"f1"`}},
		{[]string{"anomaly", "disable", "an"}, "PUT", "/api/default/anomaly_detection/A1", []string{`"enabled":false`}},
		{[]string{"anomaly-alert", "delete", "an"}, "DELETE", "/api/default/anomaly_detection/A1", nil},
		{[]string{"downtime", "update", "dt", "-f", raw("d.json", `{"name":"dt","reason":"v2"}`)}, "PUT", "/api/v2/default/downtimes/D1", []string{`"version":3`, `"folder_id":"d1"`, `"reason":"v2"`}},
		{[]string{"downtime", "cancel", "dt"}, "POST", "/api/v2/default/downtimes/D1/cancel", nil},
		{[]string{"downtime", "delete", "dt"}, "DELETE", "/api/v2/default/downtimes/D1", nil},
		{[]string{"downtime", "create", "-f", raw("dn.json", `{"name":"new","targets":[{"module":"alerts"}],"schedule":{"repeat":"none"}}`), "--folder", "Ops"},
			"POST", "/api/v2/default/downtimes", []string{`"folder_id":"d1"`, `"name":"new"`}},
		{[]string{"oncall", "team", "create", "new", "--member", "a@example.com"}, "POST", "/api/default/oncall/teams", []string{`"members":["a@example.com"]`, `"timezone":"UTC"`}},
		{[]string{"incident-integration", "create", "--name", "new", "--destination", "hook"}, "POST", "/api/v2/default/incidents/integrations", []string{`"name":"new"`, `"destinations":["hook"]`, `"source_type":"auto"`}},
		{[]string{"incident-integration", "create", "--name", "off", "--disabled"}, "PATCH", "/api/v2/default/incidents/integrations/I2/enable", []string{`"enabled":false`}},
		{[]string{"downtime", "move", "D1", "--to-folder", "default"}, "PATCH", "/api/v2/default/downtimes/move", []string{`"dst_folder_id":"default"`, `"D1"`}},
		{[]string{"regex-pattern", "update", "emails", "-f", raw("p.json", `{"name":"emails","pattern":"[0-9]+"}`)}, "PUT", "/api/default/re_patterns/P1", []string{`"pattern":"[0-9]+"`}},
		{[]string{"regex-pattern", "delete", "emails"}, "DELETE", "/api/default/re_patterns/P1", nil},
		{[]string{"regex-pattern", "associate", "emails", "--stream", "s", "--field", "message", "--policy", "Hash"}, "PUT", "/api/default/streams/s/settings", []string{`"add":[{`, `"policy":"Hash"`, `"remove":[{`, `"policy":"Redact"`}},
		{[]string{"regex-pattern", "dissociate", "emails", "--stream", "s", "--field", "message"}, "PUT", "/api/default/streams/s/settings", []string{`"add":[]`, `"pattern_id":"P1"`}},
		{[]string{"oncall", "team", "update", "team", "--description", "v2"}, "PUT", "/api/default/oncall/teams/T1", []string{`"description":"v2"`, `"name":"team"`}},
		{[]string{"oncall", "team", "delete", "T1"}, "DELETE", "/api/default/oncall/teams/T1", nil},
		{[]string{"oncall", "member", "add", "b@example.com", "--team", "team"}, "POST", "/api/default/oncall/teams/T1/members", []string{`"user_email":"b@example.com"`}},
		{[]string{"oncall", "member", "remove", "a@example.com", "--team", "T1", "--yes"}, "DELETE", "/api/default/oncall/teams/T1/members", nil},
		{[]string{"oncall", "schedule", "set", "--team", "team", "-f", raw("s.json", `{"rotations":[]}`)}, "PUT", "/api/default/oncall/teams/T1/schedule", []string{`"rotations":[]`}},
		{[]string{"oncall", "ownership", "create", "--team", "team", "--dimension", "service=web"}, "POST", "/api/default/oncall/ownership", []string{`"team_id":"T1"`, `"service":"web"`}},
		{[]string{"oncall", "ownership", "update", "R1", "--dimension", "service=web2"}, "PUT", "/api/default/oncall/ownership/R1", []string{`"team_id":"T1"`, `"service":"web2"`}},
		{[]string{"oncall", "ownership", "delete", "R1"}, "DELETE", "/api/default/oncall/ownership/R1", nil},
		{[]string{"incident-integration", "update", "I1", "--name", "ii"}, "PATCH", "/api/v2/default/incidents/integrations/I1", []string{`"destinations":[]`, `"name":"ii"`}},
		{[]string{"incident-integration", "disable", "I1"}, "PATCH", "/api/v2/default/incidents/integrations/I1/enable", []string{`"enabled":false`}},
		{[]string{"incident-integration", "delete", "I1"}, "DELETE", "/api/v2/default/incidents/integrations/I1", nil},
	}
	for _, tc := range cases {
		fs, srv := newFakeServer(t)
		enterpriseRoutes(fs)
		_, stderr, err := runCLI(t, srv.URL, tc.args...)
		if err != nil {
			t.Fatalf("%v: %v (%s)", tc.args, err, stderr)
		}
		got := fs.find(tc.method, tc.path)
		if len(got) == 0 {
			t.Fatalf("%v: no %s %s; writes %+v", tc.args, tc.method, tc.path, fs.writes())
		}
		last := got[len(got)-1]
		for _, want := range tc.body {
			if !strings.Contains(last.Body, want) {
				t.Fatalf("%v: body %s lacks %s", tc.args, last.Body, want)
			}
		}
	}
}

func TestOncallLastMemberNeedsYes(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	_, stderr, err := runCLI(t, srv.URL, "oncall", "member", "remove", "a@example.com", "--team", "team")
	if err == nil || !strings.Contains(stderr, "last member") || !strings.Contains(stderr, "pass --yes to confirm") || len(fs.writes()) != 0 {
		t.Fatalf("removing the last member without --yes: %v %q %+v", err, stderr, fs.writes())
	}
	file := writeFile(t, "t.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OncallTeam\nmetadata: {name: team}\nspec: {configRef: {name: c}, name: team, description: changed}\n")
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err == nil || !strings.Contains(stderr, "without members") || len(fs.writes()) != 0 {
		t.Fatalf("a team file without members must not empty the team: %v %q %+v", err, stderr, fs.writes())
	}
}

func TestEnterpriseRequiredAndFeatureDisabledMessages(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /config", map[string]string{"build_type": "opensource"})
	// An open source server has no on-call routes and answers 404 without a JSON message.
	for _, route := range []string{"GET /api/default/oncall/teams", "POST /api/default/oncall/teams"} {
		fs.routes[route] = func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusNotFound) }
	}
	for _, args := range [][]string{{"anomaly-alert", "list"}, {"downtime", "list"}, {"regex-pattern", "list"}, {"oncall", "team", "list"},
		{"incident-integration", "senders", "I1"}, {"oncall", "team", "create", "t", "--member", "a@example.com"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || ExitCode(err) != 1 || stdout != "" || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "requires OpenObserve Enterprise") {
			t.Fatalf("%v on open source: err %v stdout %q stderr %q", args, err, stdout, stderr)
		}
	}
	if w := fs.writes(); len(w) != 0 {
		t.Fatalf("open source got writes %+v", w)
	}
	fs2, srv2 := newFakeServer(t)
	fs2.json("GET /config", map[string]string{"build_type": "enterprise"})
	fs2.routes["GET /api/default/anomaly_detection"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"Anomaly detection is disabled"}`))
	}
	_, stderr, err := runCLI(t, srv2.URL, "anomaly-alert", "list")
	if err == nil || !strings.Contains(stderr, "switched off on this OpenObserve server (O2_ANOMALY_DETECTION_DISABLED=true)") {
		t.Fatalf("feature off: %v %q", err, stderr)
	}
}

func TestIncidentTokensNeverOnStdoutUnlessAsked(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	for _, args := range [][]string{{"incident-integration", "list"}, {"incident-integration", "list", "-o", "json"}, {"incident-integration", "get", "ii", "-o", "yaml"},
		{"incident-integration", "get", "I1", "-o", "crd"}, {"incident-integration", "create", "--name", "new"}, {"export", "--kind", "incident-integration"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err != nil {
			t.Fatalf("%v: %v (%s)", args, err, stderr)
		}
		if strings.Contains(stdout+stderr, fakeIntegrationValue) || strings.Contains(stdout, "/events/") {
			t.Fatalf("%v printed the token:\n%s\n%s", args, stdout, stderr)
		}
		if args[1] == "list" && !strings.Contains(stderr, `built-in "default" integration`) {
			t.Fatalf("%v: no notice on stderr: %s", args, stderr)
		}
	}
	stdout, stderr, _ := runCLI(t, srv.URL, "incident-integration", "create", "--name", "new")
	if stdout != "" || !strings.Contains(stderr, "token withheld; pass --show-token or --token-file") || !strings.Contains(stderr, "/incidents/events/<token>") {
		t.Fatalf("withheld: %q %q", stdout, stderr)
	}
	stdout, _, _ = runCLI(t, srv.URL, "incident-integration", "create", "--name", "new", "--show-token")
	if stdout != fakeIntegrationValue+"\n" {
		t.Fatalf("--show-token: %q", stdout)
	}
	file := filepath.Join(t.TempDir(), "tok")
	if _, stderr, err := runCLI(t, srv.URL, "incident-integration", "rotate", "I1", "--token-file", file); err != nil {
		t.Fatalf("rotate: %v %s", err, stderr)
	}
	info, err := os.Stat(file)
	data, _ := os.ReadFile(file)
	if err != nil || info.Mode().Perm() != 0o600 || string(data) != fakeIntegrationValue+"2\n" {
		t.Fatalf("token file: %v %v %q", err, info, data)
	}
	before := len(fs.find("POST", "/api/v2/default/incidents/integrations/I1/rotate"))
	for _, args := range [][]string{{"incident-integration", "rotate", "I1", "--token-file", file}, {"incident-integration", "rotate", "I1"},
		{"incident-integration", "rotate", "I1", "--show-token", "--token-file", file + "x"}} {
		if _, _, err := runCLI(t, srv.URL, args...); err == nil {
			t.Fatalf("%v must be refused", args)
		}
	}
	if after := len(fs.find("POST", "/api/v2/default/incidents/integrations/I1/rotate")); after != before {
		t.Fatalf("a refused rotate was sent")
	}
	creates := len(fs.find("POST", "/api/v2/default/incidents/integrations"))
	if _, _, err := runCLI(t, srv.URL, "incident-integration", "create", "--name", "x", "--token-file", file); err == nil || len(fs.find("POST", "/api/v2/default/incidents/integrations")) != creates {
		t.Fatalf("create with an existing token file must be refused before the request")
	}
	if _, stderr, err := runCLI(t, srv.URL, "incident-integration", "rotate", "I1", "--token-file", file, "--force"); err != nil {
		t.Fatalf("--force: %v %s", err, stderr)
	}
}

func TestReadOnlySendsNoWrites(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	file := writeFile(t, "a.json", `{"name":"new","stream_name":"s"}`)
	_, stderr, err := runCLI(t, srv.URL, "--read-only", "anomaly-alert", "create", "-f", file)
	if err == nil || !strings.Contains(stderr, "--read-only: refusing POST /api/default/anomaly_detection; nothing was sent") {
		t.Fatalf("read-only create: %v %q", err, stderr)
	}
	t.Setenv(envReadOnly, "true")
	for _, args := range [][]string{{"anomaly-alert", "delete", "an"}, {"downtime", "cancel", "dt"}, {"oncall", "team", "delete", "team"}, {"incident-integration", "delete", "I1"}} {
		if _, _, err := runCLI(t, srv.URL, args...); err == nil {
			t.Fatalf("%v must fail under OPENOBSERVE_READ_ONLY", args)
		}
	}
	if _, stderr, err := runCLI(t, srv.URL, "anomaly-alert", "list"); err != nil {
		t.Fatalf("a list still works: %v %s", err, stderr)
	}
	t.Setenv(envReadOnly, "maybe")
	if _, stderr, _ := runCLI(t, srv.URL, "downtime", "cancel", "dt"); !strings.Contains(stderr, "read-only mode is on") {
		t.Fatalf("an unreadable setting must keep read-only on: %s", stderr)
	}
	if w := fs.writes(); len(w) != 0 {
		t.Fatalf("read-only sent %+v", w)
	}
	t.Setenv(envReadOnly, "false")
	if _, stderr, err := runCLI(t, srv.URL, "--read-only=false", "downtime", "cancel", "dt"); err != nil || len(fs.writes()) != 1 {
		t.Fatalf("read-only off: %v %s", err, stderr)
	}
}

func TestEnterpriseExportThenDiffShowsNoChanges(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	dir := t.TempDir()
	kinds := "regex-pattern,stream-pattern-association,oncall-team,oncall-ownership-rule,incident-integration,anomaly-alert,downtime"
	if _, stderr, err := runCLI(t, srv.URL, "export", "--kind", kinds, "--dir", dir); err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	for _, want := range []string{"regex-patterns/emails.yaml", "stream-pattern-associations/s-message-emails.yaml", "oncall-teams/team.yaml",
		"oncall-ownership-rules/team-service-api.yaml", "incident-integrations/ii.yaml", "anomaly-alerts/an.yaml", "downtimes/dt.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Fatalf("export lacks %s: %v", want, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "incident-integrations/default.yaml")); err == nil {
		t.Fatal("the built-in default integration must not be exported")
	}
	assoc, _ := os.ReadFile(filepath.Join(dir, "stream-pattern-associations/s-message-emails.yaml"))
	rule, _ := os.ReadFile(filepath.Join(dir, "oncall-ownership-rules/team-service-api.yaml"))
	if !strings.Contains(string(assoc), "patternRef: emails") || !strings.Contains(string(rule), "teamRef: team") {
		t.Fatalf("references between exported kinds:\n%s\n%s", assoc, rule)
	}
	before := len(fs.writes())
	stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", dir, "--crd")
	if err != nil || strings.Count(stdout, "no differences") != 7 {
		t.Fatalf("diff of the export: %v\n%s\n%s", err, stdout, stderr)
	}
	stdout, _, err = runCLI(t, srv.URL, "apply", "-f", dir, "--crd")
	if err != nil || strings.Count(stdout, "unchanged") != 7 || len(fs.writes()) != before {
		t.Fatalf("apply of the export: %v\n%s\nwrites %+v", err, stdout, fs.writes())
	}
	// A plain export leaves integrations out, since listing them has a side effect.
	exp, _, _ := rootCmd.Find([]string{"export"})
	if def := exp.Flags().Lookup("kind").DefValue; strings.Contains(def, "incident-integration") || !strings.Contains(def, "downtime") {
		t.Fatalf("default --kind: %s", def)
	}
	if fs.find("GET", "/api/default/streams")[0].Query != "fetchSchema=false&type=logs" {
		t.Fatalf("associations must come from the stream list: %+v", fs.find("GET", "/api/default/streams"))
	}
}

func TestEnterpriseApplyUpdatesInPlace(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	file := writeFile(t, "e.yaml", `apiVersion: v1
kind: Secret
metadata: {name: people}
stringData: {a: a@example.com}
---
apiVersion: openobserve.ai/v1alpha1
kind: OncallTeam
metadata: {name: team}
spec:
  configRef: {name: c}
  name: team
  description: changed
  members: [{emailFrom: {name: people, key: a}}]
---
apiVersion: openobserve.ai/v1alpha1
kind: OncallOwnershipRule
metadata: {name: rule}
spec:
  configRef: {name: c}
  teamRef: team
  dimensions: {service: web}
---
apiVersion: openobserve.ai/v1alpha1
kind: StreamPatternAssociation
metadata: {name: a}
spec:
  configRef: {name: c}
  streamName: s
  field: message
  patternId: P1
  policy: Hash
---
apiVersion: openobserve.ai/v1alpha1
kind: Downtime
metadata: {name: dt}
spec:
  configRef: {name: c}
  name: dt
  folderName: Ops
  reason: v2
  showBanner: false
  targets: [{module: alerts, folderIds: [f1]}]
  schedule: {startsAt: "2027-01-29T09:01:05Z", endsAt: "2027-01-29T10:01:05Z"}
`)
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil {
		t.Fatalf("apply: %v\n%s\n%s", err, stdout, stderr)
	}
	for _, want := range []string{"updated oncall-team/team (T1) (1 field)", "created oncall-ownership-rule/team/service=web",
		"updated stream-pattern-association/s/message/emails (1 field)", "updated downtime/dt (D1) (1 field)"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("apply output lacks %q:\n%s", want, stdout)
		}
	}
	if put := fs.find("PUT", "/api/v2/default/downtimes/D1"); len(put) != 1 || !strings.Contains(put[0].Body, `"version":3`) || !strings.Contains(put[0].Body, `"reason":"v2"`) {
		t.Fatalf("downtime update: %+v", put)
	}
	if post := fs.find("POST", "/api/default/oncall/ownership"); len(post) != 1 || !strings.Contains(post[0].Body, `"team_id":"T1"`) {
		t.Fatalf("rule create by teamRef: %+v", post)
	}
	if len(fs.find("DELETE", "/api/default/oncall/teams/T1/members")) != 0 {
		t.Fatal("the member read from the Secret must be kept")
	}
	fs.requests = nil
	if _, _, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--dry-run"); err != nil || len(fs.writes()) != 0 {
		t.Fatalf("dry run wrote %+v", fs.writes())
	}
	raw := writeFile(t, "r.json", `{"name":"x","stream_name":"s","detection_function":"count"}`)
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", raw); err == nil || !strings.Contains(stderr, "cannot tell which kind") {
		t.Fatalf("raw enterprise files are not detected: %v %s", err, stderr)
	}
}

func TestRegistryOrderAndDefaultExport(t *testing.T) {
	var names []string
	last := 0
	for _, k := range crdKinds {
		if k.order <= last {
			t.Fatalf("crdKinds is not sorted by order at %s", k.kind)
		}
		last = k.order
		names = append(names, k.name)
	}
	want := "stream,regex-pattern,stream-pattern-association,template,destination,function,folder,oncall-team,oncall-ownership-rule," +
		"incident-integration,alert,composite-alert,slo,anomaly-alert,pipeline,dashboard,saved-view,synthetic,downtime"
	// Kinds other files register may sit anywhere in between; these keep their relative order.
	rest := names
	for _, w := range strings.Split(want, ",") {
		for len(rest) > 0 && rest[0] != w {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			t.Fatalf("apply order:\n%s\nwant, in this order\n%s", strings.Join(names, ","), want)
		}
	}
	defaults, explicitOnly := allKindNames(), 0
	for _, k := range crdKinds {
		if !k.defaultExport {
			explicitOnly++
		}
	}
	if strings.Contains(strings.Join(defaults, ","), "incident-integration") || len(defaults) != len(crdKinds)-explicitOnly {
		t.Fatalf("default kinds: %v", defaults)
	}
	if kindOrder(secretKind) <= kindOrder(kindOf("downtime")) {
		t.Fatal("a kind the CLI does not manage sorts last")
	}
	for _, bad := range []crdKind{{kind: "Alert", name: "x", plural: "xs", order: 1}, {kind: "X", name: "x", plural: "xs", order: 100}, {kind: "X"}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("registerCRDKind(%+v) must panic", bad)
				}
			}()
			registerCRDKind(bad)
		}()
	}
}

func TestRequireYesBlocksOrgWideApply(t *testing.T) {
	saved := append([]crdKind(nil), crdKinds...)
	t.Cleanup(func() { crdKinds = saved })
	created := 0
	registerCRDKind(crdKind{kind: "OrgThing", name: "org-thing", plural: "org-things", order: 50, orgWide: true,
		plan: func(p *planner, doc manifestDoc) (*objectPlan, error) {
			return &objectPlan{label: "org-thing/x", create: func(ctx context.Context) error { created++; return nil }}, nil
		}})
	fs, srv := newFakeServer(t)
	file := writeFile(t, "o.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OrgThing\nmetadata: {name: x}\nspec: {}\n")
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err == nil || !strings.Contains(stderr, "applying org-thing/x changes the whole organization; pass --yes to confirm") || created != 0 || len(fs.writes()) != 0 {
		t.Fatalf("without --yes: %v %q created=%d", err, stderr, created)
	}
	if _, _, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--dry-run"); err != nil || created != 0 {
		t.Fatalf("a dry run needs no --yes and writes nothing: %v", err)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--yes"); err != nil || created != 1 {
		t.Fatalf("with --yes: %v %s created=%d", err, stderr, created)
	}
	if err := requireYes(false, "deleting x"); err == nil || err.Error() != "deleting x; pass --yes to confirm" {
		t.Fatalf("requireYes: %v", err)
	}
}

func TestRegisteredCommandsAttach(t *testing.T) {
	for _, path := range [][]string{{"anomaly-alert", "get"}, {"downtime", "move"}, {"regex-pattern", "associate"}, {"oncall", "team", "get"}, {"incident-integration", "rotate"}} {
		cmd, _, err := rootCmd.Find(path)
		if err != nil || cmd.Name() != path[len(path)-1] {
			t.Fatalf("%v is not in the tree: %v", path, err)
		}
	}
	for _, path := range [][]string{{"anomaly-alert", "get"}, {"oncall", "team", "get"}, {"regex-pattern", "get"}, {"incident-integration", "get"}} {
		cmd, _, _ := rootCmd.Find(path)
		if cmd.Flags().Lookup("config-ref") == nil {
			t.Fatalf("%v has no -o crd flags", path)
		}
	}
	saved := registeredCommands
	t.Cleanup(func() { registeredCommands = saved })
	registeredCommands = nil
	registerCommand("nope", newAnomalyCmd)
	defer func() {
		if recover() == nil {
			t.Fatal("an unknown parent must panic")
		}
	}()
	addRegisteredCommands(rootCmd)
}

func TestSecretInputAndTokenFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "s")
	if err := os.WriteFile(p, []byte("hunter2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if v, err := readSecretInput(p, false); err != nil || v != "hunter2" {
		t.Fatalf("file: %q %v", v, err)
	}
	if _, err := readSecretInput(p, true); err == nil {
		t.Fatal("file and stdin together must fail")
	}
	if _, err := readSecretInput("", false); err == nil {
		t.Fatal("no source must fail")
	}
	empty := filepath.Join(dir, "e")
	_ = os.WriteFile(empty, []byte("\n"), 0o600)
	if _, err := readSecretInput(empty, false); err == nil {
		t.Fatal("an empty secret must fail")
	}
	tok := filepath.Join(dir, "tok")
	if err := os.WriteFile(tok, []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeTokenFile(tok, "new", false); err == nil {
		t.Fatal("an existing file is not overwritten without force")
	}
	if err := writeTokenFile(tok, "new", true); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(tok)
	data, _ := os.ReadFile(tok)
	if info.Mode().Perm() != 0o600 || string(data) != "new\n" {
		t.Fatalf("forced write: %v %q", info.Mode(), data)
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(`{}`), &body); err != nil {
		t.Fatal(err)
	}
}

func TestExportReferencesFollowCollisionSuffixes(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/oncall/teams", []interface{}{map[string]interface{}{"id": "T1", "name": "ops_a", "timezone": "UTC"},
		map[string]interface{}{"id": "T2", "name": "ops-a", "timezone": "UTC"}})
	for _, id := range []string{"T1", "T2"} {
		fs.json("GET /api/default/oncall/teams/"+id+"/members", []interface{}{})
		fs.json("GET /api/default/oncall/teams/"+id+"/schedule", nil)
		fs.json("GET /api/default/oncall/teams/"+id+"/policy", map[string]interface{}{"rungs": []interface{}{}, "destinations": []interface{}{}, "ladder_is_generated": true})
		fs.json("GET /api/default/oncall/teams/"+id+"/channel", map[string]interface{}{"destinations": []string{}, "source": "team"})
	}
	fs.json("GET /api/default/oncall/ownership", []interface{}{map[string]interface{}{"id": "R1", "team_id": "T2", "dimensions": map[string]string{"service": "payments"}}})
	stdout, stderr, err := runCLI(t, srv.URL, "export", "--kind", "oncall-team,oncall-ownership-rule")
	if err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	teams, teamRef := map[string]string{}, ""
	for _, text := range strings.Split(stdout, "\n---\n") {
		var doc struct {
			Kind     string
			Metadata struct{ Name string }
			Spec     struct{ Name, TeamRef string }
		}
		if err := k8syaml.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatalf("%v:\n%s", err, text)
		}
		if doc.Spec.TeamRef != "" {
			teamRef = doc.Spec.TeamRef
		} else {
			teams[doc.Metadata.Name] = doc.Spec.Name
		}
	}
	if len(teams) != 2 || teams[teamRef] != "ops-a" {
		t.Fatalf("the rule's teamRef %q must name the document of team ops-a; teams %v\n%s", teamRef, teams, stdout)
	}
}

func TestExportNamingTheDefaultKindsFailsOnAMissingFeature(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /config", map[string]string{"build_type": "opensource"})
	fs.json("GET /api/default/streams", map[string]interface{}{"list": []interface{}{}})
	if _, stderr, _ := runCLI(t, srv.URL, "export"); !strings.Contains(stderr, "skipping regex-patterns") {
		t.Fatalf("a plain export must skip a kind the server lacks: %s", stderr)
	}
	_, stderr, err := runCLI(t, srv.URL, "export", "--kind", strings.Join(allKindNames(), ","))
	if err == nil || strings.Contains(stderr, "skipping") || !strings.Contains(stderr, "Failed to export regex-patterns") {
		t.Fatalf("--kind naming the default kinds must fail on the first missing feature: %v %s", err, stderr)
	}
}
