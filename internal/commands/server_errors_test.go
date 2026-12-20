package commands

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// echoSecrets are credentials a write sends: shorter than any old scrub threshold, and one that JSON and URLs escape
var echoSecrets = []string{"q7", "zX9", `S3cr/e"t-é`}

// echoForms are the ways a server reply may quote a credential of the request
var echoForms = map[string]func(string) string{
	"raw":     func(s string) string { return s },
	"json":    jsonInner,
	"slashes": func(s string) string { return strings.ReplaceAll(jsonInner(s), "/", `\/`) },
	"unicode": func(s string) string {
		var b strings.Builder
		for _, r := range s {
			fmt.Fprintf(&b, `\u%04x`, r)
		}
		return b.String()
	},
	"url":    url.QueryEscape,
	"base64": func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) },
}

func jsonInner(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

// echoLeaks names the forms of secret that out shows; a short form counts only as a whole word
func echoLeaks(out, secret string) []string {
	var found []string
	for name, form := range echoForms {
		f := form(secret)
		pattern := regexp.QuoteMeta(f)
		if len(f) < 4 {
			pattern = `(^|[^A-Za-z0-9])` + pattern + `($|[^A-Za-z0-9])`
		}
		if regexp.MustCompile(pattern).MatchString(out) {
			found = append(found, name)
		}
	}
	return found
}

// echoReply answers with the request body, the secret in it rewritten by form, as plain text or as a JSON message
func echoReply(secret string, form func(string) string, asJSON bool) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, _ *http.Request, body string) {
		echo := "refused: " + strings.ReplaceAll(body, inBody(body, secret), form(secret))
		if asJSON {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 400, "message": echo})
			return
		}
		http.Error(w, echo, http.StatusBadRequest)
	}
}

// inBody is secret as the request body holds it: JSON-escaped, or twice for YAML sent inside JSON
func inBody(body, secret string) string {
	if twice := jsonInner(jsonInner(secret)); strings.Contains(body, twice) && twice != jsonInner(secret) {
		return twice
	}
	return jsonInner(secret)
}

// credentialWrites are commands whose request carries secret, with the route that refuses them
func credentialWrites(t *testing.T, fs *fakeServer, secret string) map[string][]string {
	t.Helper()
	quoted, _ := json.Marshal(secret)
	identityRoutes(fs, "enterprise")
	orgAdminRoutes(fs)
	syntheticRoutes(fs)
	fs.json("GET /api/v2/default/folders/synthetics/name/default", map[string]interface{}{"folderId": "default", "name": "default"})
	dest := writeFile(t, "d.json", `{"name":"hook","type":"http","url":"https://example.com/hook","method":"post","template":"tpl","headers":{"Authorization":`+string(quoted)+`}}`)
	check := map[string]interface{}{}
	for k, v := range storedCheck {
		check[k] = v
	}
	check["name"] = "other"
	check["auth"] = map[string]interface{}{"type": "basic", "username": "bob", "password": secret}
	check["cookies"], check["variables"] = []interface{}{}, []interface{}{}
	check["config"] = map[string]interface{}{"method": "GET"}
	delete(check, "id")
	synthetic := writeFile(t, "s.json", mustJSON(t, check))
	collector := writeFile(t, "c.yaml", "exporters:\n  otlphttp:\n    endpoint: https://example.com\n    headers:\n      Authorization: "+string(quoted)+"\n")
	password := writeFile(t, "pw", secret)
	key := writeFile(t, "key", secret)
	return map[string][]string{
		"POST /api/default/alerts/destinations": {"destination", "create", "-f", dest},
		"POST /api/default/users":               {"user", "create", "--email", "new@example.com", "--role", "admin", "--password-file", password, "--yes"},
		"POST /api/default/synthetics":          {"synthetic", "create", "-f", synthetic},
		"POST /api/default/fleet/configs":       {"fleet", "config", "create", "c2", "-f", collector, "--yes"},
		"POST /api/default/cipher_keys":         {"cipher-key", "create", "k2", "--key-file", key, "--yes"},
		"POST /api/default/service_accounts":    {"service-account", "create", "--email", "new@example.com", "--first-name", secret, "--yes"},
	}
}

func TestCredentialWriteErrorsNeverEchoTheRequest(t *testing.T) {
	for _, secret := range echoSecrets {
		for formName, form := range echoForms {
			for _, asJSON := range []bool{false, true} {
				fs, srv := newFakeServer(t)
				for route, args := range credentialWrites(t, fs, secret) {
					fs.routes[route] = echoReply(secret, form, asJSON)
					stdout, stderr, err := runCLI(t, srv.URL, args...)
					sent := fs.find(strings.Fields(route)[0], strings.Fields(route)[1])
					if len(sent) == 0 || !strings.Contains(sent[len(sent)-1].Body, inBody(sent[len(sent)-1].Body, secret)) {
						t.Fatalf("%s: the request must carry the credential %q: %v %s", route, secret, err, stderr)
					}
					if err == nil || !strings.Contains(stderr, "400") || echoLeaks(stdout+stderr+err.Error(), secret) != nil ||
						strings.Contains(stdout+stderr+err.Error(), "refused:") {
						t.Errorf("%s with %q echoed as %s (json %t) leaked %v: %v\n%s%s", route, secret, formName, asJSON,
							echoLeaks(stdout+stderr, secret), err, stdout, stderr)
					}
				}
			}
		}
	}
}

