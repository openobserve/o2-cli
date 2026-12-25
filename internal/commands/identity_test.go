package commands

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Token values the fake server hands out; no output may contain "token-value" unless a flag asked for it
const (
	fakeUserToken     = "fake-user-token-value"
	fakeSAToken       = "fake-sa-token-value"
	fakeSANewToken    = "fake-sa-new-token-value"
	fakeSARotated     = "fake-sa-rotated-token-value"
	fakeIngestToken   = "fake-ingest-token-value-abcd"
	fakeIngestDefault = "fake-ingest-default-token-value"
	fakeIngestNew     = "fake-ingest-new-token-value"
	fakePassword      = "fake-password-value"
)

// identityRoutes serves users, service accounts, ingestion tokens, roles, groups and resources as an Enterprise server with OpenFGA does
func identityRoutes(fs *fakeServer, build string) {
	fs.json("GET /config", map[string]string{"build_type": build})
	fs.json("GET /api/default/users", map[string]interface{}{"data": []interface{}{
		map[string]interface{}{"email": "jane@example.com", "first_name": "Jane", "role": "admin", "token": fakeUserToken, "created_at": 1},
		map[string]interface{}{"email": "root@example.com", "role": "root", "created_at": 1}}})
	fs.json("GET /api/default/users/roles", []interface{}{map[string]string{"label": "Admin", "value": "admin"}, map[string]string{"label": "Editor", "value": "editor"}})
	fs.json("GET /api/staging/users/roles", []interface{}{map[string]string{"label": "Admin", "value": "admin"}})
	for _, route := range []string{"POST /api/default/users", "PUT /api/default/users/jane@example.com", "DELETE /api/default/users/jane@example.com",
		"POST /api/staging/users/jane@example.com", "PUT /api/default/users/ci@example.com", "DELETE /api/default/service_accounts/ci@example.com",
		"PATCH /api/default/ingestion-tokens/collectors", "PATCH /api/default/ingestion-tokens/new", "POST /api/default/roles", "PUT /api/default/roles/readers",
		"PUT /api/default/roles/fresh", "DELETE /api/default/roles/readers", "POST /api/default/groups", "PUT /api/default/groups/sre", "PUT /api/default/groups/fresh",
		"DELETE /api/default/groups/sre", "PUT /api/default/users/new@example.com"} {
		fs.json(route, map[string]interface{}{"code": 200})
	}
	fs.json("GET /api/default/users/jane@example.com/roles", []string{"readers"})
	fs.json("GET /api/default/users/ci@example.com/roles", []string{"readers"})
	fs.json("GET /api/default/service_accounts", map[string]interface{}{"data": []interface{}{
		map[string]interface{}{"email": "ci@example.com", "first_name": "CI", "role": "service_account", "token": fakeSAToken, "created_at": 1},
		map[string]interface{}{"email": "root@example.com", "first_name": "Self", "token": fakeSAToken, "created_at": 1},
		map[string]interface{}{"email": "system@example.com", "is_system": true, "token": fakeSAToken, "created_at": 1}}})
	fs.json("POST /api/default/service_accounts", map[string]string{"user": "new@example.com", "token": fakeSANewToken})
	fs.routes["PUT /api/default/service_accounts/ci@example.com"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		if r.URL.Query().Get("rotateToken") == "true" {
			_ = json.NewEncoder(w).Encode(map[string]string{"user": "ci@example.com", "token": fakeSARotated})
			return
		}
		_, _ = w.Write([]byte(`{"code":200}`))
	}
	fs.json("GET /api/default/ingestion-tokens", map[string]interface{}{"data": []interface{}{
		map[string]interface{}{"name": "default", "token": fakeIngestDefault, "is_default": true, "enabled": true},
		map[string]interface{}{"name": "collectors", "token": fakeIngestToken, "description": "d", "enabled": true}}})
	fs.json("POST /api/default/ingestion-tokens", map[string]interface{}{"data": map[string]interface{}{"name": "new", "token": fakeIngestNew, "enabled": true}})
	fs.json("GET /api/default/roles", []string{"readers", "writers"})
	fs.json("GET /api/default/roles/readers/permissions", []map[string]string{{"object": "stream:_all_default", "permission": "AllowList"}, {"object": "stream:app", "permission": "AllowGet"}})
	fs.json("GET /api/default/roles/readers/users", []string{"jane@example.com"})
	fs.json("GET /api/default/roles/writers/permissions", []map[string]string{})
	fs.json("GET /api/default/roles/writers/users", []string{})
	fs.json("GET /api/default/groups", []string{"sre"})
	fs.json("GET /api/default/groups/sre", map[string]interface{}{"name": "sre", "users": []string{"jane@example.com"}, "roles": []string{"readers"}})
	fs.json("GET /api/default/resources", []map[string]interface{}{{"key": "stream", "display_name": "Streams", "order": 1, "has_entities": true}})
}

