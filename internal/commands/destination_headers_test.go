package commands

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	k8syaml "sigs.k8s.io/yaml"
)

// hfSecret is a labelled Secret document holding key token as base64 data
func hfSecret(value string, labelled bool) string {
	labels := ""
	if labelled {
		labels = "  labels:\n    openobserve.ai/destination-headers: \"true\"\n"
	}
	return "apiVersion: v1\nkind: Secret\nmetadata:\n  name: hook-auth\n  namespace: team\n" + labels +
		"data:\n  token: \"" + base64.StdEncoding.EncodeToString([]byte(value)) + "\"\n"
}

// hfDestination is a Destination in namespace team whose X-Api-Key comes from Secret hook-auth, key key
func hfDestination(key string) string {
	return "apiVersion: openobserve.ai/v1alpha1\nkind: Destination\nmetadata:\n  name: hook\n  namespace: team\nspec:\n" +
		"  name: hook\n  type: http\n  url: https://example.com/in\n  method: post\n  template: tpl\n" +
		"  headers:\n    Content-Type: application/json\n" +
		"  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: " + key + "}\n"
}

// hfRoutes serves destination hook, once stored, with the headers the last write sent; fs.mu guards the stored copy
func hfRoutes(fs *fakeServer) *map[string]interface{} {
	var stored map[string]interface{}
	fs.json("GET /api/organizations", map[string]interface{}{"data": []map[string]string{{"identifier": "default", "name": "default"}}})
	fs.routes["GET /api/default/alerts/destinations"] = func(w http.ResponseWriter, r *http.Request, _ string) {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		list := []interface{}{}
		if stored != nil && r.URL.Query().Get("module") != "pipeline" {
			list = append(list, stored)
		}
		_ = json.NewEncoder(w).Encode(list)
	}
	fs.routes["GET /api/default/alerts/destinations/hook"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		if stored == nil {
			http.Error(w, `{"code":404,"message":"not found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(stored)
	}
	write := func(w http.ResponseWriter, _ *http.Request, body string) {
		fs.mu.Lock()
		defer fs.mu.Unlock()
		_ = json.Unmarshal([]byte(body), &stored)
		_ = json.NewEncoder(w).Encode(map[string]string{})
	}
	fs.routes["POST /api/default/alerts/destinations"] = write
	fs.routes["PUT /api/default/alerts/destinations/hook"] = write
	return &stored
}

// hfStore puts dest on the fake server under its lock, as the stored destination hook
func hfStore(fs *fakeServer, stored *map[string]interface{}, dest map[string]interface{}) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	*stored = dest
}

func sentHeaders(t *testing.T, req recordedRequest) map[string]string {
	t.Helper()
	var body struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal([]byte(req.Body), &body); err != nil {
		t.Fatal(err)
	}
	return body.Headers
}

func requestCount(fs *fakeServer) int {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return len(fs.requests)
}

func TestApplyDestinationHeadersFromSendsTheSecretValueAndPicksUpARotation(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	file := writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+hfDestination("token"))
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil || out != "created destination/hook\n" {
		t.Fatalf("apply: %v %q %s", err, out, stderr)
	}
	posts := fs.find("POST", "/api/default/alerts/destinations")
	if len(posts) != 1 || sentHeaders(t, posts[0])["X-Api-Key"] != "token-v1" || sentHeaders(t, posts[0])["Content-Type"] != "application/json" ||
		strings.Contains(posts[0].Body, "headersFrom") {
		t.Fatalf("the create must carry the Secret's value next to the plain header: %+v", posts)
	}
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err != nil || out != "destination/hook: no differences\n" {
		t.Fatalf("diff of the stored value: %v %q %s", err, out, stderr)
	}
	rotated := writeFile(t, "hook.yaml", hfSecret("token-v2", true)+"---\n"+hfDestination("token"))
	out, stderr, err := runCLI(t, srv.URL, "diff", "-f", rotated, "--crd")
	if err == nil || !strings.Contains(out, "destination/hook: 1 difference") || !strings.Contains(out, "spec.headers.X-Api-Key") ||
		strings.Contains(out+stderr, "token-v") {
		t.Fatalf("diff of a rotated Secret must show the header without either value: %v %q %s", err, out, stderr)
	}
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", rotated, "--crd"); err != nil || out != "updated destination/hook (1 field)\n" {
		t.Fatalf("apply of a rotated Secret: %v %q %s", err, out, stderr)
	}
	puts := fs.find("PUT", "/api/default/alerts/destinations/hook")
	if len(puts) != 1 || sentHeaders(t, puts[0])["X-Api-Key"] != "token-v2" {
		t.Fatalf("the update must carry the rotated value: %+v", puts)
	}
}

func TestDestinationHeadersFromValueIsScrubbedFromErrors(t *testing.T) {
	const value = `s3cr<et>&"v/al ue+`
	forms := []string{value, `s3cr\u003cet\u003e\u0026\"v/al ue+`, `s3cr<et>&\"v\/al ue+`, base64.StdEncoding.EncodeToString([]byte(value)),
		"s3cr%3Cet%3E%26%22v%2Fal+ue%2B"}
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	fs.routes["POST /api/default/alerts/destinations"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "bad header " + strings.Join(forms, " | ")})
	}
	file := writeFile(t, "hook.yaml", hfSecret(value, true)+"---\n"+hfDestination("token"))
	for _, show := range []string{"", "true"} {
		for _, args := range [][]string{{"apply", "-f", file, "--crd"}} {
			t.Setenv(envShowServerErrors, show)
			stdout, stderr, err := runCLI(t, srv.URL, args...)
			if err == nil {
				t.Fatalf("%v: the refused create must fail", args)
			}
			out := stdout + stderr + err.Error()
			for _, f := range forms {
				if strings.Contains(out, f) {
					t.Fatalf("%s=%q, %v: the error holds the value as %q:\n%s", envShowServerErrors, show, args, f, out)
				}
			}
			if show == "true" && !strings.Contains(out, "bad header") {
				t.Fatalf("%v: the server's message must still be shown:\n%s", args, out)
			}
		}
	}
}

func TestApplyWritesNothingWhenALaterDestinationLacksItsSecret(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	first := strings.NewReplacer("name: hook\n  namespace", "name: first\n  namespace", "  name: hook\n  type", "  name: first\n  type",
		"  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "").Replace(hfDestination("token"))
	file := writeFile(t, "hooks.yaml", first+"---\n"+hfDestination("token"))
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err == nil || !strings.Contains(stderr+err.Error(), "is not in the files") || requestCount(fs) != 0 {
		t.Fatalf("a missing Secret must stop the whole apply before any request: %v %s (%d requests)", err, stderr, requestCount(fs))
	}
}

// refusedBeforeAnyRequest runs each command on file and wants it to fail with want, without a request or a printed value
func refusedBeforeAnyRequest(t *testing.T, fs *fakeServer, url, file, want string, commands ...string) {
	t.Helper()
	for _, command := range commands {
		args := append(strings.Fields(command), "-f", file, "--crd")
		fs.mu.Lock()
		fs.requests = nil
		fs.mu.Unlock()
		stdout, stderr, err := runCLI(t, url, args...)
		out := stdout + stderr
		if err != nil {
			out += err.Error()
		}
		if err == nil || !strings.Contains(out, want) || requestCount(fs) != 0 || strings.Contains(out, "v4lue-secret") {
			t.Fatalf("%v: want a refusal with %q before any request, got %v (%d requests)\n%s", args, want, err, requestCount(fs), out)
		}
	}
}

// allCommands are the commands that resolve headersFrom; destination create and update refuse it
var allCommands = []string{"apply", "diff"}

func TestDestinationHeadersFromNamespaceMustMatchExactly(t *testing.T) {
	unset := func(doc string) string { return strings.Replace(doc, "  namespace: team\n", "", 1) }
	cases := map[string]string{
		"Destination without a namespace": hfSecret("v4lue-secret", true) + "---\n" + unset(hfDestination("token")),
		"Secret without a namespace":      unset(hfSecret("v4lue-secret", true)) + "---\n" + hfDestination("token"),
	}
	for name, file := range cases {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		t.Run(name, func(t *testing.T) {
			refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hook.yaml", file), "is not in the files", allCommands...)
		})
	}
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	both := writeFile(t, "hook.yaml", unset(hfSecret("token-v1", true))+"---\n"+unset(hfDestination("token")))
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", both, "--crd"); err != nil {
		t.Fatalf("two documents without a namespace share one: %v %s", err, stderr)
	}
	if posts := fs.find("POST", "/api/default/alerts/destinations"); len(posts) != 1 || sentHeaders(t, posts[0])["X-Api-Key"] != "token-v1" {
		t.Fatalf("create without namespaces: %+v", posts)
	}
}

func TestApplyRefusesAnUndecodableDestinationWithHeadersFrom(t *testing.T) {
	first := strings.NewReplacer("name: hook\n  namespace", "name: first\n  namespace", "  name: hook\n  type", "  name: first\n  type",
		"  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "").Replace(hfDestination("token"))
	cases := map[string]string{
		"numeric key and no Secret": first + "---\n" + hfDestination("123"),
		"string skipTlsVerify":      first + "---\n" + hfSecret("v4lue-secret", true) + "---\n" + hfDestination("token") + "  skipTlsVerify: \"false\"\n",
	}
	for name, file := range cases {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		t.Run(name, func(t *testing.T) {
			refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hooks.yaml", file), "not a valid Destination", "apply", "diff")
		})
	}
}

func TestDestinationHeadersFromNeedsAType(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	file := writeFile(t, "hook.yaml", hfSecret("v4lue-secret", true)+"---\n"+strings.Replace(hfDestination("token"), "  type: http\n", "", 1))
	refusedBeforeAnyRequest(t, fs, srv.URL, file, "spec.type is required with headersFrom", allCommands...)
}

func TestSecretValuesAreReadExactlyAsWrittenOrRefused(t *testing.T) {
	secret := func(field, scalar string) string {
		return "apiVersion: v1\nkind: Secret\nmetadata:\n  name: hook-auth\n  namespace: team\n  labels:\n" +
			"    openobserve.ai/destination-headers: \"true\"\n" + field + ":\n  token: " + scalar + "\n"
	}
	kept := map[string]string{"'01234567'": "01234567", `"1e300000"`: "1e300000", "'2026-12-24'": "2026-12-24", "!!str 01234567": "01234567",
		"token-v1 #not a comment": "token-v1"}
	for scalar, sent := range kept {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hook.yaml", secret("stringData", scalar)+"---\n"+hfDestination("token"))
		for _, command := range []string{"apply"} {
			fs.mu.Lock()
			fs.requests = nil
			fs.mu.Unlock()
			if _, stderr, err := runCLI(t, srv.URL, append(strings.Fields(command), "-f", file, "--crd")...); err != nil {
				t.Fatalf("%s, %s: %v %s", scalar, command, err, stderr)
			}
			if posts := fs.find("POST", "/api/default/alerts/destinations"); len(posts) != 1 || sentHeaders(t, posts[0])["X-Api-Key"] != sent {
				t.Fatalf("%s, %s: want header %q, got %+v", scalar, command, sent, posts)
			}
		}
	}
	refused := map[string]string{"0123": "stringData", "1e3": "stringData", "true": "stringData", "null": "stringData", "": "stringData",
		"2026-12-24": "stringData", "1234": "data"}
	for scalar, field := range refused {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hook.yaml", secret(field, scalar)+"---\n"+hfDestination("token"))
		refusedBeforeAnyRequest(t, fs, srv.URL, file, "Secret hook-auth: "+field+".token is not a string; quote the value", allCommands...)
	}
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{}, "total": 0})
	synthetic := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\nstringData:\n  username: alice\n  password: 0123\n---\n" +
		"apiVersion: openobserve.ai/v1alpha1\nkind: Synthetic\nmetadata:\n  name: shop\nspec:\n  name: shop\n  type: http\n" +
		"  target: https://example.com/shop\n  locations: [l1]\n  enabled: false\n  auth:\n    type: basic\n    secretRef: {name: creds}\n"
	quoted := strings.Replace(strings.Replace(synthetic, "password: 0123", "password: '0123'", 1), "username: alice", "username: yes", 1)
	if _, stderr, err := runCLI(t, srv.URL, "synthetic", "create", "-f", writeFile(t, "kept.yaml", quoted), "--crd"); err != nil {
		t.Fatalf("a quoted Synthetic value: %v %s", err, stderr)
	}
	if posts := fs.find("POST", "/api/default/synthetics"); len(posts) != 1 || !strings.Contains(posts[0].Body, `"password":"0123"`) ||
		!strings.Contains(posts[0].Body, `"username":"yes"`) {
		t.Fatalf("a Synthetic's string values must be sent exactly as written: %+v", posts)
	}
	fs.mu.Lock()
	fs.requests = nil
	fs.mu.Unlock()
	for _, args := range [][]string{{"synthetic", "create"}, {"apply"}} {
		_, stderr, err := runCLI(t, srv.URL, append(args, "-f", writeFile(t, "shop.yaml", synthetic), "--crd")...)
		if err == nil || !strings.Contains(stderr+err.Error(), "Secret creds: stringData.password is not a string") || strings.Contains(stderr, "0123") ||
			len(fs.find("POST", "/api/default/synthetics")) != 0 {
			t.Fatalf("%v: a Synthetic's Secret value that is no string must be refused: %v %s", args, err, stderr)
		}
	}
}

