package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/go-logr/logr"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"golang.org/x/time/rate"

	"github.com/openobserve/o2-cli/v2/internal/config"
)

// serverText stands for free text of a server reply, which a sanitised reply never carries
const serverText = "SRVFREETEXT"

// branchSecret is the credential the branch cases' requests carry and their replies echo
const branchSecret = `kQ7-S3cr/e"t-é`

// replyHandler answers a request with a status and body; the handler is built per run so it can count requests
type replyHandler func() func(http.ResponseWriter, *http.Request, string)

// branchCase is a refused write whose reply pkg/openobserve or the CLI branches on, and the branch it takes
type branchCase struct {
	name   string
	route  string
	reply  replyHandler
	call   func(context.Context, *openobserve.Client) error
	branch func(error) string
	want   string
}

// testClient is a client for url with no retry delay or rate limit, guarded by the transport newClient installs when guard is set
func testClient(t *testing.T, url string, guard bool) *openobserve.Client {
	t.Helper()
	// Outside Execute nothing ends a command, so an earlier test's refusal is cleared here.
	cliRefusal.reset()
	var c *openobserve.Client
	if guard {
		c = newClient(&config.Profile{Endpoint: url, Username: "root@example.com", Password: testPassword})
	} else {
		c = openobserve.NewClient(url, "root@example.com", testPassword, "", false)
		c.Log = logr.Discard()
	}
	c.MaxRetries = 0
	c.RateLimiter = rate.NewLimiter(rate.Inf, 0)
	return c
}

// replyWith answers status with body, its %s replaced by every echoed form of the branch credential
func replyWith(status int, body string) replyHandler {
	return func() func(http.ResponseWriter, *http.Request, string) {
		return func(w http.ResponseWriter, _ *http.Request, _ string) {
			if strings.HasPrefix(strings.TrimSpace(body), "{") {
				w.Header().Set("Content-Type", "application/json")
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(strings.ReplaceAll(body, "%s", echoedSecret())))
		}
	}
}

// echoedSecret is the branch credential in each form a server may echo it in, inside a JSON string
func echoedSecret() string {
	var forms []string
	for _, name := range []string{"json", "slashes", "unicode", "url", "base64"} {
		forms = append(forms, echoForms[name](branchSecret))
	}
	return serverText + " " + strings.Join(forms, " ")
}

func is(f func(error) bool) func(error) string {
	return func(err error) string { return strconv.FormatBool(f(err)) }
}

// classified names the branch classify takes: Enterprise required, feature off, or the error itself
func classified(err error) string {
	switch {
	case openobserve.IsEnterpriseRequired(err):
		return "enterprise required"
	case openobserve.IsFeatureDisabled(err):
		return "feature disabled"
	case err == nil:
		return "nil"
	}
	return "error"
}

// bodyHas is a check of the client on the reply body of an API error, as APIStatus hands it over
func bodyHas(status int, marker string, lower bool) func(error) string {
	return func(err error) string {
		code, body := openobserve.APIStatus(err)
		if lower {
			body, marker = strings.ToLower(body), strings.ToLower(marker)
		}
		return strconv.FormatBool(code == status && strings.Contains(body, marker))
	}
}

// replyMessage is the message field of an API error's JSON body, as the client's jsonMessage reads it
func replyMessage(err error) string {
	_, body := openobserve.APIStatus(err)
	var out struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(body), &out) != nil {
		return ""
	}
	return out.Message
}

func destinationWrite(ctx context.Context, c *openobserve.Client) error {
	quoted, _ := json.Marshal(branchSecret)
	return c.UpdateDestinationRaw(ctx, "default", "hook", false,
		[]byte(`{"name":"hook","type":"http","url":"https://example.com/h","headers":{"Authorization":`+string(quoted)+`}}`))
}