// identityWrites are the commands that change the server, each with --yes
var identityWrites = [][]string{
	{"user", "create", "--email", "new@example.com", "--role", "admin", "--password-file", "PWFILE", "--yes"},
	{"user", "update", "jane@example.com", "--role", "editor", "--yes"},
	{"user", "delete", "jane@example.com", "--yes"},
	{"user", "add-to-org", "jane@example.com", "staging", "--role", "admin", "--yes"},
	{"service-account", "create", "--email", "new@example.com", "--yes"},
	{"service-account", "update", "ci@example.com", "--first-name", "Pipeline", "--yes"},
	{"service-account", "delete", "ci@example.com", "--yes"},
	{"service-account", "rotate-token", "ci@example.com", "--show-token", "--yes"},
	{"ingestion-token", "create", "--name", "new", "--yes"},
	{"ingestion-token", "disable", "collectors", "--yes"},
	{"ingestion-token", "enable", "collectors", "--yes"},
	{"role", "create", "fresh", "--permission", "stream=AllowGet", "--yes"},
	{"role", "update", "readers", "--add-permission", "dashboard=AllowGet", "--yes"},
	{"role", "delete", "readers", "--yes"},
	{"group", "create", "fresh", "--user", "a@example.com", "--yes"},
	{"group", "update", "sre", "--add-user", "b@example.com", "--yes"},
	{"group", "delete", "sre", "--yes"},
}

// writeArgs is a write command with PWFILE filled in, and without --yes when yes is false
func writeArgs(args []string, pwFile string, yes bool) []string {
	var out []string
	for _, a := range args {
		switch {
		case a == "PWFILE":
			out = append(out, pwFile)
		case a == "--yes" && !yes:
		default:
			out = append(out, a)
		}
	}
	return out
}

func TestIdentityWritesSendNothingWithoutYes(t *testing.T) {
	pw := writeFile(t, "pw", fakePassword)
	for _, args := range identityWrites {
		fs, srv := newFakeServer(t)
		identityRoutes(fs, "enterprise")
		_, stderr, err := runCLI(t, srv.URL, writeArgs(args, pw, false)...)
		if err == nil || !strings.Contains(stderr, "pass --yes to confirm") || len(fs.requests) != 0 {
			t.Errorf("%v without --yes: err=%v requests=%d %s", args, err, len(fs.requests), stderr)
		}
	}
}

func TestIdentityWritesSendTheRightRequests(t *testing.T) {
	pw := writeFile(t, "pw", fakePassword)
	want := [][]string{
		{"POST", "/api/default/users", `"password":"` + fakePassword + `"`},
		{"PUT", "/api/default/users/jane@example.com", `"role":"editor"`},
		{"DELETE", "/api/default/users/jane@example.com", ""},
		{"POST", "/api/staging/users/jane@example.com", `"role":"admin"`},
		{"POST", "/api/default/service_accounts", `"email":"new@example.com"`},
		{"PUT", "/api/default/service_accounts/ci@example.com", `"first_name":"Pipeline"`},
		{"DELETE", "/api/default/service_accounts/ci@example.com", ""},
		{"PUT", "/api/default/service_accounts/ci@example.com", "{}"},
		{"POST", "/api/default/ingestion-tokens", `"name":"new"`},
		{"PATCH", "/api/default/ingestion-tokens/collectors", `"enabled":false`},
		{"PATCH", "/api/default/ingestion-tokens/collectors", `"enabled":true`},
		{"PUT", "/api/default/roles/fresh", `"object":"stream:_all_default"`},
		{"PUT", "/api/default/roles/readers", `"add":[{"object":"dashboard:_all_default","permission":"AllowGet"}]`},
		{"DELETE", "/api/default/roles/readers", ""},
		{"PUT", "/api/default/groups/fresh", `"add_users":["a@example.com"]`},
		{"PUT", "/api/default/groups/sre", `"add_users":["b@example.com"]`},
		{"DELETE", "/api/default/groups/sre", ""},
	}
	for i, args := range identityWrites {
		fs, srv := newFakeServer(t)
		identityRoutes(fs, "enterprise")
		stdout, stderr, err := runCLI(t, srv.URL, writeArgs(args, pw, true)...)
		if err != nil {
			t.Errorf("%v: %v %s", args, err, stderr)
			continue
		}
		writes := fs.writes()
		last := writes[len(writes)-1]
		if last.Method != want[i][0] || last.Path != want[i][1] || !strings.Contains(last.Body, want[i][2]) {
			t.Errorf("%v sent %s %s %s; want %v", args, last.Method, last.Path, last.Body, want[i])
		}
		if out := stdout + stderr; strings.Contains(out, fakePassword) || (strings.Contains(out, "token-value") && args[len(args)-2] != "--show-token") {
			t.Errorf("%v printed a credential: %s", args, out)
		}
	}
}

