package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	k8syaml "sigs.k8s.io/yaml"
)

var _ = registerCommand("organization", newOrgRenameCmd)

var _ = registerCommand("", newOrgSettingsCmd)

// orgSettingKey is one organization setting: its API name, its OrgSettings CRD name and how a --set value is read
type orgSettingKey struct {
	server, spec, kind string
}

// orgSettingKeys are the writable settings, in the order get shows them
var orgSettingKeys = []orgSettingKey{
	{"scrape_interval", "scrapeInterval", "int"},
	{"trace_id_field_name", "traceIdFieldName", "string"},
	{"span_id_field_name", "spanIdFieldName", "string"},
	{"toggle_ingestion_logs", "toggleIngestionLogs", "bool"},
	{"enable_streaming_search", "enableStreamingSearch", "bool"},
	{"light_mode_theme_color", "lightModeThemeColor", "string"},
	{"dark_mode_theme_color", "darkModeThemeColor", "string"},
	{"max_series_per_query", "maxSeriesPerQuery", "int"},
	{"usage_stream_enabled", "usageStreamEnabled", "bool"},
	{"red_insights_enabled", "redInsightsEnabled", "bool"},
	{"ai_rca_thread_tool_output", "aiRcaThreadToolOutput", "bool"},
	{"claim_parser_function", "claimParserFunction", "string"},
	{"cross_links", "crossLinks", "links"},
}

// orgSettingReadOnly are settings the server reports but takes from its environment, ignoring a write
var orgSettingReadOnly = []string{"streaming_aggregation_enabled", "min_auto_refresh_interval"}

func newOrgRenameCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:   "rename <new-name>",
		Short: "Change the display name of the organization",
		Long:  longOrgRename,
		Example: `  o2 organization rename "Payments team" --yes
  o2 organization rename "Staging" --org staging --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runOrgRename(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "renaming the organization")
	return cmd
}

func newOrgSettingsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "org-settings",
		Aliases: []string{"org-setting"},
		Short:   "Show and change the organization's settings",
		Long:    longOrgSettings,
	}
	cmd.AddCommand(newOrgSettingsGetCmd(), newOrgSettingsSetCmd())
	return cmd
}

func newOrgSettingsGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get",
		Short: "Show the organization's settings",
		Example: `  o2 org-settings get
  o2 org-settings get -o crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runOrgSettingsGet() },
	}
}