func TestResolvedHeadersAreComparedExactlyAndNeverShown(t *testing.T) {
	fs, srv := newFakeServer(t)
	stored := hfRoutes(fs)
	hfStore(fs, stored, map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in", "method": "post", "template": "tpl",
		"output_format": "json", "headers": map[string]string{"X-Api-Key": "token-v1\n", "Content-Type": "application/json"}})
	file := writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+hfDestination("token"))
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err == nil || !strings.Contains(out, "spec.headers.X-Api-Key: differs (secret, not shown)") {
		t.Fatalf("a stored value with an extra LF must differ: %v %q %s", err, out, stderr)
	}
	reference := writeFile(t, "ref.yaml", hfSecret("Bearer ${env:EXAMPLE}", true)+"---\n"+hfDestination("token"))
	for _, args := range [][]string{{"diff", "-f", reference, "--crd"}, {"apply", "-f", reference, "--crd", "--dry-run"}} {
		out, stderr, _ := runCLI(t, srv.URL, args...)
		if strings.Contains(out+stderr, "EXAMPLE") || !strings.Contains(out, "spec.headers.X-Api-Key: differs (secret, not shown)") {
			t.Fatalf("%v: a resolved value must never be shown:\n%s%s", args, out, stderr)
		}
	}
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil || out != "updated destination/hook (1 field)\n" {
		t.Fatalf("apply must rewrite the value without the LF: %v %q %s", err, out, stderr)
	}
}