func TestIdentityReadOnlySendsNoWrite(t *testing.T) {
	pw := writeFile(t, "pw", fakePassword)
	for _, args := range identityWrites {
		fs, srv := newFakeServer(t)
		identityRoutes(fs, "enterprise")
		_, stderr, err := runCLI(t, srv.URL, append(writeArgs(args, pw, true), "--read-only")...)
		if err == nil || len(fs.writes()) != 0 || strings.Count(strings.TrimSpace(stderr), "\n") != 0 {
			t.Errorf("%v --read-only: err=%v writes=%v stderr=%q", args, err, fs.writes(), stderr)
		}
	}
}

func TestIdentityTokensStayHiddenUnlessAsked(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	for _, args := range [][]string{
		{"user", "list", "-o", "json"}, {"user", "list"}, {"user", "get", "Jane@example.com", "-o", "json"},
		{"service-account", "list", "-o", "json"}, {"service-account", "list"}, {"service-account", "get", "ci@example.com"},
		{"service-account", "get", "ci@example.com", "-o", "yaml"}, {"ingestion-token", "list", "-o", "json"}, {"ingestion-token", "list"},
		{"ingestion-token", "get", "collectors"}, {"ingestion-token", "get", "collectors", "-o", "crd"}, {"service-account", "get", "ci@example.com", "-o", "crd"},
		{"service-account", "create", "--email", "new@example.com", "--yes"}, {"ingestion-token", "create", "--name", "new", "--yes"},
	} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err != nil || strings.Contains(stdout+stderr, "token-value") {
			t.Errorf("%v: err=%v output=%s %s", args, err, stdout, stderr)
		}
	}
	stdout, _, err := runCLI(t, srv.URL, "ingestion-token", "list", "-o", "json")
	var list []map[string]interface{}
	if err != nil || json.Unmarshal([]byte(stdout), &list) != nil || len(list) != 2 || list[0]["token"] != "****abcd" {
		t.Fatalf("masked list: %v %s", err, stdout)
	}
	stdout, _, err = runCLI(t, srv.URL, "service-account", "list", "-o", "json")
	if err != nil || strings.Contains(stdout, `"token"`) {
		t.Fatalf("service account list carries a token field: %v %s", err, stdout)
	}
	if stdout, _, err := runCLI(t, srv.URL, "ingestion-token", "get", "collectors", "--show-token"); err != nil || stdout != fakeIngestToken+"\n" {
		t.Fatalf("--show-token prints only the token: %v %q", err, stdout)
	}
	file := filepath.Join(t.TempDir(), "ci.token")
	if stdout, _, err := runCLI(t, srv.URL, "service-account", "get", "ci@example.com", "--token-file", file); err != nil || stdout != "" {
		t.Fatalf("--token-file: %v %q", err, stdout)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != fakeSAToken+"\n" {
		t.Fatalf("token file: %v %q", err, data)
	}
}

func TestPasswordsAreRefusedThroughFlags(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	for _, args := range [][]string{
		{"user", "create", "--email", "new@example.com", "--role", "admin", "--password", fakePassword, "--yes"},
		{"user", "update", "jane@example.com", "--password", fakePassword, "--yes"},
	} {
		_, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, "never taken from a flag") || strings.Contains(stderr, fakePassword) {
			t.Errorf("%v: %v %s", args, err, stderr)
		}
	}
	if _, stderr, err := runCLI(t, srv.URL, "user", "create", "--email", "new@example.com", "--role", "admin", "--yes"); err == nil || !strings.Contains(stderr, "--password-file or --password-stdin") {
		t.Errorf("a create without a password: %v %s", err, stderr)
	}
	if len(fs.requests) != 0 {
		t.Fatalf("a refused password sent %d requests", len(fs.requests))
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.WriteString(fakePassword + "\n")
	_ = w.Close()
	saved := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = saved })
	if _, stderr, err := runCLI(t, srv.URL, "user", "update", "jane@example.com", "--password-stdin", "--yes"); err != nil {
		t.Fatalf("--password-stdin: %v %s", err, stderr)
	}
	put := fs.find("PUT", "/api/default/users/jane@example.com")
	if len(put) != 1 || !strings.Contains(put[0].Body, `"new_password":"`+fakePassword+`"`) || !strings.Contains(put[0].Body, `"change_password":true`) || strings.Contains(put[0].Body, `"role"`) {
		t.Fatalf("password update body: %+v", put)
	}
}

