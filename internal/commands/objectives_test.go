package commands

import (
	"encoding/json"
	"strings"
	"testing"
)

// storedCheck is a synthetic check as GET returns it on a server that hands credentials back for editing
var storedCheck = map[string]interface{}{
	"id": "y1", "folder_id": "default", "name": "home", "description": "d", "type": "http", "target": "https://example.com",
	"config":    map[string]interface{}{"method": "GET", "headers": []interface{}{map[string]interface{}{"name": "Authorization", "value": "Bearer h3ader"}}},
	"frequency": map[string]interface{}{"type": "minutes", "interval": 5, "cron": ""}, "locations": []string{"l1"}, "enabled": false,
	"destinations": []string{}, "template": "", "retries": 0, "wait_before_retry_secs": 5, "alert_if_fails": 1, "tz_offset": 0,
	"auth":      map[string]interface{}{"type": "basic", "username": "bob", "password": "pa55word"},
	"cookies":   []interface{}{map[string]interface{}{"name": "sid", "value": "c00kie", "domain": "example.com", "path": "/"}},
	"variables": []interface{}{map[string]interface{}{"name": "KEY", "value": "v4lue", "secure": true, "example": ""}},
}

// syntheticRoutes serves the check home in the default folder
func syntheticRoutes(fs *fakeServer) {
	fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{
		map[string]interface{}{"id": "y1", "name": "home", "folder_id": "default", "type": "http", "target": "https://example.com"}}, "total": 1})
	fs.json("GET /api/default/synthetics/y1", storedCheck)
	fs.json("PUT /api/default/synthetics/y1", map[string]interface{}{"id": "y1"})
	fs.json("POST /api/default/synthetics", map[string]interface{}{"id": "y2"})
	fs.json("GET /api/v2/default/folders/synthetics", map[string]interface{}{"list": []interface{}{}})
}

// secretsIn names the stored credentials that out holds
func secretsIn(out string) []string {
	var found []string
	for _, s := range []string{"h3ader", "pa55word", "c00kie", "v4lue"} {
		if strings.Contains(out, s) {
			found = append(found, s)
		}
	}
	return found
}

func TestSyntheticGetNeverPrintsCredentialsAndUpdateKeepsThem(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	for _, format := range []string{"json", "yaml", "table", "crd"} {
		stdout, stderr, err := runCLI(t, srv.URL, "synthetic", "get", "home", "-o", format)
		if err != nil {
			t.Fatalf("get -o %s: %v (%s)", format, err, stderr)
		}
		if found := secretsIn(stdout + stderr); len(found) > 0 {
			t.Fatalf("get -o %s printed credentials %v:\n%s", format, found, stdout)
		}
	}
	stdout, _, _ := runCLI(t, srv.URL, "synthetic", "get", "home", "-o", "json")
	if !strings.Contains(stdout, "REDACTED_BY_O2_EXPORT") || !strings.Contains(stdout, `"username": "bob"`) {
		t.Fatalf("want placeholders for the credentials and the username kept:\n%s", stdout)
	}
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &body); err != nil {
		t.Fatal(err)
	}
	body["description"] = "changed"
	edited, _ := json.Marshal(body)
	file := writeFile(t, "home.json", string(edited))
	if _, stderr, err := runCLI(t, srv.URL, "synthetic", "update", "home", "-f", file); err != nil {
		t.Fatalf("update: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/synthetics/y1")
	if len(puts) != 1 || len(secretsIn(puts[0].Body)) != 4 || !strings.Contains(puts[0].Body, `"description":"changed"`) ||
		strings.Contains(puts[0].Body, "REDACTED") || puts[0].Query != "folder=default" {
		t.Fatalf("want the server's credentials kept and the change sent, got %+v", puts)
	}

	before := len(fs.requests)
	body["name"] = "other"
	file = writeFile(t, "other.json", mustJSON(t, body))
	_, stderr, err := runCLI(t, srv.URL, "synthetic", "create", "-f", file)
	if err == nil || !strings.Contains(stderr, "auth.password") || len(fs.find("POST", "/api/default/synthetics")) != 0 {
		t.Fatalf("create with placeholders must be refused before any write, got %v: %s", err, stderr)
	}
	if len(fs.requests) != before {
		t.Fatalf("a refused create sent %d requests", len(fs.requests)-before)
	}
}

