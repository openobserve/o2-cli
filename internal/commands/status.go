package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// statusReport is what `o2 status` prints
type statusReport struct {
	Profile       string `json:"profile" yaml:"profile"`
	Endpoint      string `json:"endpoint" yaml:"endpoint"`
	Organization  string `json:"organization" yaml:"organization"`
	Username      string `json:"username,omitempty" yaml:"username,omitempty"`
	BuildType     string `json:"build_type,omitempty" yaml:"build_type,omitempty"`
	Version       string `json:"version,omitempty" yaml:"version,omitempty"`
	CommitHash    string `json:"commit_hash,omitempty" yaml:"commit_hash,omitempty"`
	Authenticated bool   `json:"authenticated" yaml:"authenticated"`
	Error         string `json:"error,omitempty" yaml:"error,omitempty"`
}

func newStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the connection, server edition and version, and whether the credentials work",
		Long: `Show the resolved endpoint and organization, the server's build type
(opensource, enterprise, or cloud) and version, and check the credentials.

Exits with status 1 when the server is unreachable or rejects the credentials.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStatus()
		},
	}
}

func runStatus() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	prof, err := loadProfile()
	if err != nil {
		return err
	}
	client := newClient(prof)

	report := statusReport{
		Profile:      prof.Name,
		Endpoint:     shownEndpoint(client.BaseURL),
		Organization: prof.Organization,
		Username:     prof.Username,
	}

	info, err := client.GetConfigInfoForOrg(ctx, prof.Organization)
	if err != nil {
		report.Error = fmt.Sprintf("server unreachable: %v", err)
		return finishStatus(&report)
	}
	report.BuildType, report.Version, report.CommitHash = info.BuildType, info.Version, info.CommitHash

	org, err := resolveOrg(ctx, client, prof.Organization)
	if err != nil {
		report.Error = err.Error()
		return finishStatus(&report)
	}
	report.Organization = org

	full, err := fetchOrgConfig(ctx, client, org)
	if err != nil {
		report.Error = err.Error()
		return finishStatus(&report)
	}
	report.Authenticated = true
	// The public /config is a minimal bootstrap payload; the org config carries the version.
	if report.Version == "" {
		report.Version = full.Version
	}
	if report.CommitHash == "" {
		report.CommitHash = full.CommitHash
	}
	if report.BuildType == "" {
		report.BuildType = full.BuildType
	}
	return finishStatus(&report)
}

// fetchOrgConfig reads the authenticated /api/{org}/config, which doubles as the credential check
func fetchOrgConfig(ctx context.Context, client *openobserve.Client, org string) (*openobserve.ConfigInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		fmt.Sprintf("%s/api/%s/config", client.BaseURL, url.PathEscape(org)), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	resp, err := client.Do(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("server unreachable: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, fmt.Errorf("authentication failed: the server rejected the credentials (status 401)")
	case err != nil:
		return nil, fmt.Errorf("failed to read the config response (status %d): %w", resp.StatusCode, err)
	case resp.StatusCode == http.StatusForbidden:
		return nil, fmt.Errorf("access denied to organization '%s' (status 403): %s", org, string(body))
	case resp.StatusCode >= 400:
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(body))
	}

	var info openobserve.ConfigInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("failed to decode config response: %w", err)
	}
	return &info, nil
}

// finishStatus prints the report and fails the command when the check did not pass
func finishStatus(report *statusReport) error {
	printed, err := output.PrintObject(report, outputFormat)
	if err != nil {
		return err
	}
	if !printed {
		fmt.Fprintf(output.Stdout, "Profile:       %s\n", report.Profile)
		fmt.Fprintf(output.Stdout, "Endpoint:      %s\n", report.Endpoint)
		fmt.Fprintf(output.Stdout, "Organization:  %s\n", report.Organization)
		if report.Username != "" {
			fmt.Fprintf(output.Stdout, "Username:      %s\n", report.Username)
		}
		fmt.Fprintf(output.Stdout, "Build type:    %s\n", valueOrUnknown(report.BuildType))
		fmt.Fprintf(output.Stdout, "Version:       %s\n", valueOrUnknown(report.Version))
		fmt.Fprintf(output.Stdout, "Authenticated: %v\n", report.Authenticated)
	}
	if report.Error != "" {
		return fail(nil, report.Error)
	}
	return nil
}

func valueOrUnknown(v string) string {
	if v == "" {
		return "unknown"
	}
	return v
}