func cipherKeyWrite(update bool) func(context.Context, *openobserve.Client) error {
	return func(ctx context.Context, c *openobserve.Client) error {
		secret, alg := branchSecret, "aes-256-siv"
		k := openobserve.CipherKey{Name: "k1", Key: openobserve.CipherKeyData{
			Mechanism: openobserve.CipherKeyMechanism{Type: "simple", SimpleAlgorithm: &alg},
			Store:     openobserve.CipherKeyStore{Type: "local", Local: &secret}}}
		if update {
			return c.CipherKeyUpdate(ctx, "default", k)
		}
		return c.CipherKeyCreate(ctx, "default", k)
	}
}

func fleetConfigWrite(ctx context.Context, c *openobserve.Client) error {
	quoted, _ := json.Marshal(branchSecret)
	return c.CreateFleetConfig(ctx, "default", "c2", "d", "extensions:\n  bearertokenauth:\n    token: "+string(quoted)+"\n")
}

func fleetPublish(ctx context.Context, c *openobserve.Client) error {
	quoted, _ := json.Marshal(branchSecret)
	_, err := c.PublishFleetConfigVersion(ctx, "default", "c1", "extensions:\n  bearertokenauth:\n    token: "+string(quoted)+"\n", "m")
	return err
}

func userWrite(ctx context.Context, c *openobserve.Client) error {
	return c.OrgUserCreate(ctx, "default", openobserve.OrgUserCreateRequest{Email: "new@example.com", Password: branchSecret, Role: "admin"})
}

func syntheticWrite(ctx context.Context, c *openobserve.Client) error {
	quoted, _ := json.Marshal(branchSecret)
	_, err := c.CreateSyntheticRaw(ctx, "default", "", []byte(`{"name":"other","type":"http","config":{"method":"GET"},`+
		`"auth":{"type":"basic","username":"bob","password":`+string(quoted)+`}}`))
	return err
}

func serviceAccountWrite(ctx context.Context, c *openobserve.Client) error {
	_, err := c.CreateServiceAccount(ctx, "default", "new@example.com", branchSecret, "")
	return err
}

func ingestionTokenWrite(ctx context.Context, c *openobserve.Client) error {
	_, err := c.CreateIngestionToken(ctx, "default", "tok", branchSecret)
	return err
}

func incidentIntegrationWrite(ctx context.Context, c *openobserve.Client) error {
	_, err := c.CreateIncidentIntegration(ctx, "default", "src", "generic", json.RawMessage(`{"note":"`+serverText+`"}`), nil)
	return err
}

func oncallTeamWrite(ctx context.Context, c *openobserve.Client) error {
	return c.UpdateOncallTeam(ctx, "default", "T1", "team", "UTC", branchSecret)
}

func pageSettingsWrite(ctx context.Context, c *openobserve.Client) error {
	password, visibility := branchSecret, "password"
	_, err := c.UpdateStatusPage(ctx, "default", "P1", openobserve.StatusPageSettings{Visibility: &visibility, Password: &password})
	return err
}

func pageDomainClaim(ctx context.Context, c *openobserve.Client) error {
	_, err := c.CreateStatusPageDomain(ctx, "default", "P1", "status.example.com")
	return err
}

func functionTest(ctx context.Context, c *openobserve.Client) error {
	_, err := c.TestFunction(ctx, "default", ".a = 1", []interface{}{map[string]interface{}{"password": branchSecret}})
	return err
}

// rateLimitedOnce answers 429 with body, then 200
func rateLimitedOnce(body string) replyHandler {
	return func() func(http.ResponseWriter, *http.Request, string) {
		calls := 0
		return func(w http.ResponseWriter, _ *http.Request, _ string) {
			calls++
			if calls > 1 {
				_, _ = w.Write([]byte(`{}`))
				return
			}
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(strings.ReplaceAll(body, "%s", echoedSecret())))
		}
	}
}

