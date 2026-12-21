package commands

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// fakeKeyMaterial is the cipher key material tests write, built at run time; no output, export or error may contain it
var fakeKeyMaterial = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("o2 test material ", 4)))

// fakeServerMask is how the server masks the stored key, keeping its first and last characters
var fakeServerMask = fakeKeyMaterial[:9] + "*****" + fakeKeyMaterial[len(fakeKeyMaterial)-9:]

// fakeFleetValue is the enrollment token value the fake server returns on create and in its list
const fakeFleetValue = "o2ft_fake-enrollment-value"

// orgAdminRoutes serves the organization and platform admin routes as an Enterprise server answers them
func orgAdminRoutes(fs *fakeServer) {
	fs.json("GET /config", map[string]string{"build_type": "enterprise"})
	fs.json("GET /api/default/settings", map[string]interface{}{"data": map[string]interface{}{"scrape_interval": 15, "trace_id_field_name": "trace_id",
		"enable_streaming_search": false, "claim_parser_function": "", "cross_links": []interface{}{}, "streaming_aggregation_enabled": true}})
	fs.json("POST /api/default/settings", map[string]interface{}{"code": 200})
	fs.json("PUT /api/default/rename", map[string]interface{}{"name": "new"})
	policy := map[string]interface{}{"min_length": 15, "require_digit": true, "apply_to_root": false, "future_field": "kept",
		"lockout": map[string]interface{}{"threshold": 5, "start_secs": 60, "backoff": "exponential"}}
	fs.json("GET /api/_meta/settings/password_policy", policy)
	fs.json("PUT /api/_meta/settings/password_policy", map[string]interface{}{"policy": policy, "users_flagged": 2})
	fs.json("GET /api/v2/default/alert_calibration/config", map[string]interface{}{"enabled": true, "frequency_minutes": 1440, "window_minutes": 43200})
	fs.json("PUT /api/v2/default/alert_calibration/config", map[string]interface{}{})
	fs.json("GET /api/default/oncall/teams", []interface{}{map[string]interface{}{"id": "T1", "name": "team", "timezone": "UTC"}})
	fs.json("GET /api/default/oncall/routing/config", map[string]interface{}{"default_team_id": "T1", "default_team_name": "team"})
	fs.json("PUT /api/default/oncall/routing/config", map[string]interface{}{})
	key := map[string]interface{}{"name": "k1", "key": map[string]interface{}{"mechanism": map[string]interface{}{"type": "simple", "simple_algorithm": "aes-256-siv"},
		"store": map[string]interface{}{"type": "local", "local": fakeServerMask}}}
	fs.json("GET /api/default/cipher_keys", map[string]interface{}{"keys": []interface{}{key}})
	fs.json("GET /api/default/cipher_keys/k1", key)
	fs.json("POST /api/default/cipher_keys", map[string]interface{}{"code": 200})
	fs.json("PUT /api/default/cipher_keys/k1", map[string]interface{}{"code": 200})
	fs.json("DELETE /api/default/cipher_keys/k1", map[string]interface{}{"code": 200})
	fleet := map[string]interface{}{"id": "F1", "name": "edge", "state": map[string]interface{}{"desired": map[string]interface{}{"config": "c1", "version": 1}},
		"settings": map[string]interface{}{"heartbeat_interval_secs": 45}}
	builtin := map[string]interface{}{"id": "default", "name": "default", "state": map[string]interface{}{"desired": nil}, "settings": map[string]interface{}{}}
	fs.json("GET /api/default/fleet/fleets", map[string]interface{}{"total": 2, "items": []interface{}{builtin, fleet}})
	fs.json("GET /api/default/fleet/fleets/F1", fleet)
	fs.json("POST /api/default/fleet/fleets", map[string]interface{}{"id": "F2", "name": "new"})
	fs.json("PATCH /api/default/fleet/fleets/F1", map[string]interface{}{})
	fs.json("DELETE /api/default/fleet/fleets/F1", map[string]interface{}{})
	fs.json("PUT /api/default/fleet/fleets/F1/settings", map[string]interface{}{})
	fs.json("PUT /api/default/fleet/fleets/F1/desired", map[string]interface{}{})
	fs.json("PUT /api/default/fleet/fleets/F2/desired", map[string]interface{}{})
	cfg := map[string]interface{}{"id": "c1", "description": "d", "latest_version": 1}
	fs.json("GET /api/default/fleet/configs", map[string]interface{}{"total": 1, "items": []interface{}{cfg}})
	fs.json("GET /api/default/fleet/configs/c1", map[string]interface{}{"id": "c1", "description": "d", "latest_version": 1, "draft": nil,
		"versions": []interface{}{map[string]interface{}{"version": 1, "author": "a@example.com", "message": "v1", "live": false}}})
	fs.json("GET /api/default/fleet/configs/c1/versions/1", map[string]interface{}{"yaml": "receivers: {}\n"})
	fs.json("POST /api/default/fleet/configs", map[string]interface{}{"id": "c2"})
	fs.json("POST /api/default/fleet/configs/validate", map[string]interface{}{"issues": map[string]interface{}{}})
	fs.json("POST /api/default/fleet/configs/c1/versions", map[string]interface{}{"version": 2})
	fs.json("DELETE /api/default/fleet/configs/c1", map[string]interface{}{})
	token := map[string]interface{}{"id": "K1", "name": "tok", "prefix": "o2ft_fake", "fleet": map[string]interface{}{"id": "F1"}, "revoked": false, "token": fakeFleetValue}
	fs.json("GET /api/default/fleet/tokens", map[string]interface{}{"total": 1, "items": []interface{}{token}})
	fs.json("POST /api/default/fleet/tokens", token)
	fs.json("POST /api/default/fleet/tokens/K1/revoke", token)
	fs.json("GET /api/default/fleet/settings", map[string]interface{}{"target_collector_version": nil, "restricted_components": []string{},
		"fleet_defaults": map[string]interface{}{"heartbeat_interval_secs": 30, "offline_heartbeats": 3}})
	fs.json("PUT /api/default/fleet/settings", map[string]interface{}{})
	fs.json("GET /api/_meta/ratelimit/api_modules", []string{"Alerts", "Streams"})
	fs.json("GET /api/_meta/ratelimit/module_list", map[string]interface{}{"Alerts": map[string]interface{}{"create": 0, "list": 5}})
	fs.json("GET /api/_meta/ratelimit/role_list", map[string]interface{}{"Alerts": map[string]interface{}{"create": 0}})
	fs.json("PUT /api/_meta/ratelimit/update", map[string]interface{}{"code": 200})
}

