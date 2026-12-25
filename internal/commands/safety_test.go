package commands

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openobserve/o2-cli/v2/internal/config"
	o2plan "github.com/openobserve/o2-k8s-operator/v2/pkg/plan"
	"github.com/spf13/viper"
)

func twoOrgServer(t *testing.T) (*fakeServer, string) {
	t.Helper()
	fs, srv := newFakeServer(t)
	fs.json("GET /api/organizations", map[string]interface{}{"data": []map[string]string{
		{"name": "prod", "identifier": "prod"},
		{"name": "stage", "identifier": "stage"},
	}})
	return fs, srv.URL
}

func writesOutside(fs *fakeServer, org string) []recordedRequest {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var out []recordedRequest
	for _, r := range fs.requests {
		if r.Method != http.MethodGet && !strings.HasPrefix(r.Path, "/api/"+org+"/") {
			out = append(out, r)
		}
	}
	return out
}

func TestDestinationUpdateCRDStaysInTargetOrg(t *testing.T) {
	fs, url := twoOrgServer(t)
	fs.json("GET /api/prod/alerts/destinations/foo", map[string]interface{}{"name": "foo", "url": "https://prod", "type": "http"})
	file := writeFile(t, "dest.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveDestination\nmetadata:\n  name: foo\nspec:\n  name: foo\n  type: http\n  url: https://stage\n")

	_, _, err := runCLI(t, url, "destination", "update", "-f", file, "--crd", "--org", "stage")
	if err == nil {
		t.Fatal("update of a destination missing from the target organization must fail")
	}
	if w := writesOutside(fs, "stage"); len(w) != 0 {
		t.Fatalf("update --org stage wrote to another organization: %+v", w)
	}
	if n := len(fs.find(http.MethodPost, "/api/stage/alerts/destinations")); n != 0 {
		t.Fatalf("update must not create a missing destination, got %d creates", n)
	}
}

func TestPipelineUpdateCRDStaysInTargetOrg(t *testing.T) {
	fs, url := twoOrgServer(t)
	fs.json("GET /api/prod/pipelines", map[string]interface{}{"list": []map[string]interface{}{{"pipeline_id": "original", "name": "foo", "version": 3}}})
	fs.json("GET /api/stage/pipelines", map[string]interface{}{"list": []interface{}{}})
	file := writeFile(t, "pipe.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObservePipeline\nmetadata:\n  name: foo\nspec:\n  name: foo\n  source:\n    sourceType: realtime\n    streamName: logs\n    streamType: logs\n")

	_, _, err := runCLI(t, url, "pipeline", "update", "-f", file, "--crd", "--org", "stage")
	if err == nil {
		t.Fatal("update of a pipeline missing from the target organization must fail")
	}
	if w := writesOutside(fs, "stage"); len(w) != 0 {
		t.Fatalf("update --org stage wrote to another organization: %+v", w)
	}
	if n := len(fs.find(http.MethodPost, "/api/stage/pipelines")); n != 0 {
		t.Fatalf("update must not create a missing pipeline, got %d creates", n)
	}
}

func TestDestinationAndPipelineUpdateCRDInTargetOrg(t *testing.T) {
	fs, url := twoOrgServer(t)
	fs.json("GET /api/prod/alerts/destinations/foo", map[string]interface{}{"name": "foo", "url": "https://prod", "type": "http"})
	fs.json("GET /api/stage/alerts/destinations/foo", map[string]interface{}{"name": "foo", "url": "https://stage", "type": "http"})
	fs.json("PUT /api/stage/alerts/destinations/foo", map[string]interface{}{"code": 200})
	fs.json("GET /api/stage/pipelines", map[string]interface{}{"list": []map[string]interface{}{{"pipeline_id": "p1", "name": "foo", "version": 3}}})
	fs.json("PUT /api/stage/pipelines", map[string]interface{}{"code": 200})
	dest := writeFile(t, "dest.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveDestination\nmetadata:\n  name: foo\nspec:\n  name: foo\n  type: http\n  url: https://stage/new\n")
	pipe := writeFile(t, "pipe.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObservePipeline\nmetadata:\n  name: foo\nspec:\n  name: foo\n  source:\n    sourceType: realtime\n    streamName: logs\n    streamType: logs\n")

	if _, stderr, err := runCLI(t, url, "destination", "update", "-f", dest, "--crd", "--org", "stage"); err != nil {
		t.Fatalf("destination update: %v (stderr %q)", err, stderr)
	}
	if _, stderr, err := runCLI(t, url, "pipeline", "update", "-f", pipe, "--crd", "--org", "stage"); err != nil {
		t.Fatalf("pipeline update: %v (stderr %q)", err, stderr)
	}
	if w := writesOutside(fs, "stage"); len(w) != 0 {
		t.Fatalf("update --org stage wrote to another organization: %+v", w)
	}
	puts := fs.find(http.MethodPut, "/api/stage/pipelines")
	if len(fs.find(http.MethodPut, "/api/stage/alerts/destinations/foo")) != 1 || len(puts) != 1 {
		t.Fatalf("expected one in-place update of each, got %v", fs.methods())
	}
	if !strings.Contains(puts[0].Body, `"p1"`) || !strings.Contains(puts[0].Body, `"version":3`) {
		t.Fatalf("pipeline update must keep its ID and version: %s", puts[0].Body)
	}
}