func newOrgSettingsSetCmd() *cobra.Command {
	var file string
	var pairs []string
	var yes bool
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Change some of the organization's settings, keeping the others",
		Long:  longOrgSettingsSet,
		Example: `  o2 org-settings set --set scrape_interval=30 --yes
  o2 org-settings set --set traceIdFieldName=traceId --set enable_streaming_search=true --yes
  o2 org-settings set -f settings.yaml --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runOrgSettingsSet(file, pairs, yes) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "JSON or YAML object of the settings to change; - reads stdin")
	cmd.Flags().StringArrayVar(&pairs, "set", nil, "KEY=VALUE, repeatable; the key is the API or the CRD name")
	addYesFlag(cmd, &yes, "changing settings of the whole organization")
	return cmd
}

func runOrgRename(newName string, yes bool) error {
	if strings.TrimSpace(newName) == "" {
		return errors.New("the new name is empty")
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if err := requireYes(yes, fmt.Sprintf("renaming organization %s changes its name for every member", s.org)); err != nil {
		return err
	}
	if err := s.client.OrgRename(ctx, s.org, newName); err != nil {
		return fail(err, fmt.Sprintf("Failed to rename organization %s: %s", s.org, oneLine(openobserve.OncallMessage(err))))
	}
	output.PrintSuccess(fmt.Sprintf("Organization %s renamed to '%s'; its identifier is unchanged", s.org, newName))
	return nil
}

func runOrgSettingsGet() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	got, err := s.client.GetOrgSettings(ctx, s.org)
	if err != nil {
		return fail(err, fmt.Sprintf("Failed to read the organization settings: %s", oneLine(err.Error())))
	}
	if outputFormat == "crd" {
		spec, notes := openobserve.OrgSettingsSpecFromServer(*got)
		spec.ConfigRef = o2types.ConfigReference{Name: crdConfigRef}
		return writeExport([]exportedObject{{kind: kindOf("org-settings"), name: "org-settings-" + s.org, spec: spec, notes: notes}},
			exportOptions{namespace: crdNamespace})
	}
	if printed, err := printAPIObject(got); printed || err != nil {
		return err
	}
	fields := openobserve.OrgSettingsFields(*got)
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "KEY\tVALUE")
	for _, k := range orgSettingKeys {
		if raw, ok := fields[k.server]; ok {
			fmt.Fprintf(w, "%s\t%s\n", k.server, string(raw))
		}
	}
	for _, k := range orgSettingReadOnly {
		if raw, ok := fields[k]; ok {
			fmt.Fprintf(w, "%s\t%s (read-only)\n", k, string(raw))
		}
	}
	return nil
}

func runOrgSettingsSet(file string, pairs []string, yes bool) error {
	change, err := orgSettingsChange(file, pairs)
	if err != nil {
		return err
	}
	keys := sortedKeys(openobserve.OrgSettingsFields(change))
	if err := requireYes(yes, "changing "+strings.Join(keys, ", ")+" affects everyone in the organization"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if err := s.client.UpdateOrgSettings(ctx, s.org, change); err != nil {
		return fail(err, oneLine(err.Error()))
	}
	output.PrintSuccess(fmt.Sprintf("Organization %s: set %s", s.org, strings.Join(keys, ", ")))
	return nil
}

// orgSettingsChange reads the settings to write from the file and the --set pairs; only those keys are sent
func orgSettingsChange(file string, pairs []string) (openobserve.OrgSettings, error) {
	var none openobserve.OrgSettings
	if file == "" && len(pairs) == 0 {
		return none, errors.New("give the settings to change with --set KEY=VALUE or -f FILE")
	}
	values := map[string]interface{}{}
	if file != "" {
		data, err := readManifestFile(file)
		if err != nil {
			return none, err
		}
		raw, err := k8syaml.YAMLToJSON(data)
		if err != nil {
			return none, fmt.Errorf("not JSON or YAML: %w", yamlKubernetesFileError(file, data, err))
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil || m == nil {
			return none, fmt.Errorf("%s must hold an object of settings", file)
		}
		for k, v := range m {
			key, err := orgSettingKeyOf(k)
			if err != nil {
				return none, err
			}
			values[key.server] = v
		}
	}
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			return none, fmt.Errorf("--set %q is not KEY=VALUE", pair)
		}
		key, err := orgSettingKeyOf(strings.TrimSpace(name))
		if err != nil {
			return none, err
		}
		v, err := orgSettingValue(key, value)
		if err != nil {
			return none, err
		}
		values[key.server] = v
	}
	if links, ok := values["cross_links"]; ok {
		values["cross_links"] = serverCrossLinks(links)
	}
	raw, _ := json.Marshal(values)
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var out openobserve.OrgSettings
	if err := dec.Decode(&out); err != nil {
		return none, fmt.Errorf("invalid setting value: %w", err)
	}
	return out, nil
}

// orgSettingKeyOf finds a writable setting by its API or CRD name
func orgSettingKeyOf(name string) (orgSettingKey, error) {
	for _, k := range orgSettingKeys {
		if name == k.server || name == k.spec {
			return k, nil
		}
	}
	for _, k := range orgSettingReadOnly {
		if name == k {
			return orgSettingKey{}, fmt.Errorf("%s is read-only: the server takes it from its environment", name)
		}
	}
	names := make([]string, 0, len(orgSettingKeys))
	for _, k := range orgSettingKeys {
		names = append(names, k.server)
	}
	return orgSettingKey{}, fmt.Errorf("unknown organization setting %q; settings: %s", name, strings.Join(names, ", "))
}

// orgSettingValue reads a --set value as the setting's type
func orgSettingValue(key orgSettingKey, value string) (interface{}, error) {
	switch key.kind {
	case "int":
		n, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("%s takes a whole number, got %q", key.server, value)
		}
		return n, nil
	case "bool":
		b, err := strconv.ParseBool(strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("%s takes true or false, got %q", key.server, value)
		}
		return b, nil
	case "links":
		var v interface{}
		if err := json.Unmarshal([]byte(value), &v); err != nil {
			return nil, fmt.Errorf("%s takes a JSON list of links: %w", key.server, err)
		}
		return v, nil
	}
	return value, nil
}

// serverCrossLinks accepts link fields as names, as the CRD writes them, or as API objects
func serverCrossLinks(v interface{}) interface{} {
	list, ok := v.([]interface{})
	if !ok {
		return v
	}
	for _, item := range list {
		link, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		fields, _ := link["fields"].([]interface{})
		for i, f := range fields {
			if name, ok := f.(string); ok {
				fields[i] = map[string]interface{}{"name": name}
			}
		}
		if link["fields"] == nil {
			link["fields"] = []interface{}{}
		}
	}
	return list
}

func sortedKeys(m map[string]json.RawMessage) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