func TestEveryHeadersFromEntryIsResolved(t *testing.T) {
	// Both Secrets hold key token, so a resolver that reuses the first Secret name sends the wrong second value.
	two := func(second string, labelled bool) string {
		other := strings.Replace(hfSecret(second, labelled), "name: hook-auth", "name: hook-other", 1)
		return hfSecret("token-v1", true) + "---\n" + other + "---\n" +
			hfDestination("token") + "    - name: X-Second\n      valueFrom: {name: hook-other, key: token}\n"
	}
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "hook.yaml", two("second-1", true)), "--crd"); err != nil {
		t.Fatalf("apply: %v %s", err, stderr)
	}
	posts := fs.find("POST", "/api/default/alerts/destinations")
	if len(posts) != 1 || sentHeaders(t, posts[0])["X-Api-Key"] != "token-v1" || sentHeaders(t, posts[0])["X-Second"] != "second-1" {
		t.Fatalf("both headers must be sent from their own Secrets: %+v", posts)
	}
	if out, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "hook.yaml", two("second-2", true)), "--crd"); err != nil ||
		out != "updated destination/hook (1 field)\n" {
		t.Fatalf("rotating the second Secret: %v %q %s", err, out, stderr)
	}
	puts := fs.find("PUT", "/api/default/alerts/destinations/hook")
	if len(puts) != 1 || sentHeaders(t, puts[0])["X-Api-Key"] != "token-v1" || sentHeaders(t, puts[0])["X-Second"] != "second-2" {
		t.Fatalf("the update must carry both, the second rotated: %+v", puts)
	}
	missing := strings.Replace(two("second-3", true), "{name: hook-other, key: token}", "{name: hook-other, key: absent}", 1)
	refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hook.yaml", missing), `Secret hook-other has no key "absent"`, allCommands...)
	refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hook.yaml", two("second-3", false)), "Secret hook-other is not labelled", allCommands...)
	for _, value := range []string{`"false"`, `"yes"`, `"TRUE"`} {
		labelled := strings.Replace(two("second-3", true), "name: hook-other\n  namespace: team\n  labels:\n    openobserve.ai/destination-headers: \"true\"",
			"name: hook-other\n  namespace: team\n  labels:\n    openobserve.ai/destination-headers: "+value, 1)
		if labelled == two("second-3", true) {
			t.Fatal("the label was not replaced")
		}
		refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hook.yaml", labelled), "Secret hook-other is not labelled", allCommands...)
	}
}

func TestSecretMetadataMustBeStrings(t *testing.T) {
	unsetDest := strings.Replace(hfDestination("token"), "  namespace: team\n", "", 1)
	cases := map[string]struct{ file, want string }{
		"numeric namespace": {strings.Replace(hfSecret("token-v1", true), "namespace: team", "namespace: 123", 1) + "---\n" + unsetDest,
			"Secret hook-auth: metadata.namespace must be a string"},
		"unquoted label value": {strings.Replace(hfSecret("token-v1", true), `destination-headers: "true"`, "destination-headers: true", 1) + "---\n" +
			hfDestination("token"), "Secret hook-auth: metadata.labels must map names to strings"},
	}
	for name, c := range cases {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		t.Run(name, func(t *testing.T) {
			refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hook.yaml", c.file), c.want, allCommands...)
		})
	}
}