// orgAdminWrites are the write commands of this file, each complete but for --yes
func orgAdminWrites(t *testing.T) [][]string {
	keyFile := writeFile(t, "key.b64", fakeKeyMaterial+"\n")
	policy := writeFile(t, "policy.json", `{"min_length": 12, "lockout": {"threshold": 50}}`)
	rules := writeFile(t, "rules.json", `{"Alerts": {"create": 10}}`)
	collector := writeFile(t, "c.yaml", "receivers: {}\n")
	fleetSettings := writeFile(t, "fs.json", `{"fleet_defaults": {"heartbeat_interval_secs": 60}}`)
	overrides := writeFile(t, "o.json", `{"heartbeat_interval_secs": 60}`)
	return [][]string{
		{"organization", "rename", "new"},
		{"org-settings", "set", "--set", "scrape_interval=30"},
		{"password-policy", "set", "-f", policy},
		{"alert", "calibration", "set", "--frequency-minutes", "720"},
		{"oncall", "routing", "set", "--team", "team"},
		{"oncall", "routing", "set", "--clear"},
		{"cipher-key", "create", "k2", "--key-file", keyFile},
		{"cipher-key", "update", "k1", "--key-file", keyFile},
		{"cipher-key", "delete", "k1"},
		{"fleet", "create", "new", "--config-id", "c1"},
		{"fleet", "update", "edge", "--name", "edge2", "--settings-file", overrides},
		{"fleet", "delete", "edge"},
		{"fleet", "config", "create", "c2", "-f", collector},
		{"fleet", "config", "publish", "c1", "-f", collector, "--message", "m"},
		{"fleet", "config", "delete", "c1"},
		{"fleet", "token", "create", "tok", "--fleet", "edge"},
		{"fleet", "token", "revoke", "K1"},
		{"fleet", "settings", "set", "-f", fleetSettings},
		{"ratelimit", "update", "-f", rules},
	}
}