func TestUserRolesAreCheckedBeforeAnyWrite(t *testing.T) {
	pw := writeFile(t, "pw", fakePassword)
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "opensource")
	cases := []struct {
		args []string
		msg  string
	}{
		{[]string{"user", "create", "--email", "n@example.com", "--role", "viewer", "--password-file", pw, "--yes"}, "not a built-in role this server offers (admin, editor)"},
		{[]string{"user", "create", "--email", "n@example.com", "--role", "admin", "--custom-role", "x", "--password-file", pw, "--yes"}, "Custom roles requires OpenObserve Enterprise"},
		{[]string{"user", "update", "root@example.com", "--custom-role", "x", "--yes"}, "role 'root' is not a built-in role"},
		{[]string{"service-account", "create", "--email", "n@example.com", "--custom-role", "x", "--yes"}, "Custom roles requires OpenObserve Enterprise"},
		{[]string{"user", "add-to-org", "jane@example.com", "staging", "--role", "editor", "--yes"}, "not a built-in role this server offers (admin)"},
	}
	for _, tc := range cases {
		_, stderr, err := runCLI(t, srv.URL, tc.args...)
		if err == nil || !strings.Contains(stderr, tc.msg) {
			t.Errorf("%v: %v %s", tc.args, err, stderr)
		}
	}
	if w := fs.writes(); len(w) != 0 {
		t.Fatalf("refused updates sent %v", w)
	}
	fs2, srv2 := newFakeServer(t)
	identityRoutes(fs2, "enterprise")
	if _, stderr, err := runCLI(t, srv2.URL, "user", "update", "jane@example.com", "--custom-role", "readers", "--custom-role", "writers", "--yes"); err != nil {
		t.Fatalf("custom roles on Enterprise: %v %s", err, stderr)
	}
	put := fs2.find("PUT", "/api/default/users/jane@example.com")
	if len(put) != 1 || !strings.Contains(put[0].Body, `"role":"admin"`) || !strings.Contains(put[0].Body, `"custom_role":["readers","writers"]`) {
		t.Fatalf("custom roles travel with the current role: %+v", put)
	}
	if _, _, err := runCLI(t, srv2.URL, "user", "update", "jane@example.com", "--clear-custom-roles", "--yes"); err != nil {
		t.Fatal(err)
	}
	if put := fs2.find("PUT", "/api/default/users/jane@example.com"); !strings.Contains(put[1].Body, `"custom_role":[]`) {
		t.Fatalf("--clear-custom-roles sends an empty list: %+v", put)
	}
}