func TestBlankPipelineRefMatchesNothing(t *testing.T) {
	fs, srv := newFakeServer(t)
	// p1 has no alternate id and p2 no pipeline_id, so a blank ref equals one of each pipeline's identifiers.
	fs.json("GET /api/default/pipelines", map[string]interface{}{"list": []map[string]interface{}{
		{"pipeline_id": "p1", "name": "first"}, {"id": "p2", "name": "second"}}})
	fs.json("PUT /api/default/pipelines/p1/enable", map[string]string{})
	fs.json("PUT /api/default/pipelines/p2/enable", map[string]string{})
	for _, cmd := range []string{"pause", "resume"} {
		for _, ref := range []string{"", "  "} {
			_, _, err := runCLI(t, srv.URL, "pipeline", cmd, ref)
			if err == nil || !strings.Contains(err.Error(), "empty") {
				t.Fatalf("pipeline %s %q: want a blank-reference error, got %v", cmd, ref, err)
			}
		}
	}
	if n := fs.methods()[http.MethodPut]; n != 0 {
		t.Fatalf("a blank reference changed %d pipelines", n)
	}
	if len(fs.requests) != 0 {
		t.Fatalf("a blank reference must be refused before any request, sent %d", len(fs.requests))
	}
}

func folderRoutes(fs *fakeServer, folderType string, folders map[string]string) {
	for id, name := range folders {
		f := map[string]string{"folderId": id, "name": name}
		fs.json("GET /api/v2/default/folders/"+folderType+"/"+id, f)
		fs.json("GET /api/v2/default/folders/"+folderType+"/name/"+name, f)
	}
}

func TestDashboardDeleteFileRefusesConflictingFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	folderRoutes(fs, "dashboards", map[string]string{"fprod": "prod", "ftest": "test"})
	fs.routes["GET /api/default/dashboards"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		folder := r.URL.Query().Get("folder")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"dashboards": []map[string]string{
			{"dashboard_id": folder + "-dash", "title": "Overview", "folder_id": folder},
		}})
	}
	fs.json("DELETE /api/default/dashboards/fprod-dash", map[string]string{})
	fs.json("DELETE /api/default/dashboards/ftest-dash", map[string]string{})
	file := writeFile(t, "dash.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveDashboard\nmetadata:\n  name: overview\nspec:\n  title: Overview\n  folderName: prod\n  dashboard:\n    title: Overview\n")

	if _, _, err := runCLI(t, srv.URL, "delete", "dashboard", "-f", file, "--folder", "test"); err == nil {
		t.Fatal("--folder test with a file naming folder prod must be refused")
	}
	if n := fs.methods()["DELETE"]; n != 0 {
		t.Fatalf("conflicting folders still deleted %d dashboards", n)
	}

	if _, stderr, err := runCLI(t, srv.URL, "delete", "dashboard", "-f", file, "--folder", "fprod"); err != nil {
		t.Fatalf("--folder naming the file's folder by ID: %v (stderr %q)", err, stderr)
	}
	if d := fs.find("DELETE", "/api/default/dashboards/fprod-dash"); len(d) != 1 || fs.methods()["DELETE"] != 1 {
		t.Fatalf("expected only the prod dashboard deleted, got %v", fs.methods())
	}
}