func TestOrgAdminCommandsSendTheRightRequests(t *testing.T) {
	writes := orgAdminWrites(t)
	cases := []struct {
		args         []string
		method, path string
		body         []string
	}{
		{writes[0], "PUT", "/api/default/rename", []string{`"new_name":"new"`}},
		{writes[1], "POST", "/api/default/settings", []string{`{"scrape_interval":30}`}},
		{writes[2], "PUT", "/api/_meta/settings/password_policy", []string{`"min_length":12`, `"threshold":50`, `"start_secs":60`, `"future_field":"kept"`, `"require_digit":true`}},
		{writes[3], "PUT", "/api/v2/default/alert_calibration/config", []string{`"frequency_minutes":720`, `"window_minutes":43200`, `"enabled":true`}},
		{writes[4], "PUT", "/api/default/oncall/routing/config", []string{`{"default_team_id":"T1"}`}},
		{writes[5], "PUT", "/api/default/oncall/routing/config", []string{`{}`}},
		{writes[6], "POST", "/api/default/cipher_keys", []string{`"name":"k2"`, `"local":"` + fakeKeyMaterial + `"`, `"simple_algorithm":"aes-256-siv"`}},
		{writes[7], "PUT", "/api/default/cipher_keys/k1", []string{`"name":"k1"`, `"type":"local"`}},
		{writes[8], "DELETE", "/api/default/cipher_keys/k1", nil},
		{writes[9], "PUT", "/api/default/fleet/fleets/F2/desired", []string{`"config":"c1"`, `"version":1`}},
		{writes[10], "PUT", "/api/default/fleet/fleets/F1/settings", []string{`"heartbeat_interval_secs":60`, `"gate":null`}},
		{writes[10], "PATCH", "/api/default/fleet/fleets/F1", []string{`{"name":"edge2"}`}},
		{writes[11], "DELETE", "/api/default/fleet/fleets/F1", nil},
		{writes[12], "POST", "/api/default/fleet/configs", []string{`"id":"c2"`, `"yaml":"receivers: {}\n"`}},
		{writes[13], "POST", "/api/default/fleet/configs/c1/versions", []string{`"message":"m"`}},
		{writes[14], "DELETE", "/api/default/fleet/configs/c1", nil},
		{writes[15], "POST", "/api/default/fleet/tokens", []string{`"fleet":"F1"`, `"name":"tok"`}},
		{writes[16], "POST", "/api/default/fleet/tokens/K1/revoke", nil},
		{writes[17], "PUT", "/api/default/fleet/settings", []string{`"heartbeat_interval_secs":60`, `"offline_heartbeats":3`, `"restricted_components":[]`}},
		{writes[18], "PUT", "/api/_meta/ratelimit/update", []string{`{"Alerts":{"create":10}}`}},
	}
	for _, tc := range cases {
		fs, srv := newFakeServer(t)
		orgAdminRoutes(fs)
		args := append(append([]string(nil), tc.args...), "--yes")
		_, stderr, err := runCLI(t, srv.URL, args...)
		if err != nil {
			t.Fatalf("%v: %v (%s)", args, err, stderr)
		}
		got := fs.find(tc.method, tc.path)
		if len(got) != 1 {
			t.Fatalf("%v: %d %s %s; writes %+v", args, len(got), tc.method, tc.path, fs.writes())
		}
		for _, want := range tc.body {
			if !strings.Contains(got[0].Body, want) {
				t.Fatalf("%v: body %s lacks %s", args, got[0].Body, want)
			}
		}
	}
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	if _, stderr, err := runCLI(t, srv.URL, "ratelimit", "update", "-f", writeFile(t, "r.json", `{"Alerts":{"list":3}}`), "--role", "editor", "--global", "--interval", "minute", "--yes"); err != nil {
		t.Fatalf("role update: %v %s", err, stderr)
	}
	if got := fs.find("PUT", "/api/_meta/ratelimit/update"); len(got) != 1 || got[0].Query != "interval=minute&org_id=global_rules&update_type=role&user_role=editor" {
		t.Fatalf("role update query: %+v", got)
	}
}

func TestOrgAdminWritesNeedYes(t *testing.T) {
	for _, args := range orgAdminWrites(t) {
		fs, srv := newFakeServer(t)
		orgAdminRoutes(fs)
		_, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, "pass --yes to confirm") || len(fs.writes()) != 0 {
			t.Fatalf("%v without --yes: %v %q writes %+v", args, err, stderr, fs.writes())
		}
	}
}