// branchCases list every check pkg/openobserve and the CLI make on an error reply; each must take the same branch through the guard
func branchCases() []branchCase {
	dest := "PUT /api/default/alerts/destinations/hook"
	cases := []branchCase{
		{"rate limit retried (client.go doRequest)", dest, rateLimitedOnce(`{"code":429,"message":"rate_limit_exceeded for %s"}`), destinationWrite,
			func(err error) string { return fmt.Sprint(err == nil) }, "true"},
		{"login lockout not retried (client.go doRequest)", dest, rateLimitedOnce(`{"code":429,"message":"locked out: %s"}`), destinationWrite,
			func(err error) string { return fmt.Sprint(err == nil) }, "false"},
		{"IsNotFoundError", dest, replyWith(404, `{"code":404,"message":"%s"}`), destinationWrite, is(openobserve.IsNotFoundError), "true"},
		{"IsConflictError by status", dest, replyWith(409, `{"code":409,"message":"%s"}`), destinationWrite, is(openobserve.IsConflictError), "true"},
		{"IsConflictError is currently in use", dest, replyWith(400, `{"code":400,"message":"Destination is currently in use by %s"}`), destinationWrite, is(openobserve.IsConflictError), "true"},
		{"IsConflictError is in use for", dest, replyWith(400, `destination is in use for alerts %s`), destinationWrite, is(openobserve.IsConflictError), "true"},
		{"IsConflictError other 400", dest, replyWith(400, `{"code":400,"message":"%s"}`), destinationWrite, is(openobserve.IsConflictError), "false"},
		{"IsReportNotFound", dest, replyWith(404, `{"code":404,"message":"Report not found: %s"}`), destinationWrite, is(openobserve.IsReportNotFound), "true"},
		{"OrgUserAlreadyExists", "POST /api/default/users", replyWith(400, `{"code":400,"message":"User %s already exists"}`), userWrite, is(openobserve.OrgUserAlreadyExists), "true"},
		{"OrgUserAlreadyExists other 400", "POST /api/default/users", replyWith(400, `{"code":400,"message":"bad %s"}`), userWrite, is(openobserve.OrgUserAlreadyExists), "false"},
		{"IsDowntimeKept", dest, replyWith(409, `{"message":"downtime %s corrected SLO slices"}`), destinationWrite, is(openobserve.IsDowntimeKept), "true"},
		{"IsDowntimeStarted", dest, replyWith(409, `{"message":"downtime %s already started"}`), destinationWrite, is(openobserve.IsDowntimeStarted), "true"},
		{"IsFleetInUse", "POST /api/default/fleet/configs", replyWith(409, `{"message":"2 fleets hold references to %s"}`), fleetConfigWrite, is(openobserve.IsFleetInUse), "true"},
		{"IsFleetConflict", "POST /api/default/fleet/configs", replyWith(409, `{"message":"%s"}`), fleetConfigWrite, is(openobserve.IsFleetConflict), "true"},
		{"FleetValidationIssues", "POST /api/default/fleet/configs/c1/versions", replyWith(422, `{"issues":{"":[{"severity":"error","text":"bad %s"}],`+
			`"traces/otlp":[{"severity":"error","text":"%s"},{"severity":"warning","text":"%s"}],"%s":[{"severity":"error","text":"x"}]}}`), fleetPublish,
			func(err error) string {
				issues, ok := openobserve.FleetValidationIssues(err)
				return fmt.Sprint(ok, len(issues.Errors()))
			}, "true 3"},
		{"FleetValidationIssues plain 422", "POST /api/default/fleet/configs/c1/versions", replyWith(422, `invalid %s`), fleetPublish,
			func(err error) string { _, ok := openobserve.FleetValidationIssues(err); return fmt.Sprint(ok) }, "false"},
		{"IsOncallConflict", "PUT /api/default/oncall/teams/T1", replyWith(409, `{"message":"path claimed by %s"}`), oncallTeamWrite, is(openobserve.IsOncallConflict), "true"},
		{"IsOncallConflict Not Supported", "PUT /api/default/oncall/teams/T1", replyWith(409, `{"message":"Not Supported %s"}`), oncallTeamWrite, is(openobserve.IsOncallConflict), "false"},
		{"IsNameTaken unique", "POST /api/v2/default/incidents/integrations", replyWith(400, `{"message":"UNIQUE constraint failed: %s"}`), incidentIntegrationWrite, is(openobserve.IsNameTaken), "true"},
		{"IsNameTaken duplicate", "POST /api/v2/default/incidents/integrations", replyWith(500, `Duplicate entry %s`), incidentIntegrationWrite, is(openobserve.IsNameTaken), "true"},
		{"IsIngestionTokenExists", "POST /api/default/ingestion-tokens", replyWith(400, `{"message":"Token %s Already Exists"}`), ingestionTokenWrite, is(openobserve.IsIngestionTokenExists), "true"},
		{"IsServiceAccountExists", "POST /api/default/service_accounts", replyWith(400, `{"message":"user %s already exists"}`), serviceAccountWrite, is(openobserve.IsServiceAccountExists), "true"},
		{"IsRegexPatternInUse", dest, replyWith(400, `{"message":"Cannot delete pattern, associated with %s"}`), destinationWrite, is(openobserve.IsRegexPatternInUse), "true"},
		{"isRegexPatternUnknown 404 (regex_pattern.go)", dest, replyWith(404, `{"message":"Pattern with id %s not found"}`), destinationWrite, bodyHas(404, "Pattern with id", false), "true"},
		{"isRegexPatternUnknown 400 (regex_pattern.go)", dest, replyWith(400, `{"message":"pattern with id %s"}`), destinationWrite, bodyHas(400, "pattern with id", false), "true"},
		{"IsSavedViewMissing", dest, replyWith(400, `{"message":"view %s does not exist"}`), destinationWrite, is(openobserve.IsSavedViewMissing), "true"},
		{"IsStreamExistsError", dest, replyWith(400, `{"message":"stream %s Already Exists"}`), destinationWrite, is(openobserve.IsStreamExistsError), "true"},
		{"stream is being deleted (stream.go)", dest, replyWith(400, `stream %s is being deleted`), destinationWrite, bodyHas(400, "is being deleted", false), "true"},
		{"function associated with streams (client.go)", dest, replyWith(400, `{"message":"function %s associated with streams"}`), destinationWrite, bodyHas(400, "associated with streams", false), "true"},
		{"org settings No valid field found (org_settings.go)", dest, replyWith(400, `{"message":"No valid field found in %s"}`), destinationWrite, bodyHas(400, "No valid field found", false), "true"},
		{"IsSyntheticsDisabled JSON 404", "POST /api/default/synthetics", replyWith(404, `{"code":404,"message":"%s"}`), syntheticWrite, is(openobserve.IsSyntheticsDisabled), "false"},
		{"IsSyntheticsDisabled catch-all 404", "POST /api/default/synthetics", replyWith(404, `Not Found %s`), syntheticWrite, is(openobserve.IsSyntheticsDisabled), "true"},
		{"ErrFunctionTestUnavailable", "POST /api/default/functions/test", replyWith(403, `{"message":"Access to this endpoint is blocked for %s"}`), functionTest,
			func(err error) string { return fmt.Sprint(errors.Is(err, openobserve.ErrFunctionTestUnavailable)) }, "true"},
		{"Function already exist (client.go CreateFunction)", dest, replyWith(400, `{"code":400,"message":"Function already exist"}`), destinationWrite,
			func(err error) string {
				_, body := openobserve.APIStatus(err)
				var out struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				}
				return fmt.Sprint(json.Unmarshal([]byte(body), &out) == nil && out.Code == 400 && out.Message == "Function already exist")
			}, "true"},
		{"OpenFGA off (fga_role_group.go)", dest, replyWith(500, `{"code":500,"message":"Failed to list roles"}`), destinationWrite,
			func(err error) string { return fmt.Sprint(replyMessage(err) == "Failed to list roles") }, "true"},
		{"jsonMessage present (fleet and on-call own 404)", dest, replyWith(404, `{"code":404,"message":"%s"}`), destinationWrite,
			func(err error) string { return fmt.Sprint(replyMessage(err) != "") }, "true"},
		{"jsonMessage absent", dest, replyWith(404, `{"code":404,"error":"%s"}`), destinationWrite,
			func(err error) string { return fmt.Sprint(replyMessage(err) != "") }, "false"},
		{"cipher key own 404", "PUT /api/default/cipher_keys/k1", replyWith(404, `{"code":404,"message":"Key %s not found"}`), cipherKeyWrite(true), classified, "error"},
		{"cipher key route missing", "PUT /api/default/cipher_keys/k1", replyWith(404, `Not Found %s`), cipherKeyWrite(true), classified, "feature disabled"},
		{"cipher keys off", "POST /api/default/cipher_keys", replyWith(403, `{"code":403,"message":"Cipher keys are not enabled; %s"}`), cipherKeyWrite(false), classified, "feature disabled"},
		{"cipher keys need Enterprise", "POST /api/default/cipher_keys", replyWith(403, `{"code":403,"message":"Not Supported"}`), cipherKeyWrite(false), classified, "enterprise required"},
		{"fleet off (classifyOff)", "POST /api/default/fleet/configs", replyWith(503, `{"message":"Fleet management is disabled for %s"}`), fleetConfigWrite, classified, "feature disabled"},
		{"fleet own 404", "POST /api/default/fleet/configs", replyWith(404, `{"message":"%s"}`), fleetConfigWrite, classified, "error"},
		{"fleet route missing", "POST /api/default/fleet/configs", replyWith(404, `Not Found %s`), fleetConfigWrite, classified, "feature disabled"},
		{"on-call own 404", "PUT /api/default/oncall/teams/T1", replyWith(404, `{"message":"Team %s not found"}`), oncallTeamWrite, classified, "error"},
		{"on-call needs Enterprise", "PUT /api/default/oncall/teams/T1", replyWith(403, `not supported: %s`), oncallTeamWrite, classified, "enterprise required"},
		{"incidents off", "POST /api/v2/default/incidents/integrations", replyWith(403, `{"message":"External alert sources not enabled %s"}`), incidentIntegrationWrite, classified, "feature disabled"},
		{"incident integration own 404", "POST /api/v2/default/incidents/integrations", replyWith(404, `{"message":"Integration not found %s"}`), incidentIntegrationWrite, classified, "error"},
		{"status page 404 whatever its text, with no page list", "PUT /api/default/status_pages/P1", replyWith(404, `{"code":404,"message":"not found"}`), pageSettingsWrite, classified, "feature disabled"},
		{"status page 404 text is not a confirmed absence", "PUT /api/default/status_pages/P1", replyWith(404, `{"code":404,"message":"not found"}`), pageSettingsWrite, is(openobserve.IsNotFoundError), "false"},
		{"status page route missing", "PUT /api/default/status_pages/P1", replyWith(404, `Not Found %s`), pageSettingsWrite, classified, "feature disabled"},
		{"status page domains need Enterprise", "POST /api/default/status_pages/P1/domains", replyWith(403, `{"code":403,"message":"Notices and Custom Domains require an enterprise license %s"}`), pageDomainClaim, classified, "enterprise required"},
		{"status page domains off", "POST /api/default/status_pages/P1/domains", replyWith(400, `{"code":400,"message":"validation: custom domains are not enabled on this installation %s"}`), pageDomainClaim, classified, "feature disabled"},
		{"status page domains off in a Cloud region", "POST /api/default/status_pages/P1/domains", replyWith(400, `{"code":400,"message":"validation: custom domains are being set up for this region %s"}`), pageDomainClaim, classified, "feature disabled"},
		{"status page domains need a plan", "POST /api/default/status_pages/P1/domains", replyWith(400, `{"code":400,"message":"validation: custom domains need an active subscription %s"}`), pageDomainClaim, classified, "feature disabled"},
		{"IsStatusPageDomainGone ignores the reply text", "POST /api/default/status_pages/P1/domains", replyWith(400, `{"code":400,"message":"validation: domain not found %s"}`), pageDomainClaim, is(openobserve.IsStatusPageDomainGone), "false"},
		{"status page domain other 400", "POST /api/default/status_pages/P1/domains", replyWith(400, `{"code":400,"message":"validation: at most 20 %s"}`), pageDomainClaim, classified, "error"},
		{"CLI notSupportedPattern", dest, replyWith(403, `{"message":"%s is Not Supported"}`), destinationWrite, func(err error) string { return fmt.Sprint(notSupportedPattern.MatchString(err.Error())) }, "true"},
		{"CLI blockedPattern", dest, replyWith(403, `{"message":"access to this endpoint is blocked: %s"}`), destinationWrite, func(err error) string { return fmt.Sprint(blockedPattern.MatchString(err.Error())) }, "true"},
		{"CLI unauthorizedPattern", dest, replyWith(403, `{"message":"Unauthorized Access"}`), destinationWrite, func(err error) string { return fmt.Sprint(unauthorizedPattern.MatchString(err.Error())) }, "true"},
		{"CLI unauthorizedPattern with detail", dest, replyWith(403, `{"message":"unauthorized access to %s"}`), destinationWrite, func(err error) string { return fmt.Sprint(unauthorizedPattern.MatchString(err.Error())) }, "true"},
	}
	// Features whose checks are only reachable through writes the guard leaves alone are checked on the body all the same.
	for _, m := range []struct {
		status int
		marker string
		lower  bool
		name   string
	}{
		{404, "Anomaly config not found", false, "anomaly.go ownNotFound"}, {403, "Anomaly detection is disabled", false, "anomaly.go disabled"},
		{404, "downtime not found", true, "downtime.go ownNotFound"}, {403, "Downtimes are not enabled", false, "downtime.go disabled"},
		{403, "Alert calibration is disabled", true, "alert_calibration.go classifyOff"}, {403, "Not Supported", false, "downtime.go Not Supported"},
		{409, "already", true, "downtime.go cancel"},
	} {
		cases = append(cases, branchCase{m.name, dest, replyWith(m.status, `{"message":"x `+m.marker+` %s"}`), destinationWrite,
			bodyHas(m.status, m.marker, m.lower), "true"})
	}
	for _, code := range []string{"child_referenced", "child_not_eligible", "child_is_composite", "composite_too_deep", "composite_cycle",
		"child_not_accessible", "composite_writes_disabled", "composite_super_cluster_unsupported", "composite_graph_lock_unavailable"} {
		cases = append(cases, branchCase{"CompositeErrorHint " + code, dest, replyWith(400, `{"code":"`+code+`","message":"%s"}`), destinationWrite,
			openobserve.CompositeErrorHint, openobserve.CompositeErrorHint(errors.New(code))})
	}
	return cases
}