func TestSecretMergeKeysAndMisspelledFieldsAreRefused(t *testing.T) {
	head := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: hook-auth\n  namespace: team\n  labels:\n    openobserve.ai/destination-headers: \"true\"\n"
	cases := map[string]struct{ secret, want string }{
		"merged stringData": {head + "<<: {stringData: {token: 2026-12-24}}\n", "Secret hook-auth: a YAML merge key (<<) is not allowed in a Secret"},
		"merge inside data": {head + "stringData:\n  <<: {token: 2026-12-24}\n", "a YAML merge key (<<) is not allowed in a Secret"},
		"stringdata":        {head + "stringdata:\n  token: 2026-12-24\n", "Secret hook-auth: stringdata must be spelled stringData"},
	}
	for name, c := range cases {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hook.yaml", c.secret+"---\n"+hfDestination("token"))
		t.Run(name, func(t *testing.T) { refusedBeforeAnyRequest(t, fs, srv.URL, file, c.want, allCommands...) })
	}
}

func TestHeadersFromSpellingIsChecked(t *testing.T) {
	first := strings.NewReplacer("name: hook\n  namespace", "name: first\n  namespace", "  name: hook\n  type", "  name: first\n  type",
		"  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "").Replace(hfDestination("token"))
	cases := map[string]struct{ dest, want string }{
		"HeadersFrom": {strings.Replace(hfDestination("123"), "headersFrom:", "HeadersFrom:", 1), "spec.HeadersFrom must be spelled headersFrom"},
		"valuefrom":   {strings.Replace(hfDestination("token"), "valueFrom:", "valuefrom:", 1), "spec.headersFrom[0].valuefrom must be spelled valueFrom"},
		"Key":         {strings.Replace(hfDestination("token"), "key: token", "Key: token", 1), "spec.headersFrom[0].valueFrom.Key must be spelled key"},
	}
	for name, c := range cases {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hooks.yaml", first+"---\n"+hfSecret("token-v1", true)+"---\n"+c.dest)
		t.Run(name, func(t *testing.T) { refusedBeforeAnyRequest(t, fs, srv.URL, file, c.want, "apply", "diff") })
	}
}

func TestTwoDestinationDocumentsForOneServerDestinationAreRefused(t *testing.T) {
	in := func(doc, ns string) string { return strings.ReplaceAll(doc, "namespace: team", "namespace: "+ns) }
	file := writeFile(t, "hooks.yaml", in(hfSecret("dev-value-1", true), "dev")+"---\n"+in(hfDestination("token"), "dev")+"---\n"+
		in(hfSecret("prod-value-1", true), "prod")+"---\n"+in(hfDestination("token"), "prod"))
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	refusedBeforeAnyRequest(t, fs, srv.URL, file, "both write destination hook in organization default", "apply", "diff")
}

func TestOrganizationSpellingsOfOneTargetAreRefused(t *testing.T) {
	in := func(doc, ns, org string) string {
		return strings.Replace(strings.ReplaceAll(doc, "namespace: team", "namespace: "+ns), "  name: hook\n  type", "  name: hook\n  org: "+org+"\n  type", 1)
	}
	file := writeFile(t, "hooks.yaml", in(hfSecret("dev-value-1", true), "dev", "")+"---\n"+in(hfDestination("token"), "dev", "Operations")+"---\n"+
		in(hfSecret("prod-value-1", true), "prod", "")+"---\n"+in(hfDestination("token"), "prod", "ops123"))
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	fs.json("GET /api/organizations", map[string]interface{}{"data": []map[string]string{{"identifier": "ops123", "name": "Operations"}}})
	for _, command := range []string{"apply", "diff"} {
		_, stderr, err := runCLI(t, srv.URL, command, "-f", file, "--crd")
		if err == nil || !strings.Contains(stderr+err.Error(), "both write destination hook in organization ops123") || fs.methods()["POST"]+fs.methods()["PUT"] != 0 ||
			len(fs.find("GET", "/api/ops123/alerts/destinations")) != 0 {
			t.Fatalf("%s: two spellings of one organization must be refused before any destination request: %v %s %v", command, err, stderr, fs.methods())
		}
	}
}

func TestLookalikeHeadersFromSpellingsAreRefused(t *testing.T) {
	fs, srv := newFakeServer(t)
	stored := hfRoutes(fs)
	hfStore(fs, stored, map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in", "method": "post", "template": "tpl",
		"headers": map[string]string{"X-Api-Key": "server-value", "Content-Type": "application/json"}})
	for _, spelling := range []string{"headers_from", "headers-from", "HEADERS_FROM"} {
		file := writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+strings.Replace(hfDestination("token"), "headersFrom:", spelling+":", 1))
		refusedBeforeAnyRequest(t, fs, srv.URL, file, "spec."+spelling+" must be spelled headersFrom", allCommands...)
		entry := writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+strings.Replace(hfDestination("token"), "valueFrom:", "value_from:", 1))
		refusedBeforeAnyRequest(t, fs, srv.URL, entry, "spec.headersFrom[0].value_from must be spelled valueFrom", allCommands...)
	}
}

func TestDestinationNamespaceSpellingIsChecked(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	file := writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+strings.Replace(hfDestination("token"), "  namespace: team\n", "  nameSpace: team\n", 1))
	refusedBeforeAnyRequest(t, fs, srv.URL, file, "metadata.nameSpace must be spelled namespace", allCommands...)
}

func TestDeleteByFileNeedsNoHeaderValues(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	fs.json("DELETE /api/default/alerts/destinations/hook", map[string]string{})
	if _, stderr, err := runCLI(t, srv.URL, "delete", "destination", "-f", writeFile(t, "d.yaml", hfDestination("token"))); err != nil ||
		len(fs.find("DELETE", "/api/default/alerts/destinations/hook")) != 1 {
		t.Fatalf("delete uses only the Destination's name and organization, so a missing Secret does not stop it: %v %s", err, stderr)
	}
}

