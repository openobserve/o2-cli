package commands

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// statusPageAPI is the client's status page and custom domain reads and the domain verify; a failure that holds any part of a server reply comes back as
// its HTTP status, its classification and a fixed message only, so no reply text reaches an error, a log or the terminal
type statusPageAPI struct {
	c *openobserve.Client
}

// statusAPIError is a refused status page or domain request: the HTTP status and what was asked, nothing of the reply
type statusAPIError struct {
	action string
	status int
}

func (e *statusAPIError) Error() string {
	return fmt.Sprintf("OpenObserve refused to %s (status %d): %s", e.action, e.status, http.StatusText(e.status))
}

// statusAPI wraps a client's status page and domain calls
func statusAPI(c *openobserve.Client) statusPageAPI {
	return statusPageAPI{c: c}
}

func (a statusPageAPI) ListStatusPages(ctx context.Context, org string) ([]openobserve.StatusPage, error) {
	out, err := a.c.ListStatusPages(ctx, org)
	return out, replyFree(err, "list status pages")
}

func (a statusPageAPI) GetStatusPage(ctx context.Context, org, id string) (*openobserve.StatusPage, error) {
	out, err := a.c.GetStatusPage(ctx, org, id)
	return out, replyFree(err, "read status page "+id)
}

func (a statusPageAPI) ListStatusPageDomains(ctx context.Context, org, pageID string) ([]openobserve.StatusPageDomain, error) {
	out, err := a.c.ListStatusPageDomains(ctx, org, pageID)
	return out, replyFree(err, "list the custom domains of status page "+pageID)
}

func (a statusPageAPI) VerifyStatusPageDomain(ctx context.Context, org, id string) (*openobserve.StatusPageDomain, error) {
	out, err := a.c.VerifyStatusPageDomain(ctx, org, id)
	return out, replyFree(err, "verify custom domain "+id)
}

// replyFree rebuilds an error that carries a server reply from its status and classification alone; an error the client built
// from no reply is kept
func replyFree(err error, action string) error {
	if err == nil {
		return nil
	}
	code, _ := openobserve.APIStatus(err)
	var required *openobserve.EnterpriseRequiredError
	var disabled *openobserve.FeatureDisabledError
	switch {
	case errors.As(err, &required):
		return &openobserve.EnterpriseRequiredError{Feature: required.Feature, Err: &statusAPIError{action: action, status: code}}
	case errors.As(err, &disabled):
		return &openobserve.FeatureDisabledError{Feature: disabled.Feature, Hint: disabled.Hint, Err: &statusAPIError{action: action, status: code}}
	case code != 0:
		return &statusAPIError{action: action, status: code}
	}
	return err
}