func TestSanitisedRepliesKeepEveryClientBranch(t *testing.T) {
	t.Setenv(envShowServerErrors, "")
	for _, c := range branchCases() {
		results := map[bool]string{}
		for _, guard := range []bool{false, true} {
			refusedWrites.reset()
			fs, srv := newFakeServer(t)
			fs.json("GET /config", map[string]string{"build_type": "enterprise"})
			fs.routes[c.route] = c.reply()
			err := c.call(context.Background(), testClient(t, srv.URL, guard))
			results[guard] = c.branch(err)
			if !guard {
				continue
			}
			if len(refusedWrites.all()) == 0 {
				t.Errorf("%s: the guard must sanitise this reply", c.name)
			}
			if err != nil && (strings.Contains(err.Error(), serverText) || echoLeaks(err.Error(), branchSecret) != nil) {
				t.Errorf("%s: the error value holds server text or the credential: %v", c.name, err)
			}
		}
		if results[false] != c.want || results[true] != c.want {
			t.Errorf("%s: want branch %q, got %q without the guard and %q with it", c.name, c.want, results[false], results[true])
		}
	}
}

func TestCredentialWriteErrorValuesHoldNoCredential(t *testing.T) {
	t.Setenv(envShowServerErrors, "")
	writes := map[string]func(context.Context, *openobserve.Client, string) error{
		"POST /api/default/alerts/destinations": func(ctx context.Context, c *openobserve.Client, secret string) error {
			quoted, _ := json.Marshal(secret)
			return c.CreateDestinationRaw(ctx, "default", []byte(`{"name":"hook","type":"http","url":"https://example.com/h","headers":{"Authorization":`+string(quoted)+`}}`))
		},
		"POST /api/default/users": func(ctx context.Context, c *openobserve.Client, secret string) error {
			return c.OrgUserCreate(ctx, "default", openobserve.OrgUserCreateRequest{Email: "new@example.com", Password: secret, Role: "admin"})
		},
		"POST /api/default/synthetics": func(ctx context.Context, c *openobserve.Client, secret string) error {
			quoted, _ := json.Marshal(secret)
			_, err := c.CreateSyntheticRaw(ctx, "default", "", []byte(`{"name":"o","type":"http","auth":{"type":"basic","username":"bob","password":`+string(quoted)+`}}`))
			return err
		},
		"POST /api/default/fleet/configs": func(ctx context.Context, c *openobserve.Client, secret string) error {
			quoted, _ := json.Marshal(secret)
			return c.CreateFleetConfig(ctx, "default", "c2", "d", "exporters:\n  otlphttp:\n    headers:\n      Authorization: "+string(quoted)+"\n")
		},
		"POST /api/default/cipher_keys": func(ctx context.Context, c *openobserve.Client, secret string) error {
			k := openobserve.CipherKey{Name: "k2", Key: openobserve.CipherKeyData{Mechanism: openobserve.CipherKeyMechanism{Type: "simple"},
				Store: openobserve.CipherKeyStore{Type: "local", Local: &secret}}}
			return c.CipherKeyCreate(ctx, "default", k)
		},
		"POST /api/default/service_accounts": func(ctx context.Context, c *openobserve.Client, secret string) error {
			_, err := c.CreateServiceAccount(ctx, "default", "new@example.com", secret, "")
			return err
		},
	}
	for _, secret := range echoSecrets {
		for formName, form := range echoForms {
			for _, asJSON := range []bool{false, true} {
				for route, write := range writes {
					fs, srv := newFakeServer(t)
					fs.json("GET /config", map[string]string{"build_type": "enterprise"})
					fs.routes[route] = echoReply(secret, form, asJSON)
					err := write(context.Background(), testClient(t, srv.URL, true), secret)
					if err == nil || echoLeaks(err.Error(), secret) != nil || strings.Contains(err.Error(), "refused:") ||
						!strings.Contains(err.Error(), "server reply withheld because the request carried credentials (HTTP 400") {
						t.Errorf("%s with %q echoed as %s (json %t): the error value must hold only the sanitised reply: %v", route, secret, formName, asJSON, err)
					}
				}
			}
		}
	}
}