func TestDestinationHeadersFromIsRefusedBeforeAnyRequest(t *testing.T) {
	plain := func(header string) string {
		return strings.Replace(hfDestination("token"), "    Content-Type: application/json\n", "    "+header+": plain\n", 1)
	}
	// Refusals worded by the operator are expected in its own words, so a rewording there cannot fail this test.
	problem := func(v string) string { return openobserve.HeaderValueProblem([]byte(v)) }
	admission := func(dest string) string {
		var obj o2types.OpenObserveDestination
		if err := k8syaml.Unmarshal([]byte(dest), &obj); err != nil {
			t.Fatal(err)
		}
		return openobserve.HeadersFromErrors(obj.Spec)[0]
	}
	long := strings.Repeat("v", openobserve.MaxHeaderValueBytes+1)
	repeated := hfDestination("token") + "    - name: x-API-key\n      valueFrom: {name: hook-auth, key: token}\n"
	email := strings.Replace(hfDestination("token"), "type: http", "type: email", 1)
	cases := map[string]struct {
		file string
		want string
	}{
		"no Secret document":     {hfDestination("token"), "Secret hook-auth, key \"token\", is not in the files"},
		"Secret in another ns":   {strings.Replace(hfSecret("v4lue-secret", true), "namespace: team", "namespace: other", 1) + "---\n" + hfDestination("token"), "is not in the files"},
		"no such key":            {hfSecret("v4lue-secret", true) + "---\n" + hfDestination("other"), `Secret hook-auth has no key "other"`},
		"unlabelled":             {hfSecret("v4lue-secret", false) + "---\n" + hfDestination("token"), "is not labelled openobserve.ai/destination-headers=true"},
		"empty":                  {hfSecret("", true) + "---\n" + hfDestination("token"), problem("")},
		"CR LF":                  {hfSecret("v4lue-secret\r\nX-Evil: 1", true) + "---\n" + hfDestination("token"), problem("v4lue-secret\r\nX-Evil: 1")},
		"NUL":                    {hfSecret("v4lue-secret\x00", true) + "---\n" + hfDestination("token"), problem("v4lue-secret\x00")},
		"not UTF-8":              {hfSecret("v4lue-secret\xff", true) + "---\n" + hfDestination("token"), problem("v4lue-secret\xff")},
		"shorter than 8 bytes":   {hfSecret("1234567", true) + "---\n" + hfDestination("token"), problem("1234567")},
		"longer than 8 KiB":      {hfSecret(long, true) + "---\n" + hfDestination("token"), problem(long)},
		"export placeholder":     {hfSecret(openobserve.SecretPlaceholder, true) + "---\n" + hfDestination("token"), "still holds " + openobserve.SecretPlaceholder},
		"case-variant of header": {hfSecret("v4lue-secret", true) + "---\n" + plain("x-api-key"), admission(plain("x-api-key"))},
		"repeated name":          {hfSecret("v4lue-secret", true) + "---\n" + repeated, admission(repeated)},
		"email destination":      {hfSecret("v4lue-secret", true) + "---\n" + email, admission(email)},
	}
	names := make([]string, 0, len(cases))
	for name := range cases {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		c := cases[name]
		if c.want == "" {
			t.Fatalf("%s: the operator gives no refusal to expect", name)
		}
		t.Run(name, func(t *testing.T) {
			fs, srv := newFakeServer(t)
			// The server holds the header, which must never fill an entry the files cannot.
			hfStore(fs, hfRoutes(fs), map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in", "method": "post",
				"template": "tpl", "headers": map[string]string{"X-Api-Key": "server-value", "Content-Type": "application/json"}})
			file := writeFile(t, "hook.yaml", c.file)
			refusedBeforeAnyRequest(t, fs, srv.URL, file, c.want, allCommands...)
			for _, args := range [][]string{{"apply", "-f", file, "--crd"}, {"diff", "-f", file, "--crd"}} {
				stdout, stderr, _ := runCLI(t, srv.URL, args...)
				if strings.Contains(stdout+stderr, "server-value") {
					t.Fatalf("%v: the refusal shows the server's value:\n%s%s", args, stdout, stderr)
				}
			}
		})
	}
}

// writeRefusal is the fixed message destination create and update give for a file with headersFrom
func writeRefusal(file string) string {
	return file + " has headersFrom, which o2 destination create and update do not resolve; convert it to a Destination CRD with " +
		"its Secret documents and apply it with: o2 apply -f " + file + " --crd"
}