func TestRoleAndGroupUpdatesSendOnlyTheDelta(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	_, stderr, err := runCLI(t, srv.URL, "role", "update", "readers", "--add-permission", "stream=AllowList", "--add-permission", "dashboard:d1=AllowGet",
		"--remove-permission", "stream:app=AllowGet", "--remove-permission", "alert=AllowAll", "--add-user", "Jane@example.com", "--add-user", "bob@example.com",
		"--remove-user", "jane@example.com", "--remove-user", "nobody@example.com", "--yes")
	if err != nil {
		t.Fatalf("%v %s", err, stderr)
	}
	put := fs.find("PUT", "/api/default/roles/readers")
	var body map[string]interface{}
	if len(put) != 1 || json.Unmarshal([]byte(put[0].Body), &body) != nil {
		t.Fatalf("role update: %+v", put)
	}
	got, _ := json.Marshal(body)
	want := `{"add":[{"object":"dashboard:d1","permission":"AllowGet"}],"add_users":["bob@example.com"],"remove":[{"object":"stream:app","permission":"AllowGet"}],"remove_users":["jane@example.com"]}`
	if string(got) != want {
		t.Fatalf("role delta:\n%s\nwant\n%s", got, want)
	}
	if _, stderr, err := runCLI(t, srv.URL, "role", "update", "readers", "--add-permission", "stream=AllowList", "--yes"); err != nil || !strings.Contains(stderr, "already matches") || len(fs.find("PUT", "/api/default/roles/readers")) != 1 {
		t.Fatalf("a change the role already has must send nothing: %v %s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "group", "update", "sre", "--add-user", "JANE@example.com", "--add-user", "b@example.com", "--remove-role", "readers", "--remove-role", "writers", "--add-role", "writers", "--yes"); err != nil {
		t.Fatalf("%v %s", err, stderr)
	}
	gput := fs.find("PUT", "/api/default/groups/sre")
	if len(gput) != 1 || gput[0].Body != `{"add_users":["b@example.com"],"add_roles":["writers"],"remove_roles":["readers"]}` {
		t.Fatalf("group delta: %+v", gput)
	}
}

func TestIdentityNamesAreValidatedLocally(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	for _, args := range [][]string{
		{"role", "create", "bad-name", "--yes"}, {"role", "update", "bad name", "--add-user", "a@example.com", "--yes"}, {"role", "get", "a.b"},
		{"group", "create", "bad-name", "--yes"}, {"group", "delete", "x:y", "--yes"}, {"ingestion-token", "create", "--name", "bad name", "--yes"},
		{"role", "create", "ok", "--permission", "stream=AllowEverything", "--yes"}, {"role", "create", "ok", "--permission", "stream", "--yes"},
		{"service-account", "create", "--email", "not-an-email", "--yes"},
	} {
		if _, _, err := runCLI(t, srv.URL, args...); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	if len(fs.requests) != 0 {
		t.Fatalf("invalid names sent %d requests", len(fs.requests))
	}
}

func TestServiceAccountSelfAndSecretYAML(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	for _, args := range [][]string{
		{"service-account", "rotate-token", "ROOT@example.com", "--show-token", "--yes"},
		{"service-account", "delete", "root@example.com", "--yes"},
		{"user", "delete", "root@example.com", "--yes"},
		{"service-account", "rotate-token", "ci@example.com", "--yes"},
	} {
		if _, stderr, err := runCLI(t, srv.URL, args...); err == nil || (!strings.Contains(stderr, "--self") && !strings.Contains(stderr, "so the new one is not lost")) {
			t.Errorf("%v: %v %s", args, err, stderr)
		}
	}
	if len(fs.requests) != 0 {
		t.Fatalf("refused self changes sent %d requests", len(fs.requests))
	}
	dir := t.TempDir()
	secret := filepath.Join(dir, "ci-secret.yaml")
	stdout, stderr, err := runCLI(t, srv.URL, "service-account", "rotate-token", "ci@example.com", "--secret-yaml", secret, "--secret-namespace", "obs", "--yes")
	if err != nil || strings.Contains(stdout+stderr, "token-value") {
		t.Fatalf("rotate --secret-yaml: %v %s %s", err, stdout, stderr)
	}
	data, err := os.ReadFile(secret)
	info, _ := os.Stat(secret)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("secret file: %v %v", err, info)
	}
	for _, want := range []string{"kind: Secret", "name: ci-example-com", "namespace: obs", "username: ci@example.com", "token: " + fakeSARotated} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("secret lacks %q:\n%s", want, data)
		}
	}
	before := len(fs.requests)
	if _, stderr, err := runCLI(t, srv.URL, "service-account", "rotate-token", "ci@example.com", "--secret-yaml", secret, "--yes"); err == nil || !strings.Contains(stderr, "--force") || len(fs.requests) != before {
		t.Fatalf("an existing secret file must stop the rotation before it is sent: %v %s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "service-account", "rotate-token", "root@example.com", "--self", "--show-token", "--yes"); err == nil || !strings.Contains(stderr, "not found") {
		t.Fatalf("--self passes the guard: %v %s", err, stderr)
	}
}

func TestIdentityEditionErrors(t *testing.T) {
	oss, ossSrv := newFakeServer(t)
	oss.json("GET /config", map[string]string{"build_type": "opensource"})
	notSupported := func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`"Not Supported"`))
	}
	for _, route := range []string{"GET /api/default/roles", "GET /api/default/groups", "GET /api/default/resources"} {
		oss.routes[route] = notSupported
	}
	ent, entSrv := newFakeServer(t)
	ent.json("GET /config", map[string]string{"build_type": "enterprise"})
	for route, msg := range map[string]string{"GET /api/default/roles": "Failed to list roles", "GET /api/default/groups": "Failed to list groups"} {
		body := `{"code":500,"message":"` + msg + `"}`
		ent.routes[route] = func(w http.ResponseWriter, _ *http.Request, _ string) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(body))
		}
	}
	for _, args := range [][]string{{"role", "list"}, {"group", "list"}, {"resources", "list"}, {"role", "create", "x", "--yes"}} {
		if _, stderr, err := runCLI(t, ossSrv.URL, args...); err == nil || !strings.Contains(stderr, "requires OpenObserve Enterprise") || strings.Count(strings.TrimSpace(stderr), "\n") != 0 {
			t.Errorf("open source %v: %v %q", args, err, stderr)
		}
	}
	for _, args := range [][]string{{"role", "list"}, {"group", "get", "sre"}, {"group", "create", "x", "--yes"}} {
		if _, stderr, err := runCLI(t, entSrv.URL, args...); err == nil || !strings.Contains(stderr, "O2_OPENFGA_ENABLED is not true") {
			t.Errorf("Enterprise without OpenFGA %v: %v %q", args, err, stderr)
		}
	}
	if len(oss.writes())+len(ent.writes()) != 0 {
		t.Fatal("an edition error must come before any write")
	}
}