func TestRefusedWritesKeepNoServerReply(t *testing.T) {
	t.Setenv(envShowServerErrors, "")
	refusedWrites.reset()
	fs, srv := newFakeServer(t)
	fs.routes["PUT /api/default/alerts/destinations/hook"] = replyWith(400, `{"code":400,"message":"bad %s","trace_id":"0af7651916cd43dd8448eb211c80319c"}`)()
	err := destinationWrite(context.Background(), testClient(t, srv.URL, true))
	kept := refusedWrites.all()
	if err == nil || len(kept) != 1 || strings.Contains(kept[0].body+kept[0].summary, serverText) || echoLeaks(kept[0].body+kept[0].summary, branchSecret) != nil {
		t.Fatalf("only the sanitised reply may be kept: %v %+v", err, kept)
	}
	if !strings.Contains(kept[0].summary, "trace ID 0af7651916cd43dd8448eb211c80319c") || !strings.Contains(err.Error(), kept[0].body) {
		t.Fatalf("the client must read the sanitised reply the summary describes: %v %+v", err, kept)
	}
	if got := guardMessage("Failed: " + err.Error()); !strings.Contains(got, kept[0].summary) || strings.Contains(got, kept[0].body) {
		t.Fatalf("a printed line shows the sanitised reply as its summary: %s", got)
	}

	t.Setenv(envShowServerErrors, "true")
	refusedWrites.reset()
	err = destinationWrite(context.Background(), testClient(t, srv.URL, true))
	kept = refusedWrites.all()
	if err == nil || !strings.Contains(err.Error(), serverText) || echoLeaks(err.Error(), branchSecret) != nil || len(kept) != 1 || kept[0].body != "" {
		t.Fatalf("O2_SHOW_SERVER_ERRORS hands the client the reply with its credentials scrubbed, keeping none of it: %v %+v", err, kept)
	}
}

