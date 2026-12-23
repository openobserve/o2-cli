package commands

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// testPassword is the password runCLI and testClient send; no fake reply holds it, since a reply that repeats it is refused
const testPassword = "t3st-Passw0rd"

// recordedRequest is one call the fake OpenObserve server received
type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Body   string
}

// fakeServer answers fixed routes keyed by "METHOD /path" and records every request
type fakeServer struct {
	mu       sync.Mutex
	requests []recordedRequest
	routes   map[string]func(w http.ResponseWriter, r *http.Request, body string)
}

// restartedSlice wraps a slice flag whose value was reset, since pflag appends every Set after the first it has ever seen
type restartedSlice struct {
	pflag.Value
	pflag.SliceValue
	fresh bool
}

func (r *restartedSlice) Set(val string) error {
	if r.fresh {
		r.fresh = false
		if err := r.Replace(nil); err != nil {
			return err
		}
	}
	return r.Value.Set(val)
}

func newFakeServer(t *testing.T) (*fakeServer, *httptest.Server) {
	t.Helper()
	fs := &fakeServer{routes: map[string]func(http.ResponseWriter, *http.Request, string){}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		fs.mu.Lock()
		fs.requests = append(fs.requests, recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: string(raw)})
		handler := fs.routes[r.Method+" "+r.URL.Path]
		fs.mu.Unlock()
		if handler == nil {
			http.Error(w, `{"code":404,"message":"not found"}`, http.StatusNotFound)
			return
		}
		handler(w, r, string(raw))
	}))
	t.Cleanup(srv.Close)
	return fs, srv
}

func (fs *fakeServer) json(route string, v interface{}) {
	fs.routes[route] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
}

func (fs *fakeServer) find(method, path string) []recordedRequest {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var out []recordedRequest
	for _, r := range fs.requests {
		if r.Method == method && r.Path == path {
			out = append(out, r)
		}
	}
	return out
}

func (fs *fakeServer) methods() map[string]int {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	out := map[string]int{}
	for _, r := range fs.requests {
		out[r.Method]++
	}
	return out
}

// runCLI executes the root command with args against a clean flag and config state
func runCLI(t *testing.T, endpoint string, args ...string) (string, string, error) {
	t.Helper()
	for _, k := range []string{config.EnvEndpoint, config.EnvUsername, config.EnvPassword, config.EnvOrgID, config.EnvProfile, config.EnvTLSVerify} {
		t.Setenv(k, "")
	}
	if endpoint != "" {
		t.Setenv(config.EnvEndpoint, endpoint)
		t.Setenv(config.EnvUsername, "root@example.com")
		t.Setenv(config.EnvPassword, testPassword)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)

	viper.Reset()
	resetFlags(rootCmd)
	cfgFile, profile, orgOverride, outputFormat = "", "default", "", "table"

	var stdout, stderr bytes.Buffer
	output.Stdout, output.Stderr = &stdout, &stderr
	t.Cleanup(func() { output.Stdout, output.Stderr = os.Stdout, os.Stderr })

	rootCmd.SetArgs(args)
	err := Execute()
	return stdout.String(), stderr.String(), err
}