func TestRateLimitUpdateRefusesMissingThresholds(t *testing.T) {
	for name, body := range map[string]string{
		"blank threshold":       "Alerts:\n  create:\n",
		"null threshold":        `{"Alerts": {"create": null, "list": 5}}`,
		"null module":           `{"Alerts": null}`,
		"empty module":          `{"Alerts": {}, "Streams": {"list": 5}}`,
		"module not an object":  `{"Alerts": 10}`,
		"threshold as a string": `{"Alerts": {"create": "10"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			fs, srv := newFakeServer(t)
			orgAdminRoutes(fs)
			_, _, err := runCLI(t, srv.URL, "ratelimit", "update", "-f", writeFile(t, "r.yaml", body), "--yes")
			if err == nil || len(fs.writes()) != 0 {
				t.Fatalf("want the file refused before any write, got %v, writes %+v", err, fs.writes())
			}
		})
	}
}

func TestOrgAdminReadOnlyBlocksEveryWrite(t *testing.T) {
	collector := writeFile(t, "c.yaml", "receivers: {}\n")
	writes := append(orgAdminWrites(t), []string{"fleet", "config", "validate", "-f", collector})
	for _, args := range writes {
		fs, srv := newFakeServer(t)
		orgAdminRoutes(fs)
		withYes := append(append([]string(nil), args...), "--read-only")
		if args[2] != "validate" {
			withYes = append(withYes, "--yes")
		}
		_, stderr, err := runCLI(t, srv.URL, withYes...)
		if err == nil || !strings.Contains(stderr, "read-only") || len(fs.writes()) != 0 {
			t.Fatalf("%v under --read-only: %v %q writes %+v", withYes, err, stderr, fs.writes())
		}
	}
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	for _, args := range [][]string{{"org-settings", "get"}, {"password-policy", "get"}, {"alert", "calibration", "get"}, {"oncall", "routing", "get"},
		{"cipher-key", "list"}, {"cipher-key", "get", "k1"}, {"fleet", "list"}, {"fleet", "get", "edge"}, {"fleet", "config", "list"},
		{"fleet", "config", "get", "c1", "--yaml"}, {"fleet", "config", "versions", "c1"}, {"fleet", "token", "list"}, {"fleet", "settings", "get"},
		{"ratelimit", "modules"}, {"ratelimit", "list"}, {"ratelimit", "roles", "--role", "editor"}} {
		if _, stderr, err := runCLI(t, srv.URL, append(args, "--read-only")...); err != nil {
			t.Fatalf("%v under --read-only: %v %s", args, err, stderr)
		}
	}
	if len(fs.writes()) != 0 {
		t.Fatalf("reads sent writes %+v", fs.writes())
	}
}

func TestPasswordPolicyTargetsMetaOnly(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	policy := writeFile(t, "p.yaml", "min_length: 12\n")
	stdout, stderr, err := runCLI(t, srv.URL, "password-policy", "set", "-f", policy, "--org", "acme", "--yes")
	if err != nil {
		t.Fatalf("set: %v %s", err, stderr)
	}
	for _, r := range fs.requests {
		if r.Path != "/api/_meta/settings/password_policy" {
			t.Fatalf("password policy sent %s %s; only _meta may be used", r.Method, r.Path)
		}
	}
	if len(fs.find("GET", "/api/_meta/settings/password_policy")) != 2 || !strings.Contains(stdout, "min_length") {
		t.Fatalf("set must read the policy before and after the write: %+v\n%s", fs.requests, stdout)
	}
	if strings.Count(stderr, "whole OpenObserve instance") != 1 || !strings.Contains(stderr, "flagged 2 users") {
		t.Fatalf("set must warn once that the change is instance-wide and report flagged users: %q", stderr)
	}
}

func TestCipherKeyMaterialNeverShown(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	// A 400 that quotes the request must not quote the key either.
	fs.routes["POST /api/default/cipher_keys"] = func(w http.ResponseWriter, _ *http.Request, body string) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":400,"message":"failed to decode the key ` + fakeKeyMaterial + `"}`))
	}
	keyFile := writeFile(t, "key", fakeKeyMaterial)
	var all strings.Builder
	for _, args := range [][]string{{"cipher-key", "list"}, {"cipher-key", "list", "-o", "json"}, {"cipher-key", "get", "k1", "-o", "yaml"},
		{"cipher-key", "get", "k1"}, {"cipher-key", "create", "k2", "--key-file", keyFile, "--yes"}, {"cipher-key", "create", "k2", "--key-file", keyFile},
		{"export", "--kind", "org-settings,alert-calibration-config,oncall-routing-config,fleet-settings,fleet-config,fleet"}} {
		stdout, stderr, _ := runCLI(t, srv.URL, args...)
		all.WriteString(stdout + stderr)
	}
	if out := all.String(); strings.Contains(out, fakeKeyMaterial) || strings.Contains(out, fakeServerMask) || strings.Contains(out, fakeKeyMaterial[len(fakeKeyMaterial)-9:]) {
		t.Fatalf("key material reached the output:\n%s", out)
	}
	if !strings.Contains(all.String(), `"local": "[redacted]"`) {
		t.Fatalf("list -o json must show the redacted field:\n%s", all.String())
	}
	if _, stderr, err := runCLI(t, srv.URL, "export", "--kind", "cipher-key"); err == nil || !strings.Contains(stderr, "unknown kind") {
		t.Fatalf("cipher keys must not be exportable: %v %s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "cipher-key", "create", "k3", "--key", "x", "--yes"); err == nil || !strings.Contains(stderr, "unknown flag") {
		t.Fatalf("key material must not be accepted from a flag: %v %s", err, stderr)
	}
}