func TestSanitisedReplyHoldsMarkersExactlyAsTheReply(t *testing.T) {
	r := credentialRequest{secrets: []string{"q7"}, values: map[string]bool{"q7": true}, fields: []string{"references", "url"}}
	for _, marker := range replyMarkers {
		for _, text := range []string{marker, strings.ToLower(marker), strings.ToUpper(marker), "Unrelated q7"} {
			for _, raw := range []string{
				"refused " + text + " for q7 references url",
				`{"code":400,"message":"refused ` + text + ` for q7 url"}`,
				`{"code":"rate_limit_exceeded","error":"` + text + ` q7","issues":{"":[{"severity":"error","text":"` + text + `"}]}}`,
			} {
				for _, status := range []int{400, 401, 403, 404, 409, 422, 429, 500, 501, 503, 505} {
					body, _ := r.sanitise(status, []byte(raw))
					for _, m := range replyMarkers {
						for _, cased := range []func(string) string{func(s string) string { return s }, strings.ToLower} {
							if want, got := strings.Contains(cased(raw), cased(m)), strings.Contains(cased(body), cased(m)); want != got {
								t.Fatalf("status %d reply %q: marker %q present %t in the reply but %t in %q", status, raw, m, want, got, body)
							}
						}
					}
					if echoLeaks(body, "q7") != nil {
						t.Fatalf("the sanitised reply holds the credential: %s", body)
					}
				}
			}
		}
	}
}