func resetFlags(cmd *cobra.Command) {
	reset := func(f *pflag.Flag) {
		if sv, ok := f.Value.(pflag.SliceValue); ok {
			_ = sv.Replace(sliceDefault(f.DefValue))
			f.Value = restartSlice(f.Value, sv)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	}
	cmd.Flags().VisitAll(reset)
	cmd.PersistentFlags().VisitAll(reset)
	for _, c := range cmd.Commands() {
		resetFlags(c)
	}
}

// restartSlice makes the next Set of a reset slice flag replace its default, as in a fresh process
func restartSlice(v pflag.Value, sv pflag.SliceValue) pflag.Value {
	if r, ok := v.(*restartedSlice); ok {
		r.fresh = true
		return r
	}
	return &restartedSlice{Value: v, SliceValue: sv, fresh: true}
}

// sliceDefault reads a slice flag's DefValue, which pflag renders as "[a,b]" with CSV quoting, back into its items
func sliceDefault(def string) []string {
	def = strings.TrimSuffix(strings.TrimPrefix(def, "["), "]")
	if def == "" {
		return nil
	}
	items, err := csv.NewReader(strings.NewReader(def)).Read()
	if err != nil {
		return strings.Split(def, ",")
	}
	return items
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNoEnterpriseGateOnOpenSource(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /config", map[string]string{"build_type": "opensource"})
	fs.json("GET /api/default/functions", map[string]interface{}{"list": []map[string]interface{}{
		{"name": "parse", "function": ".a = 1", "transType": 0},
	}})

	stdout, stderr, err := runCLI(t, srv.URL, "function", "list", "-o", "json")
	if err != nil {
		t.Fatalf("function list failed on an open source server: %v (stderr %q)", err, stderr)
	}
	if !strings.Contains(stdout, `"parse"`) {
		t.Fatalf("function missing from output: %q", stdout)
	}
	if len(fs.find("GET", "/config")) != 0 {
		t.Fatal("commands must not probe the server edition")
	}
}

func TestStatusReportsOpenSourceBuild(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /config", map[string]string{"build_type": "opensource"})
	fs.json("GET /api/default/config", map[string]string{"version": "v0.99.0", "build_type": "opensource"})

	stdout, stderr, err := runCLI(t, srv.URL+"/", "status", "-o", "json")
	if err != nil {
		t.Fatalf("status: %v (stderr %q)", err, stderr)
	}
	var report statusReport
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("status -o json is not JSON: %v\n%s", err, stdout)
	}
	if report.BuildType != "opensource" || report.Version != "v0.99.0" || !report.Authenticated || report.Endpoint != srv.URL {
		t.Fatalf("unexpected report: %+v", report)
	}
}

func TestStdoutCleanWithJSONOutput(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/dashboards", map[string]interface{}{"dashboards": []map[string]string{
		{"dashboard_id": "d1", "title": "Overview", "folder_id": "default"},
	}})
	fs.json("GET /api/v2/default/alerts", map[string]interface{}{"list": []interface{}{}})
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []interface{}{}})

	stdout, stderr, err := runCLI(t, srv.URL, "dashboard", "list", "-o", "json")
	if err != nil {
		t.Fatalf("dashboard list: %v (stderr %q)", err, stderr)
	}
	var items []output.DashboardItem
	if err := json.Unmarshal([]byte(stdout), &items); err != nil || len(items) != 1 {
		t.Fatalf("stdout must be only JSON: %v\n%s", err, stdout)
	}

	stdout, stderr, err = runCLI(t, srv.URL, "alert", "list", "-o", "json")
	if err != nil {
		t.Fatalf("alert list: %v", err)
	}
	if stdout != "" || !strings.Contains(stderr, "No alerts found") {
		t.Fatalf("messages must go to stderr: stdout %q stderr %q", stdout, stderr)
	}
}

func TestErrorPrintedOnceWithoutUsage(t *testing.T) {
	_, srv := newFakeServer(t)
	stdout, stderr, err := runCLI(t, srv.URL, "folder", "get", "missing")
	if err == nil {
		t.Fatal("expected an error")
	}
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	if len(lines) != 1 || strings.Contains(stderr, "Usage:") || stdout != "" {
		t.Fatalf("want one error line and no usage, got stdout %q stderr %q", stdout, stderr)
	}
}

func TestNotSupportedMapsToEnterpriseMessage(t *testing.T) {
	err := fail(errors.New("API error (status 403): Not Supported"), "Failed to list folders: API error (status 403): Not Supported")
	if got := errorMessage("o2 folder list", err); got != "folder list requires OpenObserve Enterprise" {
		t.Fatalf("got %q", got)
	}
	if got := errorMessage("o2 folder list", errors.New("API error (status 403): forbidden")); strings.Contains(got, "Enterprise") {
		t.Fatalf("a plain 403 must not be reported as an edition problem: %q", got)
	}
}