func TestDestinationCreateAndUpdateRefuseHeadersFrom(t *testing.T) {
	short := "name: hook\ntype: http\nurl: https://example.com/in\n"
	files := map[string]string{
		"CRD":                     hfSecret("token-v1", true) + "---\n" + hfDestination("token"),
		"short form":              short + "headersFrom:\n  - name: X-Api-Key\n    valueFrom: {name: hook-auth, key: token}\n",
		"short form, null":        short + "headersFrom:\n",
		"short form, a mapping":   short + "headersFrom:\n  X-Api-Key: {name: hook-auth, key: token}\n",
		"HeadersFrom":             strings.Replace(hfDestination("token"), "headersFrom:", "HeadersFrom:", 1),
		"headers_from":            strings.Replace(hfDestination("token"), "headersFrom:", "headers_from:", 1),
		"misindented":             strings.Replace(hfDestination("token"), "  headersFrom:\n", "headersFrom:\n", 1),
		"in a later document":     strings.Replace(hfDestination("token"), "  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "", 1) + "---\n" + hfDestination("token"),
		"short form, aliased key": "field: &field headersFrom\n" + short + "*field :\n  - name: X-Api-Key\n    valueFrom: {name: hook-auth, key: token}\n",
		"CRD, aliased key":        "x-field: &field headersFrom\n" + strings.Replace(hfDestination("token"), "  headersFrom:\n", "  *field :\n", 1),
		"escaped YAML key":        strings.Replace(hfDestination("token"), "headersFrom:", `"headers\u0046rom":`, 1),
		"escaped short-form key":  short + `"headers\x46rom": []` + "\n",
		"escaped later key":       short + "---\n" + strings.Replace(hfDestination("token"), "headersFrom:", `"headers\U00000046rom":`, 1),
		"short form, merged key":  "base: &base {headersFrom: [{name: X-Api-Key}]}\n<<: *base\n" + short,
	}
	fs, srv := newFakeServer(t)
	stored := hfRoutes(fs)
	hfStore(fs, stored, map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in", "headers": map[string]string{"X-Api-Key": "server-value"}})
	for name, content := range files {
		file := writeFile(t, "hook.yaml", content)
		for _, command := range []string{"destination create", "destination update"} {
			fs.mu.Lock()
			fs.requests = nil
			fs.mu.Unlock()
			_, stderr, err := runCLI(t, srv.URL, append(strings.Fields(command), "-f", file, "--crd")...)
			want := writeRefusal(file)
			if err == nil || !strings.Contains(stderr+err.Error(), want) || requestCount(fs) != 0 {
				t.Fatalf("%s, %s: want %q before any request, got %v %s (%d requests)", name, command, want, err, stderr, requestCount(fs))
			}
		}
	}
	plain := writeFile(t, "plain.yaml", strings.Replace(hfDestination("token"), "  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "", 1))
	if _, stderr, err := runCLI(t, srv.URL, "destination", "update", "-f", plain, "--crd"); err != nil || len(fs.find("PUT", "/api/default/alerts/destinations/hook")) != 1 {
		t.Fatalf("a file without headersFrom updates as on main: %v %s", err, stderr)
	}
}

func TestMisplacedHeadersFromIsRefused(t *testing.T) {
	cases := map[string]struct{ file, want string }{
		"at the root":    {strings.Replace(hfDestination("token"), "  headersFrom:\n", "headersFrom:\n", 1), "headersFrom must be spec.headersFrom"},
		"under metadata": {strings.Replace(hfDestination("token"), "spec:\n", "  headers_from: []\nspec:\n", 1), "metadata.headers_from must be spec.headersFrom"},
	}
	for name, c := range cases {
		fs, srv := newFakeServer(t)
		hfStore(fs, hfRoutes(fs), map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in", "method": "post",
			"template": "tpl", "headers": map[string]string{"X-Api-Key": "server-value", "Content-Type": "application/json"}})
		t.Run(name, func(t *testing.T) {
			refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hook.yaml", c.file), c.want, allCommands...)
		})
	}
}

func TestDateShapedDestinationStringsStayAsWrittenInApply(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	secret := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: hook-auth\n  namespace: team\n  labels:\n" +
		"    openobserve.ai/destination-headers: \"true\"\nstringData:\n  2026-12-24: token-v1\n"
	dest := strings.Replace(strings.Replace(hfDestination("2026-12-24"), "    Content-Type: application/json\n",
		"    Content-Type: application/json\n    X-Version: 2026-12-24\n", 1), "  template: tpl\n", "  template: 2026-12-24\n", 1)
	file := writeFile(t, "hook.yaml", secret+"---\n"+dest)
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
		t.Fatalf("apply: %v %s", err, stderr)
	}
	posts := fs.find("POST", "/api/default/alerts/destinations")
	if len(posts) != 1 || sentHeaders(t, posts[0])["X-Api-Key"] != "token-v1" || sentHeaders(t, posts[0])["X-Version"] != "2026-12-24" ||
		!strings.Contains(posts[0].Body, `"template":"2026-12-24"`) {
		t.Fatalf("date-shaped strings of a Destination must be read as written: %+v", posts)
	}
	if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err != nil || out != "destination/hook: no differences\n" {
		t.Fatalf("diff after apply: %v %q %s", err, out, stderr)
	}
}

func TestRawDestinationWritesRefuseHeadersFrom(t *testing.T) {
	bodies := map[string]string{
		"headersFrom":  `{"name":"hook","type":"http","url":"https://example.com/in","headersFrom":[{"name":"X-Api-Key","valueFrom":{"name":"hook-auth","key":"token"}}]}`,
		"HEADERSFROM":  `{"name":"hook","type":"http","url":"https://example.com/in","HEADERSFROM":[]}`,
		"headers_from": `{"name":"hook","type":"http","url":"https://example.com/in","headers_from":null}`,
	}
	fs, srv := newFakeServer(t)
	hfStore(fs, hfRoutes(fs), map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in", "headers": map[string]string{"X-Api-Key": "server-value"}})
	for name, body := range bodies {
		file := writeFile(t, "hook.json", body)
		for _, args := range [][]string{{"destination", "create", "-f", file}, {"create", "destination", "-f", file}, {"destination", "update", "-f", file},
			{"update", "destination", "-f", file}} {
			fs.mu.Lock()
			fs.requests = nil
			fs.mu.Unlock()
			_, stderr, err := runCLI(t, srv.URL, args...)
			if err == nil || !strings.Contains(stderr+err.Error(), writeRefusal(file)) || requestCount(fs) != 0 {
				t.Fatalf("%s, %v: a raw body with headersFrom must be refused before any request: %v %s (%d requests)", name, args, err, stderr, requestCount(fs))
			}
		}
		for _, command := range []string{"apply", "diff"} {
			fs.mu.Lock()
			fs.requests = nil
			fs.mu.Unlock()
			_, stderr, err := runCLI(t, srv.URL, command, "-f", file)
			if err == nil || !strings.Contains(stderr+err.Error(), "a raw API body cannot use headersFrom") || requestCount(fs) != 0 {
				t.Fatalf("%s, %s: raw headersFrom must stop the run before any request: %v %s (%d requests)", name, command, err, stderr, requestCount(fs))
			}
		}
	}
}

func TestDestinationWriteRefusesAFileItCannotScan(t *testing.T) {
	plain := strings.Replace(hfDestination("token"), "  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "", 1)
	for _, spelling := range []string{"headersFrom", "HEADERS_FROM", "headers-from"} {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		later := strings.Replace(hfDestination("token"), "headersFrom:", spelling+":", 1)
		file := writeFile(t, "hook.yaml", plain+"---\nlist: [unterminated\n---\n"+later)
		for _, command := range []string{"destination create", "destination update"} {
			_, stderr, err := runCLI(t, srv.URL, append(strings.Fields(command), "-f", file, "--crd")...)
			if err == nil || !strings.Contains(stderr+err.Error(), "document 2 is not valid YAML") || requestCount(fs) != 0 {
				t.Fatalf("%s, %s: a file that mentions headersFrom past a broken document must not be written: %v %s (%d requests)", spelling, command, err, stderr, requestCount(fs))
			}
		}
	}
	// Without headersFrom anywhere in its text, a broken later document is ignored, as on main, which reads the first.
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	file := writeFile(t, "hook.yaml", plain+"---\nlist: [unterminated\n")
	if _, stderr, err := runCLI(t, srv.URL, "destination", "create", "-f", file, "--crd"); err != nil || len(fs.find("POST", "/api/default/alerts/destinations")) != 1 {
		t.Fatalf("a file without headersFrom creates as on main: %v %s", err, stderr)
	}
}

func TestSecretKeysMustReadAsKubernetesReadsThem(t *testing.T) {
	head := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: hook-auth\n  namespace: team\n  labels:\n    openobserve.ai/destination-headers: \"true\"\nstringData:\n"
	// Kubernetes stores these plain keys as 83, 1000, true, true, 31 and 1.5, or refuses ~, so each must be quoted.
	for _, key := range []string{"0123", "1e3", "on", "yes", "0x1F", "1.50", "~"} {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hook.yaml", head+"  "+key+": token-v1\n---\n"+hfDestination("'"+key+"'"))
		t.Run(key, func(t *testing.T) {
			refusedBeforeAnyRequest(t, fs, srv.URL, file, "Secret hook-auth: stringData has a key Kubernetes would store differently; quote it", allCommands...)
		})
	}
	// These keys are stored as written, so a reference by the same text resolves.
	for key, ref := range map[string]string{"'0123'": "'0123'", "true": "'true'", "2026-12-24": "2026-12-24", "'on'": "'on'", "token": "token"} {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hook.yaml", head+"  "+key+": token-v1\n---\n"+hfDestination(ref))
		if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd"); err != nil {
			t.Fatalf("key %s: %v %s", key, err, stderr)
		}
		if posts := fs.find("POST", "/api/default/alerts/destinations"); len(posts) != 1 || sentHeaders(t, posts[0])["X-Api-Key"] != "token-v1" {
			t.Fatalf("key %s: want the value sent, got %+v", key, posts)
		}
	}
}

func TestLiteralKeysThatLookLikeHeadersFromAreKept(t *testing.T) {
	plain := strings.Replace(hfDestination("token"), "  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "", 1)
	crd := strings.NewReplacer("    Content-Type: application/json\n", "    Content-Type: application/json\n    Headers-From: europe\n",
		"  template: tpl\n", "  template: tpl\n  metadata:\n    headers_from: europe\n",
		"  namespace: team\n", "  namespace: team\n  labels: {headers-from: eu}\n  annotations: {headersFrom: eu}\n").Replace(plain)
	wrapped := strings.Replace(crd, "apiVersion: openobserve.ai/v1alpha1\nkind: Destination\n", "", 1)
	short := "name: hook\ntype: http\nurl: https://example.com/in\nheaders:\n  Headers-From: europe\n"
	raw := `{"name":"hook","type":"http","url":"https://example.com/in","headers":{"Headers-From":"europe"},"metadata":{"headers_from":"europe"}}`
	for name, c := range map[string]struct {
		file    string
		args    []string
		hasMeta bool
	}{
		"CRD, apply":                     {crd, []string{"apply", "--crd"}, true},
		"CRD, destination create":        {crd, []string{"destination", "create", "--crd"}, true},
		"spec-wrapped, create":           {wrapped, []string{"destination", "create", "--crd"}, true},
		"short form, destination create": {short, []string{"destination", "create", "--crd"}, false},
		"raw JSON, destination create":   {raw, []string{"destination", "create"}, true},
		"raw JSON, apply":                {raw, []string{"apply"}, true},
	} {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		file := writeFile(t, "hook.yaml", c.file)
		args := append(append(append([]string(nil), c.args[0]), c.args[1:len(c.args)]...), "-f", file)
		if _, stderr, err := runCLI(t, srv.URL, args...); err != nil {
			t.Fatalf("%s: a literal key must be kept as on main: %v %s", name, err, stderr)
		}
		posts := fs.find("POST", "/api/default/alerts/destinations")
		if len(posts) != 1 || sentHeaders(t, posts[0])["Headers-From"] != "europe" || (c.hasMeta && !strings.Contains(posts[0].Body, `"headers_from":"europe"`)) {
			t.Fatalf("%s: the literal header and metadata key must be sent as written: %+v", name, posts)
		}
		if strings.HasPrefix(name, "CRD, apply") {
			if out, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err != nil || out != "destination/hook: no differences\n" {
				t.Fatalf("%s: diff after apply: %v %q %s", name, err, out, stderr)
			}
		}
	}
}

func TestPlainAndHeadersFromDestinationsForOneTargetAreRefused(t *testing.T) {
	plain := strings.Replace(hfDestination("token"), "  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "", 1)
	in := func(doc, ns string) string { return strings.ReplaceAll(doc, "namespace: team", "namespace: "+ns) }
	pair := []string{in(hfSecret("prod-value-1", true), "prod") + "---\n" + in(hfDestination("token"), "prod"), in(plain, "dev")}
	for name, file := range map[string]string{"plain first": pair[1] + "---\n" + pair[0], "headersFrom first": pair[0] + "---\n" + pair[1]} {
		fs, srv := newFakeServer(t)
		hfRoutes(fs)
		t.Run(name, func(t *testing.T) {
			refusedBeforeAnyRequest(t, fs, srv.URL, writeFile(t, "hooks.yaml", file), "both write destination hook in organization default", allCommands...)
		})
	}
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	distinct := pair[0] + "---\n" + strings.ReplaceAll(in(plain, "dev"), "name: hook\n", "name: other\n")
	if _, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "hooks.yaml", distinct), "--crd"); err != nil {
		t.Fatalf("distinct targets apply: %v %s", err, stderr)
	}
}

func TestDateShapedSecretKeysResolveForEveryConsumer(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{}, "total": 0})
	fs.json("GET /api/v2/default/folders/synthetics/name/default", map[string]interface{}{"folderId": "default", "name": "default"})
	synthetic := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: creds\nstringData:\n  2026-12-24: test-new-value\n---\n" +
		"apiVersion: openobserve.ai/v1alpha1\nkind: Synthetic\nmetadata:\n  name: shop\nspec:\n  name: shop\n  type: http\n" +
		"  target: https://example.com/shop\n  locations: [l1]\n  enabled: false\n" +
		"  variables:\n    - name: KEY\n      secure: true\n      valueFrom: {name: creds, key: 2026-12-24}\n"
	if _, stderr, err := runCLI(t, srv.URL, "synthetic", "create", "-f", writeFile(t, "shop.yaml", synthetic), "--crd"); err != nil {
		t.Fatalf("synthetic create: %v %s", err, stderr)
	}
	if posts := fs.find("POST", "/api/default/synthetics"); len(posts) != 1 || !strings.Contains(posts[0].Body, "test-new-value") {
		t.Fatalf("a date-shaped key must resolve for a Synthetic variable: %+v", posts)
	}
	fs, srv = newFakeServer(t)
	enterpriseRoutes(fs)
	team := "apiVersion: v1\nkind: Secret\nmetadata: {name: people}\nstringData:\n  2026-12-24: b@example.com\n---\n" +
		"apiVersion: openobserve.ai/v1alpha1\nkind: OncallTeam\nmetadata: {name: team}\nspec:\n  configRef: {name: c}\n  name: team\n" +
		"  description: changed\n  members: [{emailFrom: {name: people, key: 2026-12-24}}]\n"
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "team.yaml", team), "--crd")
	if err != nil || strings.Contains(stderr, "is not in the files") {
		t.Fatalf("a date-shaped key must resolve for an OncallTeam emailFrom: %v %s", err, stderr)
	}
	sent := false
	fs.mu.Lock()
	for _, r := range fs.requests {
		sent = sent || strings.Contains(r.Body, "b@example.com")
	}
	fs.mu.Unlock()
	if !sent {
		t.Fatal("the OncallTeam write must carry the Secret's email")
	}
}