func TestAlertDeleteFileKeepsFolderSelector(t *testing.T) {
	cases := []struct{ name, spec string }{
		{"verb-first folderName", "folderName: staging"},
		{"verb-first folderId", "folderId: fstaging"},
		{"resource-first folderName", "folderName: staging"},
		{"resource-first folderId", "folderId: fstaging"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fs, srv := newFakeServer(t)
			folderRoutes(fs, "alerts", map[string]string{"fstaging": "staging", "fprod": "prod"})
			fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []map[string]string{{"folderId": "fstaging", "name": "staging"}, {"folderId": "fprod", "name": "prod"}}})
			fs.routes["GET /api/v2/default/alerts"] = func(w http.ResponseWriter, r *http.Request, _ string) {
				list := []map[string]string{}
				if f := r.URL.Query().Get("folder"); f == "" || f == "fprod" {
					list = append(list, map[string]string{"alert_id": "prod-cpu", "name": "cpu", "folder_id": "fprod"})
				}
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"list": list})
			}
			fs.json("DELETE /api/v2/default/alerts/prod-cpu", map[string]string{})
			file := writeFile(t, "alert.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveAlert\nmetadata:\n  name: cpu\nspec:\n  name: cpu\n  "+tc.spec+"\n")

			args := []string{"delete", "alert", "-f", file}
			if strings.HasPrefix(tc.name, "resource-first") {
				args = []string{"alert", "delete", "-f", file}
			}
			if _, _, err := runCLI(t, srv.URL, args...); err == nil {
				t.Fatal("an alert missing from the file's folder must not be found elsewhere")
			}
			if n := fs.methods()["DELETE"]; n != 0 {
				t.Fatalf("deleted %d alerts outside the file's folder", n)
			}
		})
	}
}

func TestAlertDeleteFileRefusesConflictingFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	folderRoutes(fs, "alerts", map[string]string{"fstaging": "staging", "fprod": "prod"})
	fs.routes["GET /api/v2/default/alerts"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		folder := r.URL.Query().Get("folder")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"list": []map[string]string{{"alert_id": folder + "-cpu", "name": "cpu", "folder_id": folder}}})
	}
	fs.json("DELETE /api/v2/default/alerts/fprod-cpu", map[string]string{})
	fs.json("DELETE /api/v2/default/alerts/fstaging-cpu", map[string]string{})
	file := writeFile(t, "alert.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OpenObserveAlert\nmetadata:\n  name: cpu\nspec:\n  name: cpu\n  folderName: staging\n")

	if _, _, err := runCLI(t, srv.URL, "delete", "alert", "-f", file, "--folder", "prod"); err == nil {
		t.Fatal("--folder prod with a file naming folder staging must be refused")
	}
	if n := fs.methods()["DELETE"]; n != 0 {
		t.Fatalf("conflicting folders still deleted %d alerts", n)
	}
	if _, stderr, err := runCLI(t, srv.URL, "alert", "delete", "-f", file, "--folder", "fstaging"); err != nil {
		t.Fatalf("--folder naming the file's folder by ID: %v (stderr %q)", err, stderr)
	}
	if len(fs.find("DELETE", "/api/v2/default/alerts/fstaging-cpu")) != 1 || fs.methods()["DELETE"] != 1 {
		t.Fatalf("expected only the staging alert deleted, got %v", fs.methods())
	}
}

func TestApplyRefusesOrgWideChangeFoundAfterCheck(t *testing.T) {
	saved := append([]crdKind(nil), crdKinds...)
	t.Cleanup(func() { crdKinds = saved })
	reads, updated := 0, 0
	registerCRDKind(crdKind{kind: "OrgThing", name: "org-thing", plural: "org-things", order: 50, orgWide: true,
		plan: func(p *planner, doc manifestDoc) (*objectPlan, error) {
			reads++
			plan := &objectPlan{label: "org-thing/x", exists: true, update: func(ctx context.Context) error { updated++; return nil }}
			if reads > 1 {
				plan.diffs = []o2plan.Diff{{Path: []string{"a"}}}
			}
			return plan, nil
		}})
	_, srv := newFakeServer(t)
	file := writeFile(t, "o.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OrgThing\nmetadata: {name: x}\nspec: {}\n")
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err == nil || updated != 0 || !strings.Contains(stderr, "pass --yes") {
		t.Fatalf("a change found after the --yes check was written: err=%v updated=%d stderr=%q", err, updated, stderr)
	}
}