func TestDashboardUpdatePutsAndMovesNeverDeletes(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/folders/dashboards/name/Team", map[string]string{"folderId": "f2", "name": "Team"})
	fs.json("GET /api/default/dashboards/d1", map[string]interface{}{
		"version": 8, "hash": "h1", "v8": map[string]string{"dashboardId": "d1", "title": "Overview"},
	})
	fs.json("GET /api/v2/default/folders/dashboards", map[string]interface{}{"list": []map[string]string{
		{"folderId": "f1", "name": "Old"}, {"folderId": "f2", "name": "Team"},
	}})
	fs.routes["GET /api/default/dashboards"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []map[string]string{}
		if r.URL.Query().Get("folder") == "f1" {
			list = append(list, map[string]string{"dashboard_id": "d1", "title": "Overview"})
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"dashboards": list})
	}
	fs.json("PUT /api/default/dashboards/d1", map[string]string{})
	fs.json("PUT /api/default/folders/dashboards/d1", map[string]string{})

	file := writeFile(t, "dash.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveDashboard
metadata:
  name: overview
spec:
  title: Overview
  folderName: Team
  dashboard:
    version: 8
    title: Overview
    tabs: []
`)
	_, stderr, err := runCLI(t, srv.URL, "dashboard", "update", "d1", "-f", file, "--crd")
	if err != nil {
		t.Fatalf("dashboard update: %v (stderr %q)", err, stderr)
	}
	if n := fs.methods()["DELETE"]; n != 0 {
		t.Fatalf("update issued %d DELETE requests", n)
	}
	if n := fs.methods()["POST"]; n != 0 {
		t.Fatalf("update issued %d POST requests", n)
	}
	puts := fs.find("PUT", "/api/default/dashboards/d1")
	if len(puts) != 1 || !strings.Contains(puts[0].Query, "hash=h1") || !strings.Contains(puts[0].Query, "folder=f1") {
		t.Fatalf("want one PUT in the current folder with the hash, got %+v", puts)
	}
	moves := fs.find("PUT", "/api/default/folders/dashboards/d1")
	if len(moves) != 1 {
		t.Fatalf("want one move, got %+v", moves)
	}
	var move map[string]string
	_ = json.Unmarshal([]byte(moves[0].Body), &move)
	if move["from"] != "f1" || move["to"] != "f2" {
		t.Fatalf("unexpected move body %q", moves[0].Body)
	}
}

func TestDashboardDeleteDoesNotCreateFolder(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/dashboards/d1", map[string]interface{}{"version": 8, "v8": map[string]string{"dashboardId": "d1"}})

	_, _, err := runCLI(t, srv.URL, "dashboard", "delete", "d1", "--folder", "Nope")
	if err == nil {
		t.Fatal("expected a missing-folder error")
	}
	if n := fs.methods()["POST"]; n != 0 {
		t.Fatalf("delete created a folder (%d POST requests)", n)
	}
}

func TestAlertCreateRawFolderMatchesQuery(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/folders/alerts/name/Ops", map[string]string{"folderId": "f9", "name": "Ops"})
	fs.json("POST /api/v2/default/alerts", map[string]string{"id": "a1"})

	file := writeFile(t, "alert.json", `{"name":"cpu","folder_id":"other","stream_name":"k8s","last_edited_by":1734480000000000}`)
	_, stderr, err := runCLI(t, srv.URL, "alert", "create", "-f", file, "--folder", "Ops")
	if err != nil {
		t.Fatalf("alert create: %v (stderr %q)", err, stderr)
	}
	posts := fs.find("POST", "/api/v2/default/alerts")
	if len(posts) != 1 || posts[0].Query != "folder=f9" {
		t.Fatalf("want one POST with ?folder=f9, got %+v", posts)
	}
	var body map[string]interface{}
	dec := json.NewDecoder(strings.NewReader(posts[0].Body))
	dec.UseNumber()
	if err := dec.Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["folder_id"] != "f9" {
		t.Fatalf("body folder_id %v must match the query", body["folder_id"])
	}
	if body["last_edited_by"].(json.Number).String() != "1734480000000000" {
		t.Fatalf("other fields must survive unchanged: %v", body["last_edited_by"])
	}
}

func TestFolderUpdateMergesCurrentValues(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/v2/default/folders/alerts/f1", map[string]string{"folderId": "f1", "name": "Old", "description": "keep me"})
	fs.json("PUT /api/v2/default/folders/alerts/f1", map[string]string{})

	_, stderr, err := runCLI(t, srv.URL, "folder", "update", "f1", "--name", "New")
	if err != nil {
		t.Fatalf("folder update: %v (stderr %q)", err, stderr)
	}
	puts := fs.find("PUT", "/api/v2/default/folders/alerts/f1")
	if len(puts) != 1 {
		t.Fatalf("want one PUT, got %+v", puts)
	}
	var body map[string]string
	_ = json.Unmarshal([]byte(puts[0].Body), &body)
	if body["name"] != "New" || body["description"] != "keep me" {
		t.Fatalf("unexpected body %q", puts[0].Body)
	}
}

func TestConfigureSetWritesOwnerOnlyFile(t *testing.T) {
	_, stderr, err := runCLI(t, "", "configure", "set", "endpoint", "http://o2.example:5080")
	if err != nil {
		t.Fatalf("configure set: %v (stderr %q)", err, stderr)
	}
	path, err := config.DefaultConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	for p, want := range map[string]os.FileMode{path: config.FilePerm, filepath.Dir(path): config.DirPerm} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Fatalf("%s: mode %o, want %o", p, got, want)
		}
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "http://o2.example:5080") {
		t.Fatalf("value not saved: %s", data)
	}
}

// alertRoutes serves the org-wide alert list (orgWide nil means 403), folder lists, and the alert folders
func alertRoutes(fs *fakeServer, org string, orgWide []map[string]string, orgWideStatus int, folders map[string][]map[string]string,
	failFolder string) {
	folderList := []map[string]string{}
	for id := range folders {
		if id != "default" {
			folderList = append(folderList, map[string]string{"folderId": id, "name": id})
		}
	}
	fs.json("GET /api/v2/"+org+"/folders/alerts", map[string]interface{}{"list": folderList})
	fs.routes["GET /api/v2/"+org+"/alerts"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		folder := r.URL.Query().Get("folder")
		switch {
		case folder == "" && orgWideStatus != http.StatusOK:
			http.Error(w, `{"message":"refused"}`, orgWideStatus)
		case folder == "":
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"list": orgWide})
		case folder == failFolder:
			http.Error(w, `{"message":"boom"}`, http.StatusInternalServerError)
		default:
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"list": folders[folder]})
		}
	}
	fs.json("DELETE /api/v2/"+org+"/alerts/a1", map[string]string{})
	fs.json("DELETE /api/v2/"+org+"/alerts/a2", map[string]string{})
}

func TestAlertUpdateNotFoundNeverTouchesOtherOrgs(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/organizations", map[string]interface{}{"data": []map[string]string{
		{"identifier": "default", "name": "default"}, {"identifier": "other", "name": "other"},
	}})
	alertRoutes(fs, "default", []map[string]string{}, http.StatusOK, map[string][]map[string]string{"default": {}}, "")
	alertRoutes(fs, "other", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "default"}}, http.StatusOK,
		map[string][]map[string]string{"default": {{"alert_id": "a1", "name": "cpu"}}}, "")

	file := writeFile(t, "alert.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: cpu
spec:
  name: cpu
  streamName: k8s
  streamType: logs
`)
	_, _, err := runCLI(t, srv.URL, "alert", "update", "cpu", "-f", file, "--crd")
	if err == nil || !strings.Contains(err.Error(), "not found in organization 'default'") {
		t.Fatalf("want a not-found error for the addressed org, got %v", err)
	}
	for _, m := range []string{"DELETE", "POST", "PUT", "PATCH"} {
		if n := fs.methods()[m]; n != 0 {
			t.Fatalf("update of a missing alert issued %d %s requests", n, m)
		}
	}
	for _, r := range fs.requests {
		if strings.Contains(r.Path, "/other/") {
			t.Fatalf("update looked into another org: %+v", r)
		}
	}
}