func TestRawJSONScanFollowsJSONNotYAML(t *testing.T) {
	for name, body := range map[string]string{
		"escaped supplementary character": `{"name":"hook","type":"http","url":"https://example.com/in","template":"tpl","metadata":{"description":"launch \ud83d\ude80"}}`,
		"repeated key":                    `{"name":"hook","type":"http","url":"https://example.com/in","template":"tpl","template":"tpl"}`,
	} {
		fs, srv := newFakeServer(t)
		hfStore(fs, hfRoutes(fs), map[string]interface{}{"name": "hook", "type": "http", "url": "https://example.com/in"})
		file := writeFile(t, "hook.json", body)
		for _, args := range [][]string{{"destination", "create", "-f", file}, {"destination", "update", "-f", file}} {
			if _, stderr, err := runCLI(t, srv.URL, args...); err != nil {
				t.Fatalf("%s, %v: valid JSON without headersFrom is sent as on main: %v %s", name, args, err, stderr)
			}
		}
	}
}

func TestSpecWrappedFileIsScannedAsACRD(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	plain := strings.Replace(hfDestination("token"), "  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: hook-auth, key: token}\n", "", 1)
	wrapped := strings.Replace(strings.Replace(plain, "apiVersion: openobserve.ai/v1alpha1\nkind: Destination\n", "", 1),
		"  namespace: team\n", "  namespace: team\n  headersFrom: [{name: X-Api-Key}]\n", 1)
	file := writeFile(t, "hook.yaml", wrapped)
	for _, command := range []string{"destination create", "destination update"} {
		_, stderr, err := runCLI(t, srv.URL, append(strings.Fields(command), "-f", file, "--crd")...)
		if err == nil || !strings.Contains(stderr+err.Error(), writeRefusal(file)) || requestCount(fs) != 0 {
			t.Fatalf("%s: headersFrom under metadata of a spec-wrapped file must be refused: %v %s (%d requests)", command, err, stderr, requestCount(fs))
		}
	}
}