func seedConfig(t *testing.T, body string) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func reloadProfile(t *testing.T, cfg string) *config.Profile {
	t.Helper()
	viper.Reset()
	viper.SetConfigFile(cfg)
	if err := viper.ReadInConfig(); err != nil {
		t.Fatal(err)
	}
	p, err := config.Resolve("default", config.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConfigureSetEndpointDropsCredentialsAndTLSException(t *testing.T) {
	cfg := seedConfig(t, "profiles:\n  default:\n    endpoint: https://old.example\n    username: u\n    token: dummy-old\n    tls_verify: false\n")
	if _, stderr, err := runCLI(t, "", "--config", cfg, "configure", "set", "endpoint", "https://other.example"); err != nil {
		t.Fatalf("configure set endpoint: %v (stderr %q)", err, stderr)
	}
	p := reloadProfile(t, cfg)
	if p.Endpoint != "https://other.example" || p.Token != "" || p.Password != "" || !p.TLSVerify {
		t.Fatalf("the new endpoint inherited the old one's credentials or TLS exception: %+v", p)
	}
	if data, _ := os.ReadFile(cfg); strings.Contains(string(data), "dummy-old") {
		t.Fatalf("old secret still on disk:\n%s", data)
	}

	cfg = seedConfig(t, "profiles:\n  default:\n    endpoint: https://old.example\n    username: u\n    token: dummy-old\n    tls_verify: false\n")
	if _, stderr, err := runCLI(t, "", "--config", cfg, "configure", "set", "endpoint", "https://old.example/"); err != nil {
		t.Fatalf("configure set endpoint: %v (stderr %q)", err, stderr)
	}
	if p := reloadProfile(t, cfg); p.Token != "dummy-old" || p.TLSVerify {
		t.Fatalf("the same endpoint keeps its settings: %+v", p)
	}
}

func TestMalformedConfigIsNeverOverwritten(t *testing.T) {
	broken := "profiles:\n  default:\n    endpoint: https://o2.example\n    token: dummy-old\n  prod: [unclosed\n"
	cfg := seedConfig(t, broken)
	for _, args := range [][]string{{"configure", "set", "organization", "QA"}, {"status"}, {"configure", "list"}} {
		if _, stderr, err := runCLI(t, "", append([]string{"--config", cfg}, args...)...); err == nil || !strings.Contains(stderr, "failed to read config file") {
			t.Fatalf("%v with an unreadable config must fail naming it: %v %q", args, err, stderr)
		}
	}
	if data, _ := os.ReadFile(cfg); string(data) != broken {
		t.Fatalf("an unreadable config was rewritten:\n%s", data)
	}
	if _, stderr, err := runCLI(t, "", "--config", filepath.Join(t.TempDir(), "absent.yaml"), "configure", "set", "organization", "QA"); err != nil {
		t.Fatalf("a missing config is created: %v %s", err, stderr)
	}
}

func TestConfigureAbortsOnClosedInput(t *testing.T) {
	seed := "profiles:\n  default:\n    endpoint: https://o2.example\n    username: u\n    token: dummy-old\n"
	for _, input := range []string{"", "https://o2.example\n", "https://o2.example\ndefault\nu\n2\n"} {
		cfg := seedConfig(t, seed)
		saved := stdinReader
		stdinReader = bufio.NewReader(strings.NewReader(input))
		_, _, err := runCLI(t, "", "--config", cfg, "configure")
		stdinReader = saved
		if err == nil {
			t.Fatalf("input %q: configure must fail when stdin closes before every answer", input)
		}
		if data, _ := os.ReadFile(cfg); string(data) != seed {
			t.Fatalf("input %q: the profile was overwritten:\n%s", input, data)
		}
	}
}

func TestConfigureInteractiveNewEndpointVerifiesTLS(t *testing.T) {
	cfg := seedConfig(t, "profiles:\n  default:\n    endpoint: https://old.example\n    username: u\n    token: dummy-old\n    tls_verify: false\n")
	saved := stdinReader
	stdinReader = bufio.NewReader(strings.NewReader("https://new.example\ndefault\nsa\n2\ndummy-new"))
	_, stderr, err := runCLI(t, "", "--config", cfg, "configure")
	stdinReader = saved
	if err != nil {
		t.Fatalf("configure: %v %s", err, stderr)
	}
	if p := reloadProfile(t, cfg); p.Endpoint != "https://new.example" || p.Username != "sa" || p.Token != "dummy-new" || p.Password != "" || !p.TLSVerify {
		t.Fatalf("a complete answer set is saved, and a new endpoint verifies TLS: %+v", p)
	}
}

func TestManifestSecretsResolveInTheReferrersNamespace(t *testing.T) {
	secrets := "apiVersion: v1\nkind: Secret\nmetadata: {name: creds, namespace: dev}\nstringData: {username: alice, password: dev-pass}\n---\n" +
		"apiVersion: v1\nkind: Secret\nmetadata: {name: creds, namespace: prod}\nstringData: {username: alice, password: prod-pass}\n---\n"
	synthetic := func(ns string) string {
		meta := "{name: shop}"
		if ns != "" {
			meta = "{name: shop, namespace: " + ns + "}"
		}
		return "apiVersion: openobserve.ai/v1alpha1\nkind: Synthetic\nmetadata: " + meta + "\nspec:\n  configRef: {name: c}\n  name: shop\n  type: http\n" +
			"  target: https://example.com/shop\n  locations: [l1]\n  enabled: false\n  auth:\n    type: basic\n    secretRef: {name: creds}\n"
	}
	for _, args := range [][]string{{"synthetic", "create"}, {"apply"}} {
		fs, srv := newFakeServer(t)
		syntheticRoutes(fs)
		fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{}, "total": 0})
		fs.json("GET /api/v2/default/folders/synthetics/name/default", map[string]interface{}{"folderId": "default", "name": "default"})
		run := func(manifest string) error {
			_, _, err := runCLI(t, srv.URL, append(args, "-f", writeFile(t, "s.yaml", manifest), "--crd")...)
			return err
		}

		if err := run(secrets + synthetic("dev")); err != nil {
			t.Fatalf("%v dev: %v", args, err)
		}
		posts := fs.find("POST", "/api/default/synthetics")
		if len(posts) != 1 || !strings.Contains(posts[0].Body, `"password":"dev-pass"`) {
			t.Fatalf("%v: a dev Synthetic must get the dev Secret, got %+v", args, posts)
		}
		for _, ns := range []string{"", "stage"} {
			if err := run(secrets + synthetic(ns)); err == nil {
				t.Fatalf("%v namespace %q: a Secret only in other namespaces must not be used", args, ns)
			}
		}
		if n := len(fs.find("POST", "/api/default/synthetics")); n != 1 {
			t.Fatalf("%v: %d creates, want only the dev one", args, n)
		}
	}
}

