package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"regexp"
	"strings"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
)

// maxSnapshotReply bounds the read of a page that checks its component count
const maxSnapshotReply = 64 << 20

// serverIDPattern is an OpenObserve object ID: letters, digits, _ and -, so it is one path segment that no proxy rewrites
var serverIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// statusPageCount is what a page read says about its components: their count and the list itself
type statusPageCount struct {
	ID             string            `json:"id"`
	ComponentCount *int              `json:"component_count"`
	Components     []json.RawMessage `json:"components"`
}

// checkServerID refuses an ID that is not one path segment of letters, digits, _ and -, before it is put in a request path
func checkServerID(what, id string) error {
	if !serverIDPattern.MatchString(id) {
		return fmt.Errorf("%s %q is not an OpenObserve ID (letters, digits, _ and -)", what, id)
	}
	return nil
}

// readStatusPageSnapshot reads a page with its components, refused when a second read's component count disagrees with them
func readStatusPageSnapshot(ctx context.Context, client *openobserve.Client, org, id string) (*openobserve.StatusPage, error) {
	if err := checkServerID("status page ID", id); err != nil {
		return nil, err
	}
	page, err := statusAPI(client).GetStatusPage(ctx, org, id)
	if err != nil {
		return nil, err
	}
	if page.ID != id {
		return nil, fmt.Errorf("OpenObserve answered the read of status page %s with page %s", id, page.ID)
	}
	if err := checkComponentCount(ctx, client, org, id, len(page.Components)); err != nil {
		return nil, fmt.Errorf("status page %s: %w", id, err)
	}
	return page, nil
}

// checkComponentCount reads the page again and refuses a reply whose component_count, components and the first read's count disagree
func checkComponentCount(ctx context.Context, client *openobserve.Client, org, id string, read int) error {
	u := strings.TrimRight(client.BaseURL, "/") + "/api/" + neturl.PathEscape(org) + "/status_pages/" + neturl.PathEscape(id)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(ctx, req)
	if err != nil {
		return fmt.Errorf("the page could not be read again to count its components: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSnapshotReply+1))
	switch {
	case err != nil:
		return fmt.Errorf("the page could not be read again to count its components: %w", err)
	case resp.StatusCode/100 != 2:
		return fmt.Errorf("the page could not be read again to count its components (HTTP %d)", resp.StatusCode)
	case len(raw) > maxSnapshotReply:
		return errors.New("the page's read is too large to count its components")
	}
	var c statusPageCount
	if err := json.Unmarshal(raw, &c); err != nil || c.ID != id || c.Components == nil {
		return errors.New("a second read did not return the page with its components")
	}
	// A count the list does not match means rows the read leaves out, which an export would drop.
	if (c.ComponentCount != nil && *c.ComponentCount != len(c.Components)) || len(c.Components) != read {
		return fmt.Errorf("OpenObserve reports %s, but its reads list %d and %d; run the command again", componentCountText(c.ComponentCount),
			read, len(c.Components))
	}
	return nil
}

// componentCountText is a page's reported component count as text
func componentCountText(n *int) string {
	if n == nil {
		return "no component count"
	}
	return fmt.Sprintf("%d components", *n)
}

// jsonValueFreeError describes a JSON decoding error by its place and kind only, since the decoder's own text can repeat a value
func jsonValueFreeError(err error) error {
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &syntax):
		return fmt.Errorf("the JSON is not valid at byte %d", syntax.Offset)
	case errors.As(err, &typed) && typed.Field != "":
		return fmt.Errorf("field %s does not hold a %s", typed.Field, typed.Type)
	case errors.As(err, &typed):
		return fmt.Errorf("a value at byte %d does not fit a %s", typed.Offset, typed.Type)
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return errors.New("the JSON ends early")
	}
	return errors.New("the JSON could not be read")
}
