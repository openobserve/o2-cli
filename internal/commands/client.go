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

// notSupportedPattern matches the 403 OpenObserve open source returns for Enterprise-only APIs
var notSupportedPattern = regexp.MustCompile(`(?is)status 403\).*not supported`)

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
	rps, set, err := config.MaxRPS(maxRPS, rootCmd.PersistentFlags().Changed("max-rps"))
	if err != nil {
		return nil, err
	}
	rateOverride = nil
	if set {
		rateOverride = requestLimiter(rps)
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

// newClient builds an API client that never logs through controller-runtime's global logger
func newClient(prof *config.Profile) *openobserve.Client {
	client := openobserve.NewClient(prof.Endpoint, prof.Username, prof.Password, prof.Token, prof.TLSVerify)
	client.Log = logr.Discard()
	if rateOverride != nil {
		client.RateLimiter = rateOverride
	}
	return client
}

// resolveOrg maps an org name to its identifier, using the name as-is when the org list is not readable
func resolveOrg(ctx context.Context, client *openobserve.Client, orgName string) (string, error) {
	org, err := client.ResolveOrgIdentifier(ctx, orgName)
	if err == nil {
		return org, nil
	}
	// Service accounts may not list organizations; the API calls that follow still check the identifier.
	if strings.HasPrefix(err.Error(), "failed to list organizations") {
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