func TestInNamespace(t *testing.T) {
	both := map[string]string{"dev": "d", "prod": "p"}
	cases := []struct {
		byNS   map[string]string
		ns     string
		want   string
		found  bool
		failed bool
	}{
		{both, "dev", "d", true, false},
		{both, "stage", "", false, false},
		{both, "", "", false, true},
		{map[string]string{"prod": "p"}, "", "p", true, false},
		{map[string]string{"prod": "p"}, "dev", "", false, false},
		{map[string]string{"": "x", "prod": "p"}, "dev", "x", true, false},
		{nil, "", "", false, false},
	}
	for _, tc := range cases {
		got, found, err := inNamespace(tc.byNS, tc.ns, "Secret creds")
		if got != tc.want || found != tc.found || (err != nil) != tc.failed {
			t.Fatalf("inNamespace(%v, %q) = %q %v %v", tc.byNS, tc.ns, got, found, err)
		}
	}
}

func TestNullJSONFileIsRefused(t *testing.T) {
	fs, srv := newFakeServer(t)
	null := writeFile(t, "null.json", "null")
	for _, args := range [][]string{{"alert", "create", "-f", null, "--folder", "default"}, {"destination", "create", "-f", null},
		{"alert", "composite", "create", "-f", null}} {
		_, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, "not a JSON object") {
			t.Fatalf("%v: a null file must be refused as not an object: %v %q", args, err, stderr)
		}
	}
	if w := fs.methods(); w["POST"]+w["PUT"] != 0 {
		t.Fatalf("a null file was sent: %v", w)
	}
	for _, f := range []func() ([]byte, error){
		func() ([]byte, error) { return setAlertFolderID([]byte("null"), "default") },
		func() ([]byte, error) { return withJSONField([]byte("null"), "folder_id", "default") },
	} {
		if _, err := f(); err == nil {
			t.Fatal("setting a field of null must fail, not panic")
		}
	}
}