func TestAlertLookupErrorsAreNotNotFound(t *testing.T) {
	cases := map[string]struct {
		orgWideStatus int
		failFolder    string
	}{
		"org-wide list fails":                   {orgWideStatus: http.StatusInternalServerError},
		"folder list fails after a refused 403": {orgWideStatus: http.StatusForbidden, failFolder: "f1"},
		"folder list fails after a full list":   {orgWideStatus: http.StatusOK, failFolder: "f1"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fs, srv := newFakeServer(t)
			alertRoutes(fs, "default", []map[string]string{}, tc.orgWideStatus,
				map[string][]map[string]string{"f1": {{"alert_id": "a1", "name": "cpu"}}, "default": {}}, tc.failFolder)

			_, _, err := runCLI(t, srv.URL, "alert", "delete", "cpu")
			if err == nil || strings.Contains(err.Error(), "not found") {
				t.Fatalf("a listing failure must be reported as an error, got %v", err)
			}
			if n := fs.methods()["DELETE"]; n != 0 {
				t.Fatalf("issued %d DELETE requests", n)
			}
		})
	}
}

func TestAlertLookupScansFolderGrants(t *testing.T) {
	fs, srv := newFakeServer(t)
	// The org-wide list omits the alert, which is visible only through folder f1.
	alertRoutes(fs, "default", []map[string]string{}, http.StatusOK,
		map[string][]map[string]string{"f1": {{"alert_id": "a1", "name": "cpu"}}, "default": {}}, "")

	_, stderr, err := runCLI(t, srv.URL, "alert", "delete", "cpu")
	if err != nil {
		t.Fatalf("alert delete: %v (stderr %q)", err, stderr)
	}
	dels := fs.find("DELETE", "/api/v2/default/alerts/a1")
	if len(dels) != 1 || dels[0].Query != "folder=f1" {
		t.Fatalf("want the folder-granted alert deleted in f1, got %+v", dels)
	}
}