func TestIdentityExportCarriesNoTokenAndRoundTrips(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	dir := t.TempDir()
	if _, stderr, err := runCLI(t, srv.URL, "export", "--kind", "ingestion-token,service-account,role,group", "--dir", dir); err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	count := 0
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), "token-value") || strings.Contains(string(data), "default") && strings.Contains(path, "ingestion-tokens") {
			t.Errorf("%s carries a token or the default token:\n%s", path, data)
		}
		count++
		return nil
	})
	if err != nil || count != 6 {
		t.Fatalf("exported %d files (want collectors, ci, root, readers, writers, sre): %v", count, err)
	}
	roleDoc, _ := os.ReadFile(filepath.Join(dir, "roles", "readers.yaml"))
	if !strings.Contains(string(roleDoc), "object: stream\n") || !strings.Contains(string(roleDoc), "object: stream:app") {
		t.Fatalf("role export:\n%s", roleDoc)
	}
	stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", dir, "--crd")
	if err != nil || strings.Count(stdout, "no differences") != 6 {
		t.Fatalf("diff of an export: %v\n%s%s", err, stdout, stderr)
	}
	if plain, _, err := runCLI(t, srv.URL, "export", "--kind", "alert,service-account"); err != nil && strings.Contains(plain, "token-value") {
		t.Fatalf("export leaks: %v", err)
	}
	if strings.Contains(strings.Join(allKindNames(), ","), "role") {
		t.Fatal("identity kinds are exported only when named")
	}
}