func TestFleetTokenOnlyWhenAsked(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	for _, args := range [][]string{{"fleet", "token", "list"}, {"fleet", "token", "list", "-o", "json"}, {"fleet", "token", "list", "-o", "yaml", "--fleet", "edge"},
		{"fleet", "token", "create", "tok", "--yes"}, {"fleet", "token", "revoke", "K1", "--yes"}, {"export", "--kind", "fleet,fleet-config,fleet-settings"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, stderr)
		}
		if strings.Contains(stdout+stderr, fakeFleetValue) {
			t.Fatalf("%v printed the token:\n%s\n%s", args, stdout, stderr)
		}
	}
	stdout, stderr, _ := runCLI(t, srv.URL, "fleet", "token", "create", "tok", "--yes")
	if stdout != "" || !strings.Contains(stderr, "token withheld; pass --show-token or --token-file") {
		t.Fatalf("withheld: %q %q", stdout, stderr)
	}
	if stdout, _, _ := runCLI(t, srv.URL, "fleet", "token", "create", "tok", "--show-token", "--yes"); stdout != fakeFleetValue+"\n" {
		t.Fatalf("--show-token: %q", stdout)
	}
	file := filepath.Join(t.TempDir(), "tok")
	if _, stderr, err := runCLI(t, srv.URL, "fleet", "token", "create", "tok", "--token-file", file, "--yes"); err != nil {
		t.Fatalf("--token-file: %v %s", err, stderr)
	}
	info, err := os.Stat(file)
	data, _ := os.ReadFile(file)
	if err != nil || info.Mode().Perm() != 0o600 || string(data) != fakeFleetValue+"\n" {
		t.Fatalf("token file: %v %v", err, info)
	}
	before := len(fs.find("POST", "/api/default/fleet/tokens"))
	if _, _, err := runCLI(t, srv.URL, "fleet", "token", "create", "tok", "--token-file", file, "--yes"); err == nil || len(fs.find("POST", "/api/default/fleet/tokens")) != before {
		t.Fatal("an existing token file must refuse the create before the request")
	}
}