func TestAlertLookupRefusesHiddenSameNameAlert(t *testing.T) {
	fs, srv := newFakeServer(t)
	// One "cpu" is in the org-wide list; a different "cpu" is reachable only through folder f2.
	alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "default"}}, http.StatusOK,
		map[string][]map[string]string{"f2": {{"alert_id": "a2", "name": "cpu"}}, "default": {{"alert_id": "a1", "name": "cpu"}}}, "")

	for _, args := range [][]string{{"alert", "delete", "cpu"}, {"alert", "disable", "cpu"}, {"alert", "get", "cpu"}} {
		_, _, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(err.Error(), "exists in folders") {
			t.Fatalf("%v: want an ambiguity error, got %v", args, err)
		}
	}
	for _, m := range []string{"DELETE", "PATCH"} {
		if n := fs.methods()[m]; n != 0 {
			t.Fatalf("acted on an ambiguous name with %d %s requests", n, m)
		}
	}

	// The ID still selects exactly one alert.
	if _, stderr, err := runCLI(t, srv.URL, "alert", "delete", "a2"); err != nil {
		t.Fatalf("delete by ID: %v (stderr %q)", err, stderr)
	}
	if len(fs.find("DELETE", "/api/v2/default/alerts/a2")) != 1 || len(fs.find("DELETE", "/api/v2/default/alerts/a1")) != 0 {
		t.Fatal("delete by ID must remove only that alert")
	}
}

func TestAlertListIncludesFolderGrantsAndReportsFailedFolders(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		t.Run("org-wide "+http.StatusText(status), func(t *testing.T) {
			fs, srv := newFakeServer(t)
			// cpu is in the org-wide list; memory is visible only through folder f1.
			alertRoutes(fs, "default", []map[string]string{{"alert_id": "a1", "name": "cpu", "folder_id": "default"}}, status,
				map[string][]map[string]string{"f1": {{"alert_id": "a2", "name": "memory"}}, "default": {{"alert_id": "a1", "name": "cpu"}}}, "")
			stdout, stderr, err := runCLI(t, srv.URL, "alert", "list", "-o", "json")
			if err != nil {
				t.Fatalf("alert list: %v (stderr %q)", err, stderr)
			}
			var items []output.AlertItem
			if err := json.Unmarshal([]byte(stdout), &items); err != nil {
				t.Fatalf("%v\n%s", err, stdout)
			}
			folders := map[string]string{}
			for _, a := range items {
				folders[a.Name] = a.FolderID
			}
			if len(items) != 2 || folders["cpu"] != "default" || folders["memory"] != "f1" {
				t.Fatalf("want cpu in default and memory in f1 once each, got %+v", items)
			}
		})
	}

	t.Run("failed folder", func(t *testing.T) {
		fs, srv := newFakeServer(t)
		alertRoutes(fs, "default", []map[string]string{}, http.StatusForbidden,
			map[string][]map[string]string{"f1": {{"alert_id": "a2", "name": "memory"}}, "f2": {}, "default": {{"alert_id": "a1", "name": "cpu"}}}, "f2")
		stdout, _, err := runCLI(t, srv.URL, "alert", "list", "-o", "json")
		if err == nil || !strings.Contains(err.Error(), "f2") || strings.TrimSpace(stdout) != "" {
			t.Fatalf("a failed folder listing must fail the list without partial output, got %v, stdout %q", err, stdout)
		}
	})
}

