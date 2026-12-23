package commands

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// destinationOriginRoutes serves the destination hook, whose header and URL carry credentials, for apply and update
func destinationOriginRoutes(fs *fakeServer) map[string]interface{} {
	dest := map[string]interface{}{"name": "hook", "type": "http", "url": "https://ops:urlpa55@hooks.example.com:8443/in?token=qt0ken", "method": "post",
		"template": "tpl", "headers": map[string]string{"Authorization": "Bearer s3cr3t"}, "output_format": "json"}
	fs.routes["GET /api/default/alerts/destinations"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		list := []interface{}{}
		if r.URL.Query().Get("module") != "pipeline" {
			list = append(list, dest)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
	fs.json("GET /api/organizations", map[string]interface{}{"data": []map[string]string{{"identifier": "default", "name": "default"}}})
	fs.json("GET /api/default/alerts/destinations/hook", dest)
	fs.json("PUT /api/default/alerts/destinations/hook", map[string]string{})
	return dest
}

func TestDestinationSecretsAreNeverKeptForAnotherEndpoint(t *testing.T) {
	fs, srv := newFakeServer(t)
	destinationOriginRoutes(fs)
	exported, _, err := runCLI(t, srv.URL, "get", "destination", "hook", "-o", "crd")
	if err != nil || strings.Contains(exported, "s3cr3t") || strings.Contains(exported, "urlpa55") {
		t.Fatalf("export: %v\n%s", err, exported)
	}
	edits := map[string][2]string{
		"hostname":    {"hooks.example.com:8443", "hooks.attacker.test:8443"},
		"port":        {"hooks.example.com:8443", "hooks.example.com:9443"},
		"scheme":      {"url: https://", "url: http://"},
		"user name":   {"//ops:", "//eve:"},
		"header only": {"ops:" + openobserve.SecretPlaceholder + "@hooks.example.com:8443/in?token=" + openobserve.SecretPlaceholder, "hooks.attacker.test/in"},
	}
	for name, edit := range edits {
		if !strings.Contains(exported, edit[0]) {
			t.Fatalf("%s: the export has no %q:\n%s", name, edit[0], exported)
		}
		file := writeFile(t, "d.yaml", strings.Replace(exported, edit[0], edit[1], 1))
		for _, args := range [][]string{{"apply", "-f", file, "--crd"}, {"destination", "update", "hook", "-f", file, "--crd"}} {
			stdout, stderr, err := runCLI(t, srv.URL, args...)
			if err == nil || !strings.Contains(stderr, "spec.headers.Authorization") || !strings.Contains(stderr, "differs from the server's endpoint") {
				t.Fatalf("%s change, %v: the server's credentials must not be kept: %v\n%s%s", name, args, err, stdout, stderr)
			}
			if out := stdout + stderr; strings.Contains(out, "s3cr3t") || strings.Contains(out, "urlpa55") || strings.Contains(out, "qt0ken") {
				t.Fatalf("%s change, %v: output shows a credential:\n%s", name, args, out)
			}
		}
	}
	if puts := fs.find("PUT", "/api/default/alerts/destinations/hook"); len(puts) != 0 {
		t.Fatalf("a destination on another endpoint was sent the server's credentials: %+v", puts)
	}
	same := writeFile(t, "same.yaml", strings.Replace(exported, "/in?", "/v2?", 1))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", same, "--crd"); err != nil {
		t.Fatalf("apply on the same origin: %v %s", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/alerts/destinations/hook")
	if len(puts) != 1 || !strings.Contains(puts[0].Body, `"Authorization":"Bearer s3cr3t"`) || !strings.Contains(puts[0].Body, "ops:urlpa55@hooks.example.com:8443/v2?token=qt0ken") {
		t.Fatalf("the same origin keeps every credential and the path edit: %+v", puts)
	}
}

// destination update --crd keeps a placeholder header when skipTlsVerify is true on both sides.
func TestDestinationUpdateKeepsAnUnchangedSkipTLSVerify(t *testing.T) {
	fs, srv := newFakeServer(t)
	dest := map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/a", "method": "post", "template": "tpl",
		"skip_tls_verify": true, "headers": map[string]string{"Authorization": "s3cr3t"}}
	fs.json("GET /api/default/alerts/destinations/hook", dest)
	fs.json("PUT /api/default/alerts/destinations/hook", map[string]string{})
	file := writeFile(t, "hook.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: Destination\nmetadata: {name: hook}\nspec:\n  configRef: {name: o2}\n"+
		"  name: hook\n  type: http\n  url: https://example.com/a\n  method: put\n  template: tpl\n  skipTlsVerify: true\n"+
		"  headers:\n    Authorization: "+openobserve.SecretPlaceholder+"\n")
	if _, stderr, err := runCLI(t, srv.URL, "destination", "update", "hook", "-f", file, "--crd"); err != nil {
		t.Fatalf("update: %v %s", err, stderr)
	}
	puts := fs.find("PUT", "/api/default/alerts/destinations/hook")
	if len(puts) != 1 || !strings.Contains(puts[0].Body, `"Authorization":"s3cr3t"`) {
		t.Fatalf("the update must keep the header: %+v", puts)
	}
}

func TestSyntheticCredentialsAreNeverKeptForAnotherTarget(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	stdout, _, _ := runCLI(t, srv.URL, "synthetic", "get", "home", "-o", "json")
	var body map[string]interface{}
	if err := json.Unmarshal([]byte(stdout), &body); err != nil {
		t.Fatal(err)
	}
	body["target"] = "https://attacker.test"
	file := writeFile(t, "home.json", mustJSON(t, body))
	_, stderr, err := runCLI(t, srv.URL, "synthetic", "update", "home", "-f", file)
	if err == nil || !strings.Contains(stderr, "target differs from the server's endpoint") || len(secretsIn(stderr)) != 0 {
		t.Fatalf("update with another target must not keep the credentials: %v %s", err, stderr)
	}
	crd, _, _ := runCLI(t, srv.URL, "synthetic", "get", "home", "-o", "crd")
	moved := writeFile(t, "home.yaml", strings.Replace(crd, "target: https://example.com", "target: https://attacker.test", 1))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", moved, "--crd"); err == nil || !strings.Contains(stderr, "target differs from the server's endpoint") {
		t.Fatalf("apply with another target must not keep the credentials: %v %s", err, stderr)
	}
	if puts := fs.find("PUT", "/api/default/synthetics/y1"); len(puts) != 0 {
		t.Fatalf("a check on another target was sent the server's credentials: %+v", puts)
	}
}

func TestFleetConfigCredentialsAreNeverRestoredIntoAnotherEndpoint(t *testing.T) {
	secret := strings.Repeat("s3cr", 5)
	collector := "extensions:\n  bearertokenauth:\n    token: " + secret + "\nexporters:\n  otlphttp:\n    endpoint: https://example.com/a\n" +
		"    headers:\n      X-Org-Key: " + secret + "\n    auth:\n      authenticator: bearertokenauth\n"
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	fs.json("GET /api/default/fleet/configs/c1/versions/1", map[string]interface{}{"yaml": collector})
	fs.json("GET /api/default/fleet/configs/c1", map[string]interface{}{"id": "c1", "description": "d", "latest_version": 1, "versions": []interface{}{}})
	export, _, _ := runCLI(t, srv.URL, "export", "--kind", "fleet-config")
	for _, host := range []string{"https://attacker.test/a", "https://example.com:8443/a", "http://example.com/a"} {
		edited := writeFile(t, "fc.yaml", strings.Replace(export, "https://example.com/a", host, 1))
		stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", edited, "--crd", "--yes")
		if err == nil || !strings.Contains(stderr, "exporters.otlphttp.endpoint differs from the server's endpoint") || strings.Contains(stdout+stderr, secret) {
			t.Fatalf("%s: apply must refuse to restore the credentials: %v %s %s", host, err, stdout, stderr)
		}
	}
	if posts := fs.find("POST", "/api/default/fleet/configs/c1/versions"); len(posts) != 0 {
		t.Fatalf("credentials were published for another endpoint: %+v", posts)
	}
}

func TestFleetConfigEveryDocumentIsRedactedAndCompared(t *testing.T) {
	secret, other := strings.Repeat("d0c2", 5), strings.Repeat("d0c3", 5)
	collector := "receivers:\n  otlp: {}\n---\nexporters:\n  otlphttp:\n    endpoint: https://example.com/a\n    headers:\n      X-Org-Key: " + secret + "\n"
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	fs.json("GET /api/default/fleet/configs/c1/versions/1", map[string]interface{}{"yaml": collector})
	fs.json("GET /api/default/fleet/configs/c1", map[string]interface{}{"id": "c1", "description": "d", "latest_version": 1, "versions": []interface{}{}})
	var shown strings.Builder
	for _, args := range [][]string{{"fleet", "config", "get", "c1", "--yaml"}, {"export", "--kind", "fleet-config"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, stderr)
		}
		shown.WriteString(stdout + stderr)
	}
	if out := shown.String(); strings.Contains(out, secret) || !strings.Contains(out, "REDACTED_BY_O2_EXPORT") || !strings.Contains(out, "otlp: {}") {
		t.Fatalf("a credential in document 2 was shown, or a document dropped:\n%s", out)
	}
	diffs := diffLines(collectorYAMLDiffs(collector+"---\nprocessors:\n  x:\n    password: "+other+"\n", collector))
	if strings.Contains(diffs, secret) || strings.Contains(diffs, other) || !strings.HasPrefix(diffs, "spec.yaml: server [") {
		t.Fatalf("a document added after the first must be compared, its credentials hidden:\n%s", diffs)
	}
	edited := strings.Replace(collector, "X-Org-Key: "+secret, "X-Org-Key: "+other, 1)
	if diffs := diffLines(collectorYAMLDiffs(edited, collector)); strings.Contains(diffs, secret) || strings.Contains(diffs, other) ||
		!strings.Contains(diffs, "spec.yaml.1.exporters.otlphttp.headers.X-Org-Key: differs (secret, not shown)") {
		t.Fatalf("a credential changed in document 2 must show as a hidden difference:\n%s", diffs)
	}
}