func TestOrgSettingsSetSendsOnlyTheGivenKeys(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	file := writeFile(t, "s.yaml", "traceIdFieldName: traceId\ncrossLinks:\n  - {name: trace, url: 'https://example.com/{trace_id}', fields: [trace_id]}\n")
	if _, stderr, err := runCLI(t, srv.URL, "org-settings", "set", "-f", file, "--set", "enable_streaming_search=true", "--yes"); err != nil {
		t.Fatalf("set: %v %s", err, stderr)
	}
	var body map[string]interface{}
	posts := fs.find("POST", "/api/default/settings")
	if len(posts) != 1 || json.Unmarshal([]byte(posts[0].Body), &body) != nil {
		t.Fatalf("posts: %+v", posts)
	}
	keys := make([]string, 0, len(body))
	for k := range body {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "cross_links,enable_streaming_search,trace_id_field_name" ||
		!strings.Contains(posts[0].Body, `"fields":[{"name":"trace_id"}]`) {
		t.Fatalf("body %s; only the given keys may be sent, in the API shape", posts[0].Body)
	}
	for _, bad := range [][]string{{"--set", "streaming_aggregation_enabled=false"}, {"--set", "nope=1"}, {"--set", "scrape_interval=x"}, {}} {
		if _, _, err := runCLI(t, srv.URL, append([]string{"org-settings", "set", "--yes"}, bad...)...); err == nil {
			t.Fatalf("%v must be refused", bad)
		}
	}
	if len(fs.find("POST", "/api/default/settings")) != 1 {
		t.Fatal("a refused set reached the server")
	}
}

func TestOrgKindsExportOnlyWhenNamedAndApplyNeedsYes(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	orgAdminRoutes(fs)
	for _, k := range []string{"org-settings", "alert-calibration-config", "oncall-routing-config", "fleet-settings", "fleet-config", "fleet"} {
		if kind := kindOf(k); kind.defaultExport || !kind.orgWide {
			t.Fatalf("%s must be exported only when named and applied only with --yes", k)
		}
	}
	if strings.Contains(strings.Join(allKindNames(), ","), "fleet") || strings.Contains(strings.Join(allKindNames(), ","), "org-settings") {
		t.Fatalf("a plain export must leave the org kinds out: %v", allKindNames())
	}
	dir := t.TempDir()
	if _, stderr, err := runCLI(t, srv.URL, "export", "--kind", "org-settings,alert-calibration-config,oncall-routing-config,fleet-settings,fleet-config,fleet,oncall-team", "--dir", dir); err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(dir, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	settings := read("org-settings/org-settings-default.yaml")
	if !strings.Contains(settings, "managementPolicy: Observe # Observe only reads") || strings.Contains(settings, "streamingAggregation") || strings.Contains(settings, "claimParserFunction") {
		t.Fatalf("org settings export:\n%s", settings)
	}
	if r := read("oncall-routing-configs/oncall-routing-default.yaml"); !strings.Contains(r, "defaultTeamRef: team") {
		t.Fatalf("routing names the exported team by ref:\n%s", r)
	}
	if f := read("fleets/edge.yaml"); !strings.Contains(f, "fleetConfigRef: c1") || !strings.Contains(f, "heartbeatIntervalSecs: 45") {
		t.Fatalf("fleet export:\n%s", f)
	}
	if c := read("fleet-configs/c1.yaml"); !strings.Contains(c, "configId: c1") || !strings.Contains(c, "receivers: {}") {
		t.Fatalf("fleet config export:\n%s", c)
	}
	for _, kind := range []string{"org-settings", "alert-calibration-configs", "fleet-settings", "fleet-configs"} {
		if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", filepath.Join(dir, kind), "--crd"); err != nil {
			t.Fatalf("diff of the exported %s: %v %s", kind, err, stderr)
		}
	}
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", dir, "--crd"); err != nil {
		t.Fatalf("diff of the whole export: %v %s", err, stderr)
	}
	changed := writeFile(t, "c.yaml", strings.Replace(settings, "scrapeInterval: 15", "scrapeInterval: 30", 1))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", changed, "--crd"); err == nil || !strings.Contains(stderr, "changes the whole organization; pass --yes to confirm") {
		t.Fatalf("apply without --yes: %v %s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", changed, "--crd", "--yes"); err == nil || !strings.Contains(stderr, "managementPolicy is Observe") {
		t.Fatalf("apply of an Observe singleton must not write: %v %s", err, stderr)
	}
	if len(fs.writes()) != 0 {
		t.Fatalf("writes %+v", fs.writes())
	}
	enforce := writeFile(t, "e.yaml", strings.Replace(strings.Replace(settings, "scrapeInterval: 15", "scrapeInterval: 30", 1), "managementPolicy: Observe", "managementPolicy: Enforce", 1))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", enforce, "--crd", "--yes"); err != nil {
		t.Fatalf("apply --yes: %v %s", err, stderr)
	}
	if posts := fs.find("POST", "/api/default/settings"); len(posts) != 1 || !strings.Contains(posts[0].Body, `"scrape_interval":30`) {
		t.Fatalf("apply wrote %+v", fs.writes())
	}
}

