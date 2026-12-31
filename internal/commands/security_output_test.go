package commands

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/openobserve/o2-cli/v2/internal/config"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
)

// echoedAlert answers the alert read with storedAlert whose description is form, written into the JSON unescaped
func echoedAlert(form func(r *http.Request) string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		alert := map[string]interface{}{}
		for k, v := range storedAlert {
			alert[k] = v
		}
		alert["description"] = "ECHO_PLACEHOLDER"
		raw, _ := json.Marshal(alert)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(strings.Replace(string(raw), "ECHO_PLACEHOLDER", form(r), 1)))
	}
}

// echoedAlertList answers every alert listing with alert cpu, form written unescaped into a description field of the listing entry
func echoedAlertList(form func(r *http.Request) string) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"list":[{"alert_id":"a1","name":"cpu","folder_id":"f1","folder_name":"Ops","description":"%s"}]}`, form(r))
	}
}

func TestSecurityRepeatedCredentialsFailEveryRead(t *testing.T) {
	decoded := "root@example.com:" + testPassword
	encodedPassword := base64.StdEncoding.EncodeToString([]byte(testPassword))
	forms := map[string]func(r *http.Request) string{
		"header":           func(r *http.Request) string { return r.Header.Get("Authorization") },
		"token":            func(*http.Request) string { return basicToken },
		"user:password":    func(*http.Request) string { return decoded },
		"password":         func(*http.Request) string { return testPassword },
		"JSON-escaped":     func(*http.Request) string { return unicodeEscaped(testPassword, "%04x") },
		"base64 password":  func(*http.Request) string { return encodedPassword },
		"URL-encoded pair": func(*http.Request) string { return strings.ReplaceAll(decoded, "@", "%40") },
	}
	fs, srv := newFakeServer(t)
	exportRoutes(fs)
	clean, stderr, err := runCLI(t, srv.URL, "alert", "get", "cpu", "-o", "crd")
	if err != nil {
		t.Fatalf("a clean read failed: %v %s", err, stderr)
	}
	file := writeFile(t, "a.yaml", clean)
	cleanList := fs.routes["GET /api/v2/default/alerts"]
	for _, format := range []string{"json", "yaml"} {
		before := len(fs.find("GET", "/api/v2/default/alerts/a1"))
		if _, stderr, err := runCLI(t, srv.URL, "alert", "get", "cpu", "-o", format); err != nil ||
			len(fs.find("GET", "/api/v2/default/alerts/a1")) != before {
			t.Fatalf("clean alert get -o %s must not read by ID: %v %s", format, err, stderr)
		}
	}
	byID := [][]string{{"alert", "get", "cpu", "-o", "crd"}, {"export", "--kind", "alert"}, {"diff", "-f", file, "--crd"}}
	for name, form := range forms {
		// alert get -o json and -o yaml print the listing's entry and never read the alert by ID, so the listing echoes for them.
		for _, setup := range []struct {
			list        func(http.ResponseWriter, *http.Request, string)
			commands    [][]string
			refusedPath string
		}{
			{echoedAlertList(form), append([][]string{{"alert", "get", "cpu", "-o", "json"}, {"alert", "get", "cpu", "-o", "yaml"}}, byID...), "/api/v2/default/alerts"},
			{cleanList, byID, "/api/v2/default/alerts/a1"},
		} {
			fs.routes["GET /api/v2/default/alerts"] = setup.list
			fs.routes["GET /api/v2/default/alerts/a1"] = echoedAlert(form)
			for _, args := range setup.commands {
				before := len(fs.find("GET", "/api/v2/default/alerts/a1"))
				stdout, stderr, err := runCLI(t, srv.URL, args...)
				if err == nil || !strings.Contains(stderr, "the server reply repeated the request's credentials") {
					t.Fatalf("%s: %v did not fail closed: %v\n%s%s", name, args, err, stdout, stderr)
				}
				if !strings.Contains(stderr, "(GET "+setup.refusedPath+")") {
					t.Fatalf("%s: %v refused the wrong read: %s", name, args, stderr)
				}
				after := len(fs.find("GET", "/api/v2/default/alerts/a1"))
				want := before
				if setup.refusedPath == "/api/v2/default/alerts/a1" {
					want++
				}
				if after != want {
					t.Fatalf("%s: %v read by ID %d times, want %d", name, args, after-before, want-before)
				}
				if found := leaked(stdout+stderr, testPassword, basicToken, decoded, encodedPassword,
					unicodeEscaped(testPassword, "%04x"), unicodeEscaped(testPassword, "%04X")); len(found) > 0 {
					t.Fatalf("%s: %v printed %v:\n%s%s", name, args, found, stdout, stderr)
				}
			}
		}
	}
}

func TestSecurityReplyGuardRefusesBearerToken(t *testing.T) {
	const token = "Bearer-canary-t0ken-55"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, `{"description":%q}`, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	}))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := (&http.Client{Transport: &replyGuard{}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if !errors.Is(err, errRepeatedCredentials) || strings.Contains(string(body), token) {
		t.Fatalf("a reply repeating the Bearer token was handed on: %v %q", err, body)
	}
}

func TestSecurityReplyGuardPassesLargeCleanReplies(t *testing.T) {
	big := strings.Repeat(`{"name":"row","value":"`+strings.Repeat("z", 100)+`"},`, 20000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, big)
	}))
	t.Cleanup(srv.Close)
	client := testClient(t, srv.URL, true)
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/default/functions", nil)
	resp, err := client.Do(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || len(big) <= 1<<20 || string(body) != big {
		t.Fatalf("a %d-byte clean reply changed: %v, %d bytes", len(big), err, len(body))
	}
}

// guardRefuses reports whether the guard for a Basic login with password refuses reply, failing t when a passed reply changed
func guardRefuses(t *testing.T, password, reply string) bool {
	t.Helper()
	header := http.Header{}
	header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("u@example.com:"+password)))
	body, err := io.ReadAll(newCredentialGuard(io.NopCloser(strings.NewReader(reply)), replyGuardPieces(header)))
	refused := errors.Is(err, errRepeatedCredentials)
	if !refused && string(body) != reply {
		t.Fatalf("%q was changed to %q", reply, body)
	}
	return refused
}

func TestSecurityPasswordTripsOnlyAsAWord(t *testing.T) {
	for _, tc := range []struct {
		password, reply string
		refused         bool
	}{
		{"abc12", `{"name":"xabc12y","other":"abc12x","x":"zabc12"}`, false},
		{"abc12", `{"name":"abc12"}`, true},
		{"abc12", `abc12`, true},
		{"abc12", `password=abc12&next`, true},
		{"abc12", `{"note":"labc123"}`, false},
		{"Passw0rd-long1", `{"note":"xPassw0rd-long1y"}`, false},
		{"Passw0rd-long1", `{"note":"Passw0rd-long1"}`, true},
		{"abc12", `{"message":"login for root@example.com\nabc12"}`, true},
		{"abc12", `{"message":"tab\tabc12"}`, true},
		{"abc12", `{"message":"\u0041abc12"}`, true},
		{"abc12", `next?p%3Dabc12`, true},
		{"abc12", `{"message":"u@example.com:abc12"}`, true},
		{"password", `{"password":"x","type":"password"}`, false},
		{"12345678", `{"created_at":1712345678000,"id":"12345678"}`, false},
		{"default", `{"org_id":"default","role":"admin"}`, false},
		{"default", `{"note":"u@example.com:default"}`, true},
		{"password", `{"echo":"` + base64.StdEncoding.EncodeToString([]byte("password")) + `"}`, true},
		{"CorrectHorseBatteryStaple", `{"data":{"passcode":"CorrectHorseBatteryStaple"}}`, true},
		{"CorrectHorseBatteryStaple", `{"note":"xCorrectHorseBatteryStapley"}`, false},
		{"1234567890123456", `{"session":1234567890123456}`, true},
		{"Passw0rd-long1", "{\"message\":\"password \u201cPassw0rd-long1\u201d is too weak\"}", true},
		{"Passw0rd-long1", "\u5bc6\u7801\uff1aPassw0rd-long1", true},
		{"able1", `{"path":"C:\\table1"}`, true},
		{"able1", `{"path":"\\\table1"}`, true},
		{"abc12", `{"message":"{\"note\":\"login failed\\nabc12\"}"}`, true},
		{"abc12", `{"message":"{\"note\":\"\\u0041abc12\"}"}`, true},
	} {
		if got := guardRefuses(t, tc.password, tc.reply); got != tc.refused {
			t.Errorf("password %q, reply %q: refused %t, want %t", tc.password, tc.reply, got, tc.refused)
		}
	}
}

func TestSecurityRefusedWriteReplySaysTheWriteWasAccepted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") == "202" {
			w.WriteHeader(http.StatusAccepted)
		}
		_, _ = fmt.Fprintf(w, `{"headers":{"Authorization":%q}}`, r.Header.Get("Authorization"))
	}))
	t.Cleanup(srv.Close)
	header := "Basic " + basicToken
	for _, tc := range []struct {
		method, path, hint string
	}{
		{http.MethodPost, "/api/default/alerts/destinations", "the server answered HTTP 200: " + neutralWrite},
		{http.MethodPut, "/api/default/functions/fn", "the server answered HTTP 200: " + neutralWrite},
		{http.MethodPut, "/api/default/functions/test", "the server answered HTTP 200: " + neutralWrite},
		{http.MethodPost, "/api/default/streams/validate", "the server answered HTTP 200: " + neutralWrite},
		{http.MethodPost, "/api/default/alerts/destinations?status=202", "the server accepted the request for later processing (HTTP 202)"},
		{http.MethodGet, "/api/default/alerts/destinations", ""},
	} {
		req, _ := http.NewRequest(tc.method, srv.URL+tc.path, strings.NewReader(`{"name":"hook"}`))
		req.Header.Set("Authorization", header)
		resp, err := (&http.Client{Transport: &replyGuard{}}).Do(req)
		var body []byte
		if err == nil {
			// A read's refusal comes from reading the body; a write's from the request itself.
			body, err = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
		}
		path := strings.Split(tc.path, "?")[0]
		if !errors.Is(err, errRepeatedCredentials) || strings.Contains(string(body)+err.Error(), basicToken) ||
			!strings.Contains(err.Error(), tc.method+" "+path) || (tc.hint != "" && !strings.Contains(err.Error(), tc.hint)) ||
			(tc.hint == "" && (strings.Contains(err.Error(), neutralWrite) || strings.Contains(err.Error(), "HTTP 202"))) ||
			(strings.Contains(tc.hint, "HTTP 202") && strings.Contains(err.Error(), neutralWrite)) {
			t.Fatalf("%s %s: %v %q", tc.method, tc.path, err, body)
		}
	}
}

func TestSecurityReplyGuardHoldsBackAcrossReads(t *testing.T) {
	header := http.Header{}
	header.Set("Authorization", "Basic "+basicToken)
	reply := strings.Repeat("a", 5000) + `,"` + testPassword + `",` + strings.Repeat("b", 100)
	g := newCredentialGuard(io.NopCloser(iotest.OneByteReader(strings.NewReader(reply))), replyGuardPieces(header))
	var got []byte
	one := make([]byte, 1)
	var err error
	for err == nil {
		var n int
		n, err = g.Read(one)
		got = append(got, one[:n]...)
	}
	if !errors.Is(err, errRepeatedCredentials) || !strings.HasPrefix(reply, string(got)) || len(got) > strings.Index(reply, testPassword) {
		t.Fatalf("the guard passed on %d bytes, past the credential at %d: %v", len(got), strings.Index(reply, testPassword), err)
	}
	if _, err := g.Read(one); !errors.Is(err, errRepeatedCredentials) {
		t.Fatalf("a failed reply must stay failed: %v", err)
	}
}

func TestSecurityConfigureGetEndpointWithholdsCredentials(t *testing.T) {
	cfg := seedConfig(t, "profiles:\n  default:\n    endpoint: https://ops:PwCanary9@o2.example/base?token=TokCanary8#frag\n")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	saved := os.Stdout
	os.Stdout = w
	_, stderr, runErr := runCLI(t, "", "--config", cfg, "configure", "get", "endpoint")
	os.Stdout = saved
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if runErr != nil || string(out) != "https://o2.example/base\n" || leaked(string(out)+stderr, "PwCanary9", "TokCanary8", "ops:") != nil {
		t.Fatalf("configure get endpoint printed %q: %v %s", out, runErr, stderr)
	}
}

func TestSecurityContainersFormatWithoutCredentials(t *testing.T) {
	const canary = "f0rmat-Canary-77"
	doc := manifestDoc{source: "f.yaml#1", kind: secretKind, crd: true, raw: []byte(`{"stringData":{"p":"` + canary + `"}}`)}
	refs := manifestRefs{ns: "obs", secrets: map[string]map[string]map[string]string{"s": {"obs": {"p": canary}}},
		alerts: map[string]map[string]o2types.OpenObserveAlertSpec{"a": {"obs": {Description: canary}}},
		named:  map[string]map[string]map[string]manifestDoc{"Secret": {"s": {"obs": doc}}}, err: errors.New(canary)}
	request := credentialRequest{secrets: []string{canary}, values: map[string]bool{canary: true}, fields: []string{canary}}
	write := refusedWrite{secrets: []string{canary}, body: canary, summary: canary}
	scrubbed := scrubbedError{err: errors.New("failed with " + canary), secrets: []string{canary}}
	profile := config.Profile{Name: "p", Endpoint: "https://u:" + canary + "@o2.example/?token=" + canary, Username: "u", Password: canary,
		Token: canary}
	log := &refusedLog{}
	log.add(write)
	values := map[string][]interface{}{
		"manifestDoc": {doc, &doc}, "manifestRefs": {refs, &refs}, "credentialRequest": {request, &request},
		"refusedWrite": {write, &write}, "scrubbedError": {scrubbed, &scrubbed}, "config.Profile": {profile, &profile},
		// The mutex makes vet refuse a refusedLog passed by value, so only the pointer can reach fmt.
		"refusedLog": {log},
	}
	for name, forms := range values {
		for _, v := range forms {
			for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
				if got := fmt.Sprintf(verb, v); strings.Contains(got, canary) || got == "" {
					t.Fatalf("%s with %s printed %q", name, verb, got)
				}
			}
		}
	}
	if got := fmt.Sprintf("%v", []manifestDoc{doc}); strings.Contains(got, canary) {
		t.Fatalf("a list of documents printed %q", got)
	}
}