func TestApplyOrgWideIdentityKindsNeedYes(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	file := writeFile(t, "id.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveRole
metadata: {name: fresh-role}
spec:
  configRef: {name: x}
  name: fresh
  permissions: [{object: stream, permission: AllowGet}]
  users: [A@example.com]
---
apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveGroup
metadata: {name: fresh-group}
spec:
  configRef: {name: x}
  name: fresh
  roleRefs: [fresh-role]
  roles: [readers]
---
apiVersion: openobserve.ai/v1alpha1
kind: IngestionToken
metadata: {name: new}
spec: {configRef: {name: x}, name: new, enabled: false}
---
apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveServiceAccount
metadata: {name: ci}
spec: {configRef: {name: x}, email: ci@example.com, firstName: Pipeline}
`)
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	for _, label := range []string{"ingestion-token/new", "service-account/ci@example.com", "role/fresh", "group/fresh", "pass --yes to confirm"} {
		if err == nil || !strings.Contains(stderr, label) {
			t.Fatalf("without --yes, %s is not named: %v %s", label, err, stderr)
		}
	}
	if len(fs.writes()) != 0 {
		t.Fatalf("apply without --yes wrote %v", fs.writes())
	}
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err == nil || strings.Contains(stderr, "--yes") || len(fs.writes()) != 0 {
		t.Fatalf("diff needs no --yes and writes nothing: %v %s", err, stderr)
	}
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd", "--yes")
	if err != nil {
		t.Fatalf("apply --yes: %v %s %s", err, stdout, stderr)
	}
	if put := fs.find("PUT", "/api/default/roles/fresh"); len(put) != 1 || !strings.Contains(put[0].Body, `"object":"stream:_all_default"`) || !strings.Contains(put[0].Body, `"add_users":["a@example.com"]`) {
		t.Fatalf("role create: %+v", put)
	}
	if put := fs.find("PUT", "/api/default/groups/fresh"); len(put) != 1 || !strings.Contains(put[0].Body, `"add_roles":["fresh","readers"]`) {
		t.Fatalf("group roleRefs: %+v", put)
	}
	if patch := fs.find("PATCH", "/api/default/ingestion-tokens/new"); len(patch) != 1 || patch[0].Body != `{"enabled":false}` {
		t.Fatalf("disabled token: %+v", patch)
	}
	if put := fs.find("PUT", "/api/default/service_accounts/ci@example.com"); len(put) != 1 || !strings.Contains(put[0].Body, `"first_name":"Pipeline"`) {
		t.Fatalf("service account update: %+v", put)
	}
	if strings.Contains(stdout+stderr, "token-value") {
		t.Fatalf("apply printed a token: %s %s", stdout, stderr)
	}
	self := writeFile(t, "self.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveServiceAccount\nmetadata: {name: me}\nspec: {configRef: {name: x}, email: root@example.com, firstName: Changed}\n")
	before := len(fs.writes())
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", self, "--crd", "--yes"); err == nil || !strings.Contains(stderr, "the account the CLI signs in with") || len(fs.writes()) != before {
		t.Fatalf("apply must refuse the profile's own account: %v %s", err, stderr)
	}
	missing := writeFile(t, "g.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveGroup\nmetadata: {name: g}\nspec: {configRef: {name: x}, name: sre, roleRefs: [nope]}\n")
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", missing, "--crd"); err == nil || !strings.Contains(stderr, "roleRefs names 'nope'") {
		t.Fatalf("an unresolved roleRef: %v %s", err, stderr)
	}
}

func TestIdentityReadCommands(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"user", "get", "jane@example.com"}, "Custom roles: readers"},
		{[]string{"user", "roles"}, "editor"},
		{[]string{"role", "list"}, "writers"},
		{[]string{"role", "get", "readers", "-o", "json"}, `"object": "stream:app"`},
		{[]string{"role", "get", "readers", "-o", "crd"}, "kind: OpenObserveRole"},
		{[]string{"role", "permissions", "readers"}, "stream:_all_default"},
		{[]string{"role", "users", "readers"}, "jane@example.com"},
		{[]string{"group", "get", "sre", "-o", "crd"}, "kind: OpenObserveGroup"},
		{[]string{"group", "list"}, "sre"},
		{[]string{"resources", "list"}, "Streams"},
		{[]string{"ingestion-token", "get", "collectors", "-o", "crd"}, "kind: IngestionToken"},
	}
	for _, tc := range cases {
		stdout, stderr, err := runCLI(t, srv.URL, tc.args...)
		if err != nil || !strings.Contains(stdout, tc.want) {
			t.Errorf("%v: %v want %q in %s %s", tc.args, err, tc.want, stdout, stderr)
		}
	}
	if len(fs.writes()) != 0 {
		t.Fatalf("reads wrote %v", fs.writes())
	}
	if _, stderr, err := runCLI(t, srv.URL, "role", "get", "nope"); err == nil || !strings.Contains(stderr, "role 'nope' not found") {
		t.Fatalf("missing role: %v %s", err, stderr)
	}
}

func TestServiceAccountGetRefusesAMaskedToken(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "opensource")
	fs.json("GET /api/default/service_accounts", map[string]interface{}{"data": []interface{}{map[string]interface{}{"email": "ci@example.com", "token": "abcd********"}}})
	stdout, stderr, err := runCLI(t, srv.URL, "service-account", "get", "ci@example.com", "--show-token")
	if err == nil || stdout != "" || !strings.Contains(stderr, "lists only a masked token") {
		t.Fatalf("a masked token must not be printed as one: %v %q %q", err, stdout, stderr)
	}
}

func TestRotateTokenChecksTheOutputPathBeforeRotating(t *testing.T) {
	dir := t.TempDir()
	readOnly := filepath.Join(dir, "ro")
	if err := os.Mkdir(readOnly, 0o500); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--token-file", filepath.Join(dir, "missing", "ci.token")},
		{"--token-file", dir, "--force"},
		{"--secret-yaml", filepath.Join(dir, "missing", "ci.yaml")},
		{"--token-file", filepath.Join(readOnly, "ci.token")},
	} {
		if os.Geteuid() == 0 && strings.HasPrefix(args[1], readOnly) {
			continue
		}
		fs, srv := newFakeServer(t)
		identityRoutes(fs, "enterprise")
		full := append([]string{"service-account", "rotate-token", "ci@example.com", "--yes"}, args...)
		if _, stderr, err := runCLI(t, srv.URL, full...); err == nil || !strings.Contains(stderr, "cannot write") || len(fs.requests) != 0 {
			t.Fatalf("%v: the rotation must be refused before any request: %v %s requests %+v", args, err, stderr, fs.requests)
		}
	}
}

func TestTokenAndSecretFilesMustDiffer(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(dir, "existing")
	if err := os.WriteFile(existing, []byte("keep\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	hard := filepath.Join(dir, "hard")
	if err := os.Link(existing, hard); err != nil {
		t.Fatal(err)
	}
	pairs := [][2]string{
		{filepath.Join(dir, "token"), dir + "/./token"},
		{filepath.Join(dir, "token"), dir + "/sub/../token"},
		{filepath.Join(link, "token"), filepath.Join(dir, "token")},
		{existing, filepath.Join(link, "existing")},
		{existing, hard},
	}
	if _, err := os.Stat(filepath.Join(dir, "EXISTING")); err == nil {
		pairs = append(pairs, [2]string{filepath.Join(dir, "token"), filepath.Join(dir, "TOKEN")})
	}
	for _, pair := range pairs {
		fs, srv := newFakeServer(t)
		identityRoutes(fs, "enterprise")
		_, stderr, err := runCLI(t, srv.URL, "service-account", "rotate-token", "ci@example.com", "--yes", "--force", "--token-file", pair[0], "--secret-yaml", pair[1])
		if err == nil || !strings.Contains(stderr, "must name different files") || len(fs.requests) != 0 {
			t.Fatalf("%v: the rotation must be refused before any request: %v %s, sent %+v", pair, err, stderr, fs.requests)
		}
	}
	if _, err := os.Lstat(filepath.Join(dir, "token")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the check left a file behind: %v", err)
	}
	if data, _ := os.ReadFile(existing); string(data) != "keep\n" {
		t.Fatalf("the check changed an existing file: %q", data)
	}
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	token, secret := filepath.Join(dir, "ci.token"), filepath.Join(link, "ci.yaml")
	if _, stderr, err := runCLI(t, srv.URL, "service-account", "rotate-token", "ci@example.com", "--yes", "--token-file", token, "--secret-yaml", secret); err != nil {
		t.Fatalf("different files: %v %s", err, stderr)
	}
	tok, _ := os.ReadFile(token)
	yaml, _ := os.ReadFile(secret)
	if string(tok) != fakeSARotated+"\n" || !strings.Contains(string(yaml), "kind: Secret") {
		t.Fatalf("token file %q, secret %q", tok, yaml)
	}
}

func TestTokenFileProbeOpensTheExactPath(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{
		{"--token-file", dir + "/absent/../ci.token"},
		{"--secret-yaml", dir + "/absent/../ci.yaml"},
	} {
		fs, srv := newFakeServer(t)
		identityRoutes(fs, "enterprise")
		full := append([]string{"service-account", "rotate-token", "ci@example.com", "--yes"}, args...)
		if _, stderr, err := runCLI(t, srv.URL, full...); err == nil || !strings.Contains(stderr, "cannot write") || len(fs.requests) != 0 {
			t.Fatalf("%v: the rotation must be refused before any request: %v %s, sent %+v", args, err, stderr, fs.requests)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Fatalf("the probe left %v behind", entries)
	}
}

func TestDiffTrimsRoleAndGroupMemberEmails(t *testing.T) {
	fs, srv := newFakeServer(t)
	identityRoutes(fs, "enterprise")
	manifest := `apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveRole
metadata: {name: readers}
spec:
  configRef: {name: x}
  name: readers
  permissions: [{object: stream, permission: AllowList}, {object: "stream:app", permission: AllowGet}]
  users: [" Jane@example.com "]
---
apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveGroup
metadata: {name: sre}
spec:
  configRef: {name: x}
  name: sre
  roles: [readers]
  users: [" jane@example.com"]
`
	stdout, stderr, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "id.yaml", manifest), "--crd")
	if ExitCode(err) != 0 || stdout != "role/readers: no differences\ngroup/sre: no differences\n" {
		t.Fatalf("emails are compared trimmed and lowercased, as OpenObserve keeps them: exit %d\n%s\n%s", ExitCode(err), stdout, stderr)
	}
	other := strings.Replace(strings.Replace(manifest, `[" Jane@example.com "]`, `["bob@example.com"]`, 1), `[" jane@example.com"]`, `[]`, 1)
	stdout, stderr, err = runCLI(t, srv.URL, "diff", "-f", writeFile(t, "other.yaml", other), "--crd")
	want := "role/readers: 1 difference\n  ~ spec.users.0: server \"jane@example.com\", file \"bob@example.com\"\n" +
		"group/sre: 1 difference\n  ~ spec.users: server [\"jane@example.com\"], file []\n"
	if ExitCode(err) != 1 || stdout != want {
		t.Fatalf("other members and an empty list differ: exit %d\n%s\nwant:\n%s\n%s", ExitCode(err), stdout, want, stderr)
	}
}