func TestOrgAdminEditionErrors(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /config", map[string]string{"build_type": "opensource"})
	notSupported := func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`"Not Supported"`))
	}
	for _, route := range []string{"GET /api/default/cipher_keys", "GET /api/_meta/ratelimit/api_modules", "GET /api/default/fleet/fleets"} {
		fs.routes[route] = notSupported
	}
	// An open source server has no on-call routes and answers 404 without a JSON message.
	for _, route := range []string{"GET /api/default/oncall/routing/config", "GET /api/default/fleet/settings"} {
		fs.routes[route] = func(w http.ResponseWriter, _ *http.Request, _ string) { w.WriteHeader(http.StatusNotFound) }
	}
	for _, args := range [][]string{{"password-policy", "get"}, {"alert", "calibration", "get"}, {"oncall", "routing", "get"}, {"cipher-key", "list"},
		{"fleet", "list"}, {"fleet", "settings", "get"}, {"ratelimit", "modules"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || stdout != "" || strings.Count(stderr, "\n") != 1 || !strings.Contains(stderr, "requires OpenObserve Enterprise") {
			t.Fatalf("%v on open source: %v %q %q", args, err, stdout, stderr)
		}
	}
	fs2, srv2 := newFakeServer(t)
	fs2.json("GET /config", map[string]string{"build_type": "enterprise"})
	fs2.routes["GET /api/default/cipher_keys"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"code":403,"message":"Cipher keys are not enabled"}`))
	}
	fs2.routes["PUT /api/default/fleet/settings"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"code":503,"message":"fleet management is disabled"}`))
	}
	fs2.json("GET /api/default/fleet/settings", map[string]interface{}{"restricted_components": []string{}, "fleet_defaults": map[string]interface{}{}})
	if _, stderr, err := runCLI(t, srv2.URL, "cipher-key", "list"); err == nil || !strings.Contains(stderr, "switched off on this OpenObserve server (O2_CIPHER_KEYS_ENABLED is false)") {
		t.Fatalf("cipher keys off: %v %q", err, stderr)
	}
	file := writeFile(t, "f.json", `{"restricted_components": ["debug"]}`)
	if _, stderr, err := runCLI(t, srv2.URL, "fleet", "settings", "set", "-f", file, "--yes"); err == nil || !strings.Contains(stderr, "O2_FLEET_ENABLED is false") {
		t.Fatalf("fleet off: %v %q", err, stderr)
	}
}

func TestOrgAdminCommandsAttach(t *testing.T) {
	for _, path := range [][]string{{"organization", "rename"}, {"alert", "calibration", "set"}, {"oncall", "routing", "set"}, {"org-settings", "set"},
		{"password-policy", "set"}, {"cipher-key", "update"}, {"fleet", "config", "validate"}, {"fleet", "token", "revoke"}, {"fleet", "settings", "set"},
		{"ratelimit", "update"}} {
		cmd, rest, err := rootCmd.Find(path)
		if err != nil || len(rest) != 0 || cmd.Name() != path[len(path)-1] {
			t.Fatalf("%v: %v %v %v", path, cmd, rest, err)
		}
	}
	for _, path := range [][]string{{"fleet", "get"}, {"org-settings", "get"}} {
		cmd, _, _ := rootCmd.Find(path)
		if cmd.Flags().Lookup("config-ref") == nil {
			t.Fatalf("%v takes -o crd and needs --config-ref", path)
		}
	}
}

func TestFleetConfigCredentialsWithheld(t *testing.T) {
	secret := strings.Repeat("s3cr", 5)
	collector := "extensions:\n  bearertokenauth:\n    token: " + secret + "\nexporters:\n  otlphttp:\n    endpoint: https://example.com/a\n" +
		"    headers:\n      X-Org-Key: " + secret + "\n      X-Ref-Token: ${env:REF}\n"
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	fs.json("GET /api/default/fleet/configs/c1/versions/1", map[string]interface{}{"yaml": collector})
	fs.json("GET /api/default/fleet/configs/c1", map[string]interface{}{"id": "c1", "description": "d", "latest_version": 1,
		"draft": map[string]interface{}{"yaml": collector}, "versions": []interface{}{}})
	var shown strings.Builder
	for _, args := range [][]string{{"fleet", "config", "get", "c1", "--yaml"}, {"fleet", "config", "get", "c1", "-o", "json"}, {"fleet", "config", "get", "c1"},
		{"export", "--kind", "fleet-config"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, stderr)
		}
		shown.WriteString(stdout + stderr)
	}
	if out := shown.String(); strings.Contains(out, secret) || !strings.Contains(out, "REDACTED_BY_O2_EXPORT") || !strings.Contains(out, "${env:REF}") ||
		!strings.Contains(out, "credential not exported") {
		t.Fatalf("credentials shown or placeholder missing:\n%s", out)
	}
	if stdout, _, err := runCLI(t, srv.URL, "fleet", "config", "get", "c1", "--yaml", "--show-secrets"); err != nil || stdout != collector {
		t.Fatalf("--show-secrets: %v %q", err, stdout)
	}
	redacted, _, _ := runCLI(t, srv.URL, "fleet", "config", "get", "c1", "--yaml")
	file := writeFile(t, "c.yaml", redacted)
	for _, args := range [][]string{{"fleet", "config", "publish", "c1", "-f", file, "--yes"}, {"fleet", "config", "create", "c9", "-f", file, "--yes"}} {
		if _, stderr, err := runCLI(t, srv.URL, args...); err == nil || !strings.Contains(stderr, "still holds REDACTED_BY_O2_EXPORT") {
			t.Fatalf("%v: %v %s", args, err, stderr)
		}
	}
	if len(fs.writes()) != 0 {
		t.Fatalf("a placeholder reached the server: %+v", fs.writes())
	}
	export, _, _ := runCLI(t, srv.URL, "export", "--kind", "fleet-config")
	exported := writeFile(t, "fc.yaml", export)
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", exported, "--crd"); err != nil {
		t.Fatalf("diff of the redacted export must keep the server's values: %v %s", err, stderr)
	}
	edited := writeFile(t, "fc2.yaml", strings.Replace(export, "https://example.com/a", "https://example.com/b", 1))
	if stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", edited, "--crd"); err == nil || !strings.Contains(stdout, "endpoint") || strings.Contains(stdout+stderr, secret) {
		t.Fatalf("diff of an edit: %v %s %s", err, stdout, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", edited, "--crd", "--yes"); err != nil {
		t.Fatalf("apply: %v %s", err, stderr)
	}
	posts := fs.find("POST", "/api/default/fleet/configs/c1/versions")
	if len(posts) != 1 || !strings.Contains(posts[0].Body, secret) || strings.Contains(posts[0].Body, "REDACTED") || !strings.Contains(posts[0].Body, "example.com/b") {
		t.Fatalf("publish must carry the server's credentials back: %+v", posts)
	}
	fresh := writeFile(t, "fc3.yaml", strings.Replace(export, "configId: c1", "configId: c9", 1))
	before := len(fs.writes())
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", fresh, "--crd", "--yes"); err == nil || !strings.Contains(stderr, "does not exist yet") || len(fs.writes()) != before {
		t.Fatalf("a new configuration with placeholders must be refused before any write: %v %s", err, stderr)
	}
}

