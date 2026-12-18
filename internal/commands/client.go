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
)

// notSupportedPattern matches the 403 OpenObserve open source returns for Enterprise-only APIs
var notSupportedPattern = regexp.MustCompile(`(?is)status 403\).*not supported`)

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

// loadProfile resolves the connection settings from flags, env, and the selected profile
func loadProfile() (*config.Profile, error) {
	return config.Resolve(activeProfileName(), config.Overrides{Organization: orgOverride})
}

// newClient builds an API client that never logs through controller-runtime's global logger
func newClient(prof *config.Profile) *openobserve.Client {
	client := openobserve.NewClient(prof.Endpoint, prof.Username, prof.Password, prof.Token, prof.TLSVerify)
	client.Log = logr.Discard()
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
	for e := err; e != nil; e = errors.Unwrap(e) {
		if notSupportedPattern.MatchString(e.Error()) {
			return fmt.Sprintf("%s requires OpenObserve Enterprise", strings.TrimPrefix(cmdPath, "o2 "))
		}
	}
	return err.Error()
}