func TestRawHeadersFromIsRefusedWhateverKindItLooksLike(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	file := writeFile(t, "hook.json", `{"name":"hook","type":"http","url":"https://example.com/in","body":"{}","headersFrom":[]}`)
	for _, command := range []string{"apply", "diff"} {
		fs.mu.Lock()
		fs.requests = nil
		fs.mu.Unlock()
		_, stderr, err := runCLI(t, srv.URL, command, "-f", file)
		if err == nil || !strings.Contains(stderr+err.Error(), "a raw API body cannot use headersFrom") || requestCount(fs) != 0 {
			t.Fatalf("%s: a raw body that reads as a template but carries headersFrom must be refused: %v %s (%d requests)", command, err, stderr, requestCount(fs))
		}
	}
}

// Delete still uses the first short-form document, not a later CRD.
func TestDeleteByFileKeepsFirstShortFormDestination(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	fs.json("DELETE /api/default/alerts/destinations/first", map[string]string{})
	file := writeFile(t, "mixed.yaml", "name: first\ntype: http\nurl: https://example.com/in\n---\n"+hfDestination("token"))
	if _, stderr, err := runCLI(t, srv.URL, "delete", "destination", "-f", file); err != nil ||
		len(fs.find("DELETE", "/api/default/alerts/destinations/first")) != 1 ||
		len(fs.find("DELETE", "/api/default/alerts/destinations/hook")) != 0 {
		t.Fatalf("delete must use only the first destination: %v %s", err, stderr)
	}
}