func TestFleetCreateKeepsTheGlobalConfigFlag(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	cfg := writeFile(t, "stage.yaml", "profiles:\n  default:\n    endpoint: "+srv.URL+"\n    username: root@example.com\n    password: secret\n")
	if _, stderr, err := runCLI(t, "", "--config", cfg, "fleet", "create", "new", "--yes"); err != nil {
		t.Fatalf("--config must name the CLI's config file, not a fleet configuration: %v %s", err, stderr)
	}
	if len(fs.find("POST", "/api/default/fleet/fleets")) != 1 || len(fs.find("PUT", "/api/default/fleet/fleets/F2/desired")) != 0 {
		t.Fatalf("want only the fleet created: %+v", fs.writes())
	}
}

func TestFleetCreateRefusesAVersionWithoutAConfiguration(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	if _, _, err := runCLI(t, srv.URL, "fleet", "create", "new", "--config-version", "2", "--yes"); err == nil || !strings.Contains(err.Error(), "--config-version needs --config-id") || len(fs.writes()) != 0 {
		t.Fatalf("want a refusal before any write: %v writes %+v", err, fs.writes())
	}
}

func TestSingletonPolicyMustBeExact(t *testing.T) {
	changes := map[string]string{
		"OrgSettings":            "scrapeInterval: 30",
		"AlertCalibrationConfig": "frequencyMinutes: 60",
		"OncallRoutingConfig":    "defaultTeamId: T2",
		"FleetSettings":          "restrictedComponents: [x]",
	}
	for kind, change := range changes {
		for _, policy := range []string{"observe", "OBSERVE", "enforce", "Enforced", " Enforce"} {
			fs, srv := newFakeServer(t)
			orgAdminRoutes(fs)
			file := writeFile(t, "s.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: "+kind+"\nmetadata:\n  name: s\nspec:\n  configRef:\n    name: c\n  managementPolicy: \""+
				policy+"\"\n  "+change+"\n")
			_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--yes")
			if err == nil || !strings.Contains(stderr, "is not allowed") || len(fs.requests) != 0 {
				t.Errorf("%s with managementPolicy %q must be refused before any request: %v %s, sent %+v", kind, policy, err, stderr, fs.requests)
			}
		}
	}
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	file := writeFile(t, "s.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OrgSettings\nmetadata:\n  name: s\nspec:\n  configRef:\n    name: c\n  scrapeInterval: 30\n")
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--yes"); err != nil || len(fs.find("POST", "/api/default/settings")) != 1 {
		t.Fatalf("an empty managementPolicy is Enforce: %v %s, writes %+v", err, stderr, fs.writes())
	}
}