func TestDashboardUpdateNotFoundNeverTouchesOtherOrgs(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/organizations", map[string]interface{}{"data": []map[string]string{
		{"identifier": "default", "name": "default"}, {"identifier": "other", "name": "other"},
	}})
	fs.json("GET /api/other/dashboards/d1", map[string]interface{}{"version": 8, "v8": map[string]string{"dashboardId": "d1"}})
	fs.json("DELETE /api/other/dashboards/d1", map[string]string{})

	file := writeFile(t, "dash.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveDashboard
metadata:
  name: overview
spec:
  title: Overview
  dashboard:
    version: 8
    title: Overview
`)
	_, _, err := runCLI(t, srv.URL, "dashboard", "update", "d1", "-f", file, "--crd")
	if err == nil || !strings.Contains(err.Error(), "not found in organization 'default'") {
		t.Fatalf("want a not-found error for the addressed org, got %v", err)
	}
	for _, m := range []string{"DELETE", "POST", "PUT"} {
		if n := fs.methods()[m]; n != 0 {
			t.Fatalf("update of a missing dashboard issued %d %s requests", n, m)
		}
	}
	for _, r := range fs.requests {
		if strings.Contains(r.Path, "/other/") || r.Path == "/api/organizations" {
			t.Fatalf("update looked beyond the addressed org: %+v", r)
		}
	}
}

// TestConfigureSetSwitchesSecretOnDisk reloads the saved file, because viper keeps a file value under a nil override.
func TestConfigureSetSwitchesSecretOnDisk(t *testing.T) {
	cases := []struct {
		name, seeded, key, want string
	}{
		{"token to password", "token: dummy-old", "password", "password"},
		{"password to token", "password: dummy-old", "token", "token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := filepath.Join(t.TempDir(), "config.yaml")
			seed := "profiles:\n  default:\n    endpoint: http://o2.example:5080\n    username: root@example.com\n    " + tc.seeded + "\n"
			if err := os.WriteFile(cfg, []byte(seed), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, stderr, err := runCLI(t, "", "--config", cfg, "configure", "set", tc.key, "dummy-new"); err != nil {
				t.Fatalf("configure set: %v (stderr %q)", err, stderr)
			}

			viper.Reset()
			viper.SetConfigFile(cfg)
			if err := viper.ReadInConfig(); err != nil {
				t.Fatal(err)
			}
			p, err := config.Resolve("default", config.Overrides{})
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "password" && (p.Password != "dummy-new" || p.Token != "") {
				t.Fatalf("password=%q token=%q, want only the new password", p.Password, p.Token)
			}
			if tc.want == "token" && (p.Token != "dummy-new" || p.Password != "") {
				t.Fatalf("password=%q token=%q, want only the new token", p.Password, p.Token)
			}
			data, _ := os.ReadFile(cfg)
			if strings.Contains(string(data), "dummy-old") {
				t.Fatalf("old secret still on disk:\n%s", data)
			}
		})
	}
}

func TestResetFlagsKeepsSliceDefaults(t *testing.T) {
	// No endpoint is set, so the run fails after parsing --kind, which is all this needs.
	_, _, _ = runCLI(t, "", "export", "--kind", "alert")
	resetFlags(rootCmd)
	exp, _, _ := rootCmd.Find([]string{"export"})
	got := exp.Flags().Lookup("kind").Value.(pflag.SliceValue).GetSlice()
	if strings.Join(got, ",") != strings.Join(allKindNames(), ",") {
		t.Fatalf("after resetFlags a plain export has kinds %v, want %v", got, allKindNames())
	}
}