func TestSyntheticGetAndListNeverPrintTargetCredentials(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	target := "https://bob:pa55word@example.invalid/ping?token=t0kenvalue&page=2"
	check := map[string]interface{}{}
	for k, v := range storedCheck {
		check[k] = v
	}
	check["target"] = target
	fs.json("GET /api/default/synthetics/y1", check)
	fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{
		map[string]interface{}{"id": "y1", "name": "home", "folder_id": "default", "type": "http", "target": target}}, "total": 1})
	for _, cmd := range []string{"get", "list"} {
		for _, format := range []string{"json", "yaml", "table", "wide", "crd"} {
			if cmd == "list" && format == "crd" {
				continue
			}
			args := []string{"synthetic", cmd, "-o", format}
			if cmd == "get" {
				args = append(args, "home")
			}
			stdout, stderr, err := runCLI(t, srv.URL, args...)
			if err != nil {
				t.Fatalf("%s -o %s: %v (%s)", cmd, format, err, stderr)
			}
			if strings.Contains(stdout+stderr, "pa55word") || strings.Contains(stdout+stderr, "t0kenvalue") {
				t.Fatalf("%s -o %s printed target credentials:\n%s", cmd, format, stdout)
			}
			if !strings.Contains(stdout, "example.invalid/ping") || !strings.Contains(stdout, "page=2") {
				t.Fatalf("%s -o %s lost the target's host, path or plain query:\n%s", cmd, format, stdout)
			}
		}
	}
}

func TestSyntheticCRDCredentialsComeFromSecretDocuments(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{}, "total": 0})
	fs.json("GET /api/v2/default/folders/synthetics/name/default", map[string]interface{}{"folderId": "default", "name": "default"})
	manifest := `apiVersion: v1
kind: Secret
metadata:
  name: creds
data:
  password: c2VjcmV0LWZyb20tc2VjcmV0
stringData:
  username: alice
---
apiVersion: openobserve.ai/v1alpha1
kind: Synthetic
metadata:
  name: shop
spec:
  configRef: {name: c}
  name: shop
  type: http
  target: https://example.com/shop
  locations: [l1]
  enabled: false
  auth:
    type: basic
    secretRef: {name: creds}
`
	file := writeFile(t, "shop.yaml", manifest)
	if _, stderr, err := runCLI(t, srv.URL, "synthetic", "create", "-f", file, "--crd"); err != nil {
		t.Fatalf("create: %v (%s)", err, stderr)
	}
	posts := fs.find("POST", "/api/default/synthetics")
	if len(posts) != 1 || !strings.Contains(posts[0].Body, `"password":"secret-from-secret"`) || !strings.Contains(posts[0].Body, `"username":"alice"`) {
		t.Fatalf("want the Secret's credentials sent, got %+v", posts)
	}
	missing := writeFile(t, "missing.yaml", manifest[strings.Index(manifest, "---")+4:])
	_, stderr, err := runCLI(t, srv.URL, "synthetic", "create", "-f", missing, "--crd")
	if err == nil || !strings.Contains(stderr, "Kubernetes Secret documents") {
		t.Fatalf("a Secret not in the file must be refused on create, got %v: %s", err, stderr)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "only.yaml", manifest[:strings.Index(manifest, "---")]), "--crd"); err == nil ||
		!strings.Contains(stderr, "only Secrets") {
		t.Fatalf("a file of Secrets alone must be refused, got %v: %s", err, stderr)
	}
}

