package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// diffLines renders diffs as apply and diff print them
func diffLines(diffs []fieldDiff) string {
	var b strings.Builder
	for _, d := range diffs {
		b.WriteString(formatDiff("spec", d) + "\n")
	}
	return b.String()
}

// leaked names the secrets that out shows
func leaked(out string, secrets ...string) []string {
	var found []string
	for _, s := range secrets {
		if strings.Contains(out, s) {
			found = append(found, s)
		}
	}
	return found
}

func generic(t *testing.T, text string) map[string]interface{} {
	t.Helper()
	out := map[string]interface{}{}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDiffNeverShowsCredentialsInsideChangedArrays(t *testing.T) {
	for _, tc := range []struct {
		name         string
		server, file string
		rules        compareRules
		secrets      []string
		shown        []string
	}{
		{
			name:    "array addition",
			server:  `{"nodes":[{"name":"a"}]}`,
			file:    `{"nodes":[{"name":"a"},{"name":"b","config":{"password":"F1LEPASS","api_token":"F1LETOKEN"}}]}`,
			secrets: []string{"F1LEPASS", "F1LETOKEN"},
			shown:   []string{`"name":"b"`, "REDACTED_BY_O2_EXPORT"},
		},
		{
			name:    "array removal",
			server:  `{"nodes":[{"name":"a"},{"name":"gone","auth":{"token":"SRVT0KEN","client_secret":"SRVCS"}}]}`,
			file:    `{"nodes":[{"name":"a"}]}`,
			secrets: []string{"SRVT0KEN", "SRVCS"},
			shown:   []string{`"name":"gone"`},
		},
		{
			name:    "length change with nested credentials",
			server:  `{"config":{"steps":[{"action":"type","password":"STEPPASS1"}]}}`,
			file:    `{"config":{"steps":[{"action":"type","password":"STEPPASS1"},{"action":"click","secret":"STEPSECRET2"}]}}`,
			rules:   compareRules{partial: everyField, secret: syntheticSecretPath},
			secrets: []string{"STEPPASS1", "STEPSECRET2"},
			shown:   []string{`"action":"click"`},
		},
		{
			name:    "maps inside arrays",
			server:  `{"endpoints":[{"headers":{"Accept":"json","X-Api":"HDRVALUE"},"url":"https://bob:URLPASS@h.io/x?token=QT0KEN"}]}`,
			file:    `{"endpoints":{"url":"https://h.io/y"}}`,
			secrets: []string{"URLPASS", "QT0KEN", "HDRVALUE"},
			shown:   []string{`"Accept":"json"`, "@h.io/x", "h.io/y"},
		},
		{
			name:    "same-length list under a credential key",
			server:  `{"exporter":{"passwords":["P1","SRVP2"]}}`,
			file:    `{"exporter":{"passwords":["P1","F1LEP2"]}}`,
			secrets: []string{"SRVP2", "F1LEP2"},
			shown:   []string{"spec.exporter.passwords.1: differs (secret, not shown)"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := diffLines(compareValues(generic(t, tc.file), generic(t, tc.server), tc.rules))
			if found := leaked(out, tc.secrets...); len(found) > 0 {
				t.Fatalf("diff shows %v:\n%s", found, out)
			}
			for _, s := range tc.shown {
				if !strings.Contains(out, s) {
					t.Fatalf("diff must still show %q:\n%s", s, out)
				}
			}
		})
	}
}

func TestDiffHidesCredentialsOfHandBuiltDifferences(t *testing.T) {
	d := fieldDiff{path: []string{"settings"}, server: map[string]interface{}{"token": "SRVTOK", "ttl": 1.0},
		file: map[string]interface{}{"token": "F1LETOK", "ttl": 2.0}}
	out := formatDiff("spec", d)
	if found := leaked(out, "SRVTOK", "F1LETOK"); len(found) > 0 || !strings.Contains(out, `"ttl":2`) {
		t.Fatalf("a difference built outside compareValues must still be redacted: %s", out)
	}
	d = fieldDiff{path: []string{"url"}, server: "https://u:PW1@h/a", file: "https://u:PW2@h/a"}
	if out := formatDiff("spec", d); out != "spec.url: differs (secret, not shown)" {
		t.Fatalf("a difference only in a URL password must say so without values: %s", out)
	}
}

func TestCollectorYAMLDiffNeverShowsNestedCredentials(t *testing.T) {
	server := `receivers:
  prometheus:
    config:
      scrape_configs:
        - job_name: a
          basic_auth: {username: u, password: SRVPASS1}
exporters:
  otlphttp:
    endpoint: https://user:SRVURLPASS@collector.example.com/v1?api_key=SRVQKEY
    headers:
      - {name: X-Auth, value: SRVHDR1}
    password: SRVPARTIAL-${env:SUFFIX}
  otlp:
    headers: {X-Auth: SRVMAPHDR, Content-Type: json}
`
	file := `receivers:
  prometheus:
    config:
      scrape_configs:
        - job_name: a
          basic_auth: {username: u, password: SRVPASS1}
        - job_name: b
          authorization: {credentials: F1LECRED}
          bearer_token: F1LETOKEN
exporters:
  otlphttp:
    endpoint: https://user:F1LEURLPASS@collector2.example.com/v1?api_key=F1LEQKEY
    headers:
      - {name: X-Auth, value: F1LEHDR1}
      - {name: X-Other, value: F1LEHDR2}
    password: F1LEPARTIAL-${env:SUFFIX}
  otlp:
    headers: {X-Auth: F1LEMAPHDR, Content-Type: yaml}
`
	out := diffLines(collectorYAMLDiffs(file, server))
	secrets := []string{"SRVPASS1", "SRVURLPASS", "SRVQKEY", "SRVHDR1", "SRVPARTIAL", "F1LECRED", "F1LETOKEN", "F1LEURLPASS", "F1LEQKEY", "F1LEHDR1", "F1LEHDR2", "F1LEPARTIAL", "SRVMAPHDR", "F1LEMAPHDR"}
	if found := leaked(out, secrets...); len(found) > 0 {
		t.Fatalf("collector YAML diff shows %v:\n%s", found, out)
	}
	for _, s := range []string{`{"authorization":"REDACTED_BY_O2_EXPO`, "collector2.example.com", `Content-Type: server "json", file "yaml"`,
		"spec.yaml.exporters.otlp.headers.X-Auth: differs (secret, not shown)", "spec.yaml.exporters.otlphttp.password: differs (secret, not shown)"} {
		if !strings.Contains(out, s) {
			t.Fatalf("collector YAML diff must still show %q:\n%s", s, out)
		}
	}
	if out := diffLines(collectorYAMLDiffs("a: [unclosed\npassword: F1LE", "password: SRV")); leaked(out, "F1LE", "SRV") != nil {
		t.Fatalf("YAML that does not parse must be hidden whole: %s", out)
	}
}

func TestDiffHidesDestinationHeadersAndURLCredentials(t *testing.T) {
	fs, srv := newFakeServer(t)
	dest := map[string]interface{}{"name": "hook", "type": "http", "url": "https://ops:SRVURLPW@example.com/a?token=SRVQ", "method": "post",
		"template": "tpl", "headers": map[string]string{"Authorization": "Bearer SRVHDR", "X-Team": "SRVTEAM"}, "output_format": "json"}
	fs.routes["GET /api/default/alerts/destinations"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []interface{}{}
		if r.URL.Query().Get("module") != "pipeline" {
			list = append(list, dest)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
	typed := writeFile(t, "d.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Destination
metadata: {name: hook}
spec:
  configRef: {name: c}
  name: hook
  type: http
  url: https://ops:F1LEURLPW@example.com/b?token=F1LEQ
  method: post
  template: tpl
  headers: {Authorization: Bearer F1LEHDR, X-Extra: F1LEEXTRA}
`)
	raw := writeFile(t, "d.json", `{"name":"hook","type":"http","url":"https://ops:F1LEURLPW@example.com/b","template":"tpl",
		"headers":[{"Authorization":"Bearer F1LEHDR"}]}`)
	var shown strings.Builder
	for _, args := range [][]string{{"diff", "-f", typed, "--crd"}, {"apply", "-f", typed, "--crd", "--dry-run"}, {"diff", "-f", raw}} {
		stdout, stderr, _ := runCLI(t, srv.URL, args...)
		shown.WriteString(stdout + stderr)
	}
	out := shown.String()
	if found := leaked(out, "SRVURLPW", "SRVQ", "SRVHDR", "SRVTEAM", "F1LEURLPW", "F1LEQ", "F1LEHDR", "F1LEEXTRA"); len(found) > 0 {
		t.Fatalf("destination diff shows %v:\n%s", found, out)
	}
	if !strings.Contains(out, "spec.headers.Authorization: differs (secret, not shown)") || !strings.Contains(out, "headers: differs (secret, not shown)") {
		t.Fatalf("destination diff must name the differing headers:\n%s", out)
	}
}

func TestDiffHidesSyntheticAuthAndTargetCredentials(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	stored := map[string]interface{}{}
	for k, v := range storedCheck {
		stored[k] = v
	}
	stored["type"], stored["target"] = "ssh", "ssh://root:SRVTARGET@example.com"
	stored["config"] = map[string]interface{}{"auth": map[string]interface{}{"username": "root", "password": "SRVSSHPW", "secret": "SRVSSHKEY"},
		"steps": []interface{}{map[string]interface{}{"run": "uptime"}}}
	fs.json("GET /api/default/synthetics/y1", stored)
	typed := writeFile(t, "s.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Synthetic
metadata: {name: home}
spec:
  configRef: {name: c}
  name: home
  type: ssh
  target: ssh://root:F1LETARGET@example.org
  locations: [l1]
  enabled: false
  config:
    auth: {username: root, password: F1LESSHPW, private_key: F1LEPRIVATE}
    steps: [{run: uptime}, {run: id, api_key: F1LESTEPKEY}]
`)
	body := map[string]interface{}{}
	for k, v := range stored {
		body[k] = v
	}
	body["target"] = "ssh://root:F1LETARGET@example.com"
	body["auth"] = map[string]interface{}{"type": "basic", "username": "bob", "password": "F1LEAUTHPW"}
	body["config"] = map[string]interface{}{"auth": map[string]interface{}{"username": "root", "password": "F1LESSHPW"},
		"steps": []interface{}{map[string]interface{}{"run": "uptime"}, map[string]interface{}{"run": "id", "token": "F1LESTEPKEY"}}}
	raw := writeFile(t, "s.json", mustJSON(t, body))
	var shown strings.Builder
	for _, args := range [][]string{{"diff", "-f", typed, "--crd"}, {"apply", "-f", raw, "--dry-run"}} {
		stdout, stderr, _ := runCLI(t, srv.URL, args...)
		shown.WriteString(stdout + stderr)
	}
	out := shown.String()
	secrets := []string{"SRVTARGET", "SRVSSHPW", "SRVSSHKEY", "pa55word", "F1LETARGET", "F1LESSHPW", "F1LEPRIVATE", "F1LESTEPKEY", "F1LEAUTHPW"}
	if found := leaked(out, secrets...); len(found) > 0 {
		t.Fatalf("synthetic diff shows %v:\n%s", found, out)
	}
	for _, s := range []string{`"run":"id"`, "@example.org", "spec.auth.type: server \"basic\", file (unset)", "spec.config.auth.password: differs (secret, not shown)",
		"  ~ target: differs (secret, not shown)"} {
		if !strings.Contains(out, s) {
			t.Fatalf("synthetic diff must still show %q:\n%s", s, out)
		}
	}
}

func TestApplyErrorsNeverEchoRestoredCredentials(t *testing.T) {
	secret := "srv-" + strings.Repeat("t0k", 4)
	collector := "extensions:\n  bearertokenauth:\n    token: " + secret + "\nexporters:\n  otlphttp:\n    endpoint: https://ops:SRVURLPW@example.com/a\n"
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	fs.json("GET /api/default/fleet/configs/c1/versions/1", map[string]interface{}{"yaml": collector})
	fs.json("GET /api/default/fleet/configs/c1", map[string]interface{}{"id": "c1", "description": "d", "latest_version": 1, "versions": []interface{}{}})
	// A server that quotes the YAML it refuses must not make the CLI print the credentials it filled in.
	fs.routes["POST /api/default/fleet/configs/validate"] = func(w http.ResponseWriter, _ *http.Request, body string) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"issues": map[string]interface{}{"": []interface{}{
			map[string]interface{}{"severity": "error", "text": "bad document: " + body}}}})
	}
	export, _, err := runCLI(t, srv.URL, "export", "--kind", "fleet-config")
	if err != nil || strings.Contains(export, secret) {
		t.Fatalf("export: %v\n%s", err, export)
	}
	edited := writeFile(t, "fc.yaml", strings.Replace(export, "example.com/a", "example.com/b", 1))
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", edited, "--crd", "--yes")
	if err == nil || !strings.Contains(stderr, "refuses the yaml") || strings.Contains(stderr, "bad document") || leaked(stdout+stderr, secret, "SRVURLPW") != nil {
		t.Fatalf("a refused publish must count the findings, whose text quotes the YAML, without printing them: %v\n%s%s", err, stdout, stderr)
	}

	dest := map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/a", "method": "post", "template": "tpl",
		"headers": map[string]string{"Authorization": "Bearer SRVHDRVALUE"}}
	fs.routes["GET /api/default/alerts/destinations"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []interface{}{}
		if r.URL.Query().Get("module") != "pipeline" {
			list = append(list, dest)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
	fs.json("GET /api/default/alerts/destinations/hook", dest)
	fs.routes["PUT /api/default/alerts/destinations/hook"] = func(w http.ResponseWriter, _ *http.Request, body string) {
		http.Error(w, `{"code":400,"message":"invalid destination `+strings.ReplaceAll(body, `"`, `'`)+`"}`, http.StatusBadRequest)
	}
	exported, _, _ := runCLI(t, srv.URL, "get", "destination", "hook", "-o", "crd")
	file := writeFile(t, "d.yaml", strings.Replace(exported, "https://example.com/a", "https://example.com/b", 1))
	stdout, stderr, err = runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err == nil || !strings.Contains(stderr, "HTTP 400 Bad Request") || strings.Contains(stderr, "invalid destination") ||
		len(fs.find("PUT", "/api/default/alerts/destinations/hook")) != 1 || leaked(stdout+stderr, "SRVHDRVALUE") != nil {
		t.Fatalf("a refused update must not print the header the CLI kept: %v\n%s%s", err, stdout, stderr)
	}
}

func TestDiffHidesWhatTheFleetExportWithholds(t *testing.T) {
	server := "exporters:\n  otlphttp:\n    endpoint: https://user:SRVPW@a.example.com\n    authorization: Bearer ${env:TOKEN}\n" +
		"  raw:\n    endpoint: https://user:pa%zzSRVODD@b.example.com\n  lit:\n    password: SRVLIT-${env:SUFFIX}\n"
	file := "exporters:\n  otlphttp:\n    endpoint: https://user:F1LEPW@a2.example.com\n    authorization: Bearer ${env:OTHER}\n" +
		"  raw:\n    endpoint: https://user:pa%zzF1LEODD@b.example.com\n  lit:\n    password: F1LELIT-${env:SUFFIX}\n"
	out := diffLines(collectorYAMLDiffs(file, server))
	if found := leaked(out, "SRVPW", "F1LEPW", "SRVODD", "F1LEODD", "SRVLIT", "F1LELIT"); len(found) > 0 {
		t.Fatalf("diff shows %v:\n%s", found, out)
	}
	for _, s := range []string{"@a2.example.com", `file "Bearer ${env:OTHER}"`, "spec.yaml.exporters.raw.endpoint: differs (secret, not shown)",
		"spec.yaml.exporters.lit.password: differs (secret, not shown)"} {
		if !strings.Contains(out, s) {
			t.Fatalf("diff must show %q:\n%s", s, out)
		}
	}
	d := fieldDiff{path: []string{"endpoint"}, server: "https://user:SRVPW@h.example.com/a", file: "https://user:F1LEPW@h.example.com/b"}
	if out := formatDiff("spec", d); leaked(out, "SRVPW", "F1LEPW") != nil || !strings.Contains(out, "h.example.com/b") {
		t.Fatalf("a URL password must be hidden by value even where the path is not a credential: %s", out)
	}
}
