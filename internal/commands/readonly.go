package commands

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// envReadOnly turns --read-only on when set to true
const envReadOnly = "OPENOBSERVE_READ_ONLY"

// readOnly is the --read-only flag
var readOnly bool

// readOnlyTransport refuses every request that could change the server, before it leaves the process
type readOnlyTransport struct {
	base http.RoundTripper
}

func (t *readOnlyTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return nil, fmt.Errorf("--read-only: refusing %s %s; nothing was sent", req.Method, req.URL.Path)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

// readOnlyMode is --read-only when given, else OPENOBSERVE_READ_ONLY
func readOnlyMode() (bool, error) {
	if rootCmd.PersistentFlags().Changed("read-only") {
		return readOnly, nil
	}
	v := strings.TrimSpace(os.Getenv(envReadOnly))
	if v == "" {
		return false, nil
	}
	on, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, got %q", envReadOnly, v)
	}
	return on, nil
}

// applyReadOnly wraps the client's transport when read-only mode is on; the client's own HTTP client is copied, never shared
func applyReadOnly(client *openobserve.Client) {
	on, err := readOnlyMode()
	if err != nil {
		// An unreadable setting fails safe: a typo must not switch the guard off.
		output.PrintWarning(err.Error() + "; read-only mode is on")
		on = true
	}
	if !on || client.HTTPClient == nil {
		return
	}
	copied := *client.HTTPClient
	copied.Transport = &readOnlyTransport{base: copied.Transport}
	client.HTTPClient = &copied
}