// compositeRoutes serves child alerts kid_a and kid_b and the composite combo over them
func compositeRoutes(fs *fakeServer) {
	list := []interface{}{
		map[string]interface{}{"alert_id": "A1", "name": "kid_a", "folder_id": "default", "alert_type": "scheduled"},
		map[string]interface{}{"alert_id": "A2", "name": "kid_b", "folder_id": "default", "alert_type": "scheduled"},
		map[string]interface{}{"alert_id": "C1", "name": "combo", "folder_id": "default", "alert_type": "composite"},
	}
	fs.json("GET /api/v2/default/alerts", map[string]interface{}{"list": list})
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []interface{}{}})
	fs.json("GET /api/v2/default/alerts/C1", map[string]interface{}{
		"id": "C1", "alert_type": "composite", "folderId": "default", "name": "combo", "enabled": false, "destinations": []string{},
		"trigger_condition": map[string]interface{}{"silence": 5}, "tags": []string{},
		"composite_condition": map[string]interface{}{"expression": "({A1} && (!{A2}))", "warning_counts_as_firing": true, "stale_child_policy": "use_last_state"},
		"children":            []interface{}{map[string]interface{}{"alert_id": "A1", "name": "kid_a"}, map[string]interface{}{"alert_id": "A2", "name": "kid_b"}},
	})
	fs.json("PUT /api/v2/default/alerts/C1", map[string]interface{}{"code": 200})
}

const compositeManifest = `apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: child-a
spec:
  configRef: {name: c}
  name: kid_a
---
apiVersion: openobserve.ai/v1alpha1
kind: CompositeAlert
metadata:
  name: combo
spec:
  configRef: {name: c}
  name: combo
  expression: "{a} && !{b}"
  enabled: false
  silence: 5
  children:
    - name: a
      alertRef: child-a
    - name: b
      alertId: A2
`

func TestCompositeExportDiffAndUpdateResolveChildren(t *testing.T) {
	fs, srv := newFakeServer(t)
	compositeRoutes(fs)
	exported, stderr, err := runCLI(t, srv.URL, "alert", "composite", "get", "combo", "-o", "crd")
	if err != nil || !strings.Contains(exported, "kind: CompositeAlert") || !strings.Contains(exported, "alertId: A1") ||
		!strings.Contains(exported, `A1 is "kid_a"`) {
		t.Fatalf("get -o crd: %v (%s)\n%s", err, stderr, exported)
	}
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "exported.yaml", exported), "--crd"); err != nil {
		t.Fatalf("diff of the export must find nothing: %v (%s)", err, stderr)
	}
	byID := strings.Replace(compositeManifest[strings.Index(compositeManifest, "---")+4:], "alertRef: child-a", "alertId: A1", 1)
	stdout, _, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "combo.yaml", strings.Replace(byID, "{a} && !{b}", "{a} || {b}", 1)), "--crd")
	if ExitCode(err) != 1 || !strings.Contains(stdout, `spec.expression: server "({A1} && (!{A2}))", file "({A1} || {A2})"`) {
		t.Fatalf("diff of a changed expression: exit %d\n%s", ExitCode(err), stdout)
	}
	if _, stderr, err := runCLI(t, srv.URL, "alert", "composite", "update", "-f", writeFile(t, "c.yaml", compositeManifest), "--crd"); err != nil {
		t.Fatalf("update: %v (%s)", err, stderr)
	}
	puts := fs.find("PUT", "/api/v2/default/alerts/C1")
	if len(puts) != 1 || !strings.Contains(puts[0].Body, `"expression":"({A1} \u0026\u0026 (!{A2}))"`) || !strings.Contains(puts[0].Body, `"alert_type":"composite"`) {
		t.Fatalf("want the expression over the resolved IDs, got %+v", puts)
	}
	stdout, _, _ = runCLI(t, srv.URL, "export", "--kind", "alert")
	if strings.Contains(stdout, "name: combo") {
		t.Fatalf("a composite must not be exported as an Alert:\n%s", stdout)
	}
}