func TestSanitisedReplyKeepsTheReplyShape(t *testing.T) {
	r := credentialRequest{secrets: []string{"q7"}, values: map[string]bool{"q7": true, "hook": true}}
	for raw, want := range map[string]string{
		`{"code":404,"message":"Destination not found","trace_id":"0af7651916cd43dd8448eb211c80319c","extra":"q7"}`: `{"code":404,"message":"Destination not found","summary":"server reply withheld`,
		`{"code":"hook","message":"x"}`:            `{"code":"withheld","message":"server reply withheld`,
		`{"code":null}`:                            `{"code":null,"summary":"server reply withheld`,
		`{"message":"Key hook not found"}`:         `{"message":"Key (name withheld) not found","summary":`,
		`{"issues":{"q7":[{"severity":"q7"}]}}`:    `"issues":{"withheld-1":[{"severity":"withheld","text":"finding text withheld because the request carried credentials"}]}}`,
		`{"issues":"q7"}`:                          `"issues":"withheld"}`,
		`["q7"]`:                                   `server reply withheld because the request carried credentials (HTTP 400 Bad Request; O2_SHOW_SERVER_ERRORS=true prints it)`,
		`{"message":"x"} trailing q7`:              `server reply withheld because the request carried credentials (HTTP 400 Bad Request; O2_SHOW_SERVER_ERRORS=true prints it)`,
		`{"code":400,"message":"refused: q7 x y"}`: `{"code":400,"message":"server reply withheld because the request carried credentials (HTTP 400 Bad Request; O2_SHOW_SERVER_ERRORS=true prints it)"}`,
	} {
		if body, _ := r.sanitise(400, []byte(raw)); !strings.Contains(body, want) || strings.Contains(body, "q7") {
			t.Errorf("%s: want %s in %s", raw, want, body)
		}
	}
}
