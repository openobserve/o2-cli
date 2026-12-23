package commands

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/go-logr/logr"
	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"golang.org/x/time/rate"
)

// rateOverride replaces the client's default shared limiter when --max-rps or its variable is set
var rateOverride *rate.Limiter

// retriesOverride is the client's MaxRetries when --max-retries or its variable is set; 0 leaves the default
var retriesOverride int

// notSupportedPattern matches the 403 OpenObserve open source returns for Enterprise-only APIs
var notSupportedPattern = regexp.MustCompile(`(?is)status 403\).*not supported`)

// orgListRefusal is the server refusing the org list with an HTTP status; a read, decode or guard failure is not one
var orgListRefusal = regexp.MustCompile(`^failed to list organizations: API error \(status (\d{3})\)`)

// orgListFallback are the statuses of an org list a service account may not read, or a server without the route
var orgListFallback = map[string]bool{"401": true, "403": true, "404": true}

// blockedPattern matches the 403 OpenObserve Cloud returns for endpoints it does not offer, such as function test runs
var blockedPattern = regexp.MustCompile(`(?i)access to this endpoint is blocked`)

// unauthorizedPattern matches the 403 Enterprise and Cloud return both for missing objects and for objects the caller may not read
var unauthorizedPattern = regexp.MustCompile(`(?is)(unauthorized access.*status 403|status 403.*unauthorized access)`)

// commandError keeps the one-line message shown to the user while preserving the cause
type commandError struct {
	msg string
	err error
}

func (e *commandError) Error() string { return e.msg }

func (e *commandError) Unwrap() error { return e.err }

// exitError ends the process with code; a silent one adds no error line, because the command's output already says why
type exitError struct {
	code   int
	err    error
	silent bool
}

func (e *exitError) Error() string { return e.err.Error() }

func (e *exitError) Unwrap() error { return e.err }

// errorExitCodeAnnotation on a command gives the exit code of its errors when it is not 1
const errorExitCodeAnnotation = "o2/error-exit-code"

// ExitCode is the process status for an error Execute returned: 0 for none, an exitError's code, else 1
func ExitCode(err error) int {
	if err == nil {
		return 0
	}
	var ee *exitError
	if errors.As(err, &ee) {
		return ee.code
	}
	return 1
}

// fail returns err with msg as the line Execute prints for it
func fail(err error, msg string) error {
	if err == nil {
		err = errors.New(msg)
	}
	return &commandError{msg: msg, err: err}
}

// activeProfileName is --profile when given, else O2_PROFILE, else "default"
func activeProfileName() string {
	return config.ProfileName(profile, rootCmd.PersistentFlags().Changed("profile"))
}

// loadProfile resolves the connection settings from flags, env, and the selected profile, and the request rate
func loadProfile() (*config.Profile, error) {
	if configErr != nil {
		return nil, configErr
	}
	rps, set, err := config.MaxRPS(maxRPS, rootCmd.PersistentFlags().Changed("max-rps"))
	if err != nil {
		return nil, err
	}
	rateOverride = nil
	if set {
		rateOverride = requestLimiter(rps)
	}
	retries, set, err := config.MaxRetries(maxRetries, rootCmd.PersistentFlags().Changed("max-retries"))
	if err != nil {
		return nil, err
	}
	retriesOverride = 0
	if set {
		retriesOverride = clientRetries(retries)
	}
	return config.Resolve(activeProfileName(), config.Overrides{Organization: orgOverride})
}

// requestLimiter allows rps requests per second, or any number for 0, like the Terraform provider's max_requests_per_second
func requestLimiter(rps int) *rate.Limiter {
	if rps == 0 {
		return rate.NewLimiter(rate.Inf, 0)
	}
	return rate.NewLimiter(rate.Limit(rps), rps)
}

// clientRetries maps a retry count to Client.MaxRetries, where 0 means the default and a negative value none
func clientRetries(retries int) int {
	if retries == 0 {
		return -1
	}
	return retries
}

// newClient builds an API client that never logs through controller-runtime's global logger
func newClient(prof *config.Profile) *openobserve.Client {
	client := openobserve.NewClient(prof.Endpoint, prof.Username, prof.Password, prof.Token, prof.TLSVerify)
	client.Log = logr.Discard()
	if rateOverride != nil {
		client.RateLimiter = rateOverride
	}
	client.MaxRetries = retriesOverride
	guardReplies(client)
	applyReadOnly(client)
	return client
}

// resolveOrg maps an org name to its identifier, using the name as-is only when the server refuses the org list itself
func resolveOrg(ctx context.Context, client *openobserve.Client, orgName string) (string, error) {
	org, err := client.ResolveOrgIdentifier(ctx, orgName)
	if err == nil {
		return org, nil
	}
	// Service accounts may not list organizations; any other failure could point the name at another organization.
	if m := orgListRefusal.FindStringSubmatch(err.Error()); m != nil && !errors.Is(err, errRepeatedCredentials) && orgListFallback[m[1]] {
		return orgName, nil
	}
	return "", err
}

// errorMessage is the single line printed for a failed command
func errorMessage(cmdPath string, err error) string {
	cmd := strings.TrimPrefix(cmdPath, "o2 ")
	for e := err; e != nil; e = errors.Unwrap(e) {
		if notSupportedPattern.MatchString(e.Error()) {
			return fmt.Sprintf("%s requires OpenObserve Enterprise", cmd)
		}
		if blockedPattern.MatchString(e.Error()) {
			if strings.Contains(cmd, "function test") {
				return "the server does not allow function test runs (OpenObserve Cloud blocks the test endpoint): " + err.Error()
			}
			return fmt.Sprintf("the server does not allow %s: %s", cmd, err.Error())
		}
	}
	msg := err.Error()
	if unauthorizedPattern.MatchString(msg) && !strings.Contains(cmd, "list") {
		msg += "; Enterprise and Cloud answer this for an object that does not exist too, so it may have been deleted, or the account may lack access to it"
	}
	return msg
}