// storedSLO is a count SLO in folder F1
var storedSLO = map[string]interface{}{
	"id": "S1", "folder_id": "F1", "name": "avail", "description": "", "sli_type": "count", "window_secs": 604800,
	"slice_interval_secs": 300, "target": 99.5, "tags": []string{}, "enabled": false, "definition_generation": 1,
	"config": map[string]interface{}{"source": map[string]interface{}{"mode": "single_query",
		"query": map[string]interface{}{"stream": "app", "stream_type": "logs", "good_expr": "status < 500"}}},
}

func TestSLOExportApplyMovesAndKeepsTheID(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.json("GET /api/default/slos", map[string]interface{}{"list": []interface{}{storedSLO}})
	fs.json("GET /api/v2/default/folders/alerts", map[string]interface{}{"list": []interface{}{
		map[string]interface{}{"folderId": "F1", "name": "Team"}, map[string]interface{}{"folderId": "F2", "name": "Other"}}})
	fs.json("GET /api/v2/default/folders/alerts/F1", map[string]interface{}{"folderId": "F1", "name": "Team"})
	fs.json("GET /api/v2/default/folders/alerts/name/Other", map[string]interface{}{"folderId": "F2", "name": "Other"})
	fs.json("POST /api/default/slos/move", map[string]interface{}{"code": 200})
	fs.json("PUT /api/default/slos/S1", map[string]interface{}{"code": 200})
	exported, stderr, err := runCLI(t, srv.URL, "slo", "get", "avail", "-o", "crd")
	if err != nil || !strings.Contains(exported, "folderName: Team") || !strings.Contains(exported, "goodExpr: status < 500") {
		t.Fatalf("get -o crd: %v (%s)\n%s", err, stderr, exported)
	}
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "slo.yaml", exported), "--crd"); err != nil {
		t.Fatalf("diff of the export: %v (%s)", err, stderr)
	}
	moved := strings.Replace(strings.Replace(exported, "folderName: Team", "folderName: Other", 1), "target: 99.5", "target: 99.9", 1)
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "moved.yaml", moved), "--crd")
	if err != nil || !strings.Contains(stdout, "updated slo/avail (S1) (2 fields)") {
		t.Fatalf("apply: %v (%s)\n%s", err, stderr, stdout)
	}
	moves := fs.find("POST", "/api/default/slos/move")
	puts := fs.find("PUT", "/api/default/slos/S1")
	if len(moves) != 1 || moves[0].Query != "folder=F1" || !strings.Contains(moves[0].Body, `"dst_folder_id":"F2"`) ||
		len(puts) != 1 || puts[0].Query != "folder=F2" || !strings.Contains(puts[0].Body, `"target":99.9`) {
		t.Fatalf("want a move to F2 then an update in place, got moves %+v puts %+v", moves, puts)
	}
	if len(fs.find("POST", "/api/default/slos")) != 0 || len(fs.find("DELETE", "/api/default/slos/S1")) != 0 {
		t.Fatal("an apply of an existing SLO must never create or delete")
	}
}

func TestRawKindTellsTheNewKindsApart(t *testing.T) {
	cases := map[string]string{
		`{"name":"c","composite_condition":{},"trigger_condition":{"silence":1}}`:  "composite-alert",
		`{"name":"s","sli_type":"count","config":{}}`:                              "slo",
		`{"name":"y","type":"http","target":"https://example.com","locations":[]}`: "synthetic",
		`{"name":"a","query_condition":{},"trigger_condition":{}}`:                 "alert",
	}
	for body, want := range cases {
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(body), &obj); err != nil {
			t.Fatal(err)
		}
		k, err := rawKind(obj)
		if err != nil || k.name != want {
			t.Fatalf("%s: want %s, got %s %v", body, want, k.name, err)
		}
	}
}

func mustJSON(t *testing.T, v interface{}) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