func TestCredentialWriteErrorsKeepOnlyAllowlistedReplyParts(t *testing.T) {
	fs, srv := newFakeServer(t)
	writes := credentialWrites(t, fs, "hunter2")
	fs.routes["POST /api/default/alerts/destinations"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"code": 400, "trace_id": "0af7651916cd43dd8448eb211c80319c",
			"message": "Destination URL blocked by SSRF guard: headers.Authorization=hunter2 for https://example.com/hook"})
	}
	_, stderr, err := runCLI(t, srv.URL, writes["POST /api/default/alerts/destinations"]...)
	for _, want := range []string{"HTTP 400 Bad Request", `"Destination URL blocked by SSRF guard: (detail withheld)"`,
		"trace ID 0af7651916cd43dd8448eb211c80319c", "fields named: Authorization, headers, url;", "O2_SHOW_SERVER_ERRORS"} {
		if err == nil || !strings.Contains(stderr, want) {
			t.Fatalf("want %q in the summary: %v %s", want, err, stderr)
		}
	}
	if strings.Contains(stderr, "hunter2") || strings.Contains(stderr, "example.com/hook") {
		t.Fatalf("only allowlisted parts of the reply may be shown: %s", stderr)
	}
}

func TestShowServerErrorsStillScrubsEchoedCredentials(t *testing.T) {
	for _, secret := range echoSecrets {
		for formName, form := range echoForms {
			fs, srv := newFakeServer(t)
			args := credentialWrites(t, fs, secret)["POST /api/default/users"]
			fs.routes["POST /api/default/users"] = echoReply(secret, form, false)
			t.Setenv("O2_SHOW_SERVER_ERRORS", "true")
			stdout, stderr, err := runCLI(t, srv.URL, args...)
			if err == nil || !strings.Contains(stderr, "refused:") || echoLeaks(stdout+stderr, secret) != nil {
				t.Errorf("%q echoed as %s leaked %v with the reply shown: %v\n%s%s", secret, formName, echoLeaks(stdout+stderr, secret), err, stdout, stderr)
			}
		}
	}
}

func TestPlainWriteErrorsKeepTheServerMessage(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["POST /api/default/functions"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		http.Error(w, `{"code":400,"message":"error[E103]: unhandled fallible assignment"}`, http.StatusBadRequest)
	}
	file := writeFile(t, "f.json", `{"name":"fn","function":".a = parse_json(.b)","params":"row","transType":0}`)
	_, stderr, err := runCLI(t, srv.URL, "function", "create", "-f", file)
	if err == nil || !strings.Contains(stderr, "unhandled fallible assignment") {
		t.Fatalf("a write without credentials must show the server's message: %v %s", err, stderr)
	}
}

func TestFleetValidateScrubsEchoedCredentials(t *testing.T) {
	for _, secret := range echoSecrets {
		for formName, form := range echoForms {
			fs, srv := newFakeServer(t)
			orgAdminRoutes(fs)
			quoted, _ := json.Marshal(secret)
			collector := writeFile(t, "c.yaml", "extensions:\n  bearertokenauth:\n    token: "+string(quoted)+"\n")
			fs.routes["POST /api/default/fleet/configs/validate"] = func(w http.ResponseWriter, _ *http.Request, body string) {
				w.Header().Set("Content-Type", "application/json")
				text := "bad token in " + strings.ReplaceAll(body, inBody(body, secret), form(secret))
				_ = json.NewEncoder(w).Encode(map[string]interface{}{"issues": map[string]interface{}{"": []interface{}{
					map[string]interface{}{"severity": "error", "text": text}}}})
			}
			stdout, stderr, err := runCLI(t, srv.URL, "fleet", "config", "validate", "-f", collector)
			if err == nil || !strings.Contains(stdout, "bad token in") || echoLeaks(stdout+stderr, secret) != nil {
				t.Errorf("%q echoed as %s leaked %v: %v\n%s%s", secret, formName, echoLeaks(stdout+stderr, secret), err, stdout, stderr)
			}
		}
	}
}

func TestScrubSecretsRemovesEveryEchoedForm(t *testing.T) {
	for _, secret := range echoSecrets {
		for name, form := range echoForms {
			msg := fmt.Sprintf(`API error (status 400): {"message":"bad value %s for field"}`, form(secret))
			if got := scrubSecrets(msg, []string{secret}); echoLeaks(got, secret) != nil || !strings.Contains(got, "bad value") {
				t.Errorf("%q as %s: %s", secret, name, got)
			}
		}
	}
	if got := scrubSecrets("the q7 key was refused; q7x and xq7 are other words", []string{"q7"}); got != "the REDACTED_BY_O2_EXPORT key was refused; q7x and xq7 are other words" {
		t.Fatalf("a short credential must be removed as a whole word only: %s", got)
	}
}
