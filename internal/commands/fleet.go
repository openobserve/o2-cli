package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newFleetCmd)

// fleetTarget is the configuration a fleet create or update points the fleet at
type fleetTarget struct {
	config       string
	version      int64
	settingsFile string
}

func newFleetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "fleet",
		Aliases: []string{"fleets"},
		Short:   "Manage collector fleets, their configurations and enrollment tokens (Enterprise)",
		Long:    longFleet,
	}
	cmd.AddCommand(newFleetListCmd(), newFleetGetCmd(), newFleetCreateCmd(), newFleetUpdateCmd(), newFleetDeleteCmd(),
		newFleetConfigCmd(), newFleetTokenCmd(), newFleetSettingsCmd())
	return cmd
}

func newFleetListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List fleets",
		Long:    longFleetList,
		Example: "  o2 fleet list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetList() },
	}
}

func newFleetGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name-or-id>",
		Short: "Show a fleet",
		Example: `  o2 fleet get edge
  o2 fleet get edge -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runFleetGet(args[0]) },
	}
}

func newFleetCreateCmd() *cobra.Command {
	t := &fleetTarget{}
	var yes bool
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a fleet, optionally running a configuration version",
		Example: `  o2 fleet create edge --yes
  o2 fleet create edge --config-id edge-otel --config-version 2 --settings-file overrides.json --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runFleetCreate(cmd, args[0], t, yes) },
	}
	addFleetTargetFlags(cmd, t)
	addYesFlag(cmd, &yes, "creating the fleet")
	return cmd
}

func newFleetUpdateCmd() *cobra.Command {
	t := &fleetTarget{}
	var rename string
	var yes bool
	cmd := &cobra.Command{
		Use:   "update <name-or-id>",
		Short: "Rename a fleet, replace its overrides, or roll it to a configuration version",
		Long:  longFleetUpdate,
		Example: `  o2 fleet update edge --name edge-eu --yes
  o2 fleet update edge --config-id edge-otel --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runFleetUpdate(cmd, args[0], rename, t, yes) },
	}
	cmd.Flags().StringVar(&rename, "name", "", "new name of the fleet")
	addFleetTargetFlags(cmd, t)
	addYesFlag(cmd, &yes, "changing the fleet")
	return cmd
}

func newFleetDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <name-or-id>",
		Short:   "Delete a fleet that has no collectors and no unrevoked tokens",
		Example: "  o2 fleet delete edge --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetDelete(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "deleting the fleet")
	return cmd
}

func addFleetTargetFlags(cmd *cobra.Command, t *fleetTarget) {
	// Not --config, which would shadow the global flag naming the CLI's config file.
	cmd.Flags().StringVar(&t.config, "config-id", "", "ID of the configuration the fleet runs; setting it starts a rollout")
	cmd.Flags().Int64Var(&t.version, "config-version", 0, "with --config-id: the version to run (default: its latest)")
	cmd.Flags().StringVar(&t.settingsFile, "settings-file", "", "JSON or YAML of the fleet's overrides, replacing all of them; a field left out inherits the organization default")
}

func newFleetConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "config",
		Aliases: []string{"configs"},
		Short:   "Manage collector configurations and their published versions",
	}
	cmd.AddCommand(newFleetConfigListCmd(), newFleetConfigGetCmd(), newFleetConfigCreateCmd(), newFleetConfigValidateCmd(),
		newFleetConfigPublishCmd(), newFleetConfigVersionsCmd(), newFleetConfigDeleteCmd())
	return cmd
}

func newFleetConfigListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List collector configurations",
		Example: "  o2 fleet config list",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetConfigList() },
	}
}

func newFleetConfigGetCmd() *cobra.Command {
	var yamlOnly, showSecrets bool
	cmd := &cobra.Command{
		Use:   "get <id>",
		Short: "Show a configuration, or with --yaml the YAML of its latest version",
		Long:  longFleetConfigGet,
		Example: `  o2 fleet config get edge-otel
  o2 fleet config get edge-otel --yaml > edge-otel.yaml
  o2 fleet config get edge-otel --yaml --show-secrets > edge-otel.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFleetConfigGet(args[0], yamlOnly, showSecrets)
		},
	}
	cmd.Flags().BoolVar(&yamlOnly, "yaml", false, "print the YAML of the latest version, or of the draft when none is published")
	cmd.Flags().BoolVar(&showSecrets, "show-secrets", false, "print credentials in the YAML as stored instead of "+openobserve.SecretPlaceholder)
	return cmd
}

func newFleetConfigCreateCmd() *cobra.Command {
	var file, description string
	var yes bool
	cmd := &cobra.Command{
		Use:     "create <id>",
		Short:   "Create a configuration whose draft is the file; publish makes it a version",
		Long:    longFleetConfigCreate,
		Example: "  o2 fleet config create edge-otel -f collector.yaml --description 'edge collectors' --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFleetConfigCreate(args[0], file, description, yes)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "OpenTelemetry collector YAML; - reads stdin (required)")
	cmd.Flags().StringVar(&description, "description", "", "description, fixed at creation")
	addYesFlag(cmd, &yes, "creating the configuration")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newFleetConfigValidateCmd() *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:     "validate",
		Short:   "Check collector YAML against the organization's rules without saving it",
		Long:    longFleetConfigValidate,
		Example: "  o2 fleet config validate -f collector.yaml",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetConfigValidate(file) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "OpenTelemetry collector YAML; - reads stdin (required)")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newFleetConfigPublishCmd() *cobra.Command {
	var file, message string
	var yes bool
	cmd := &cobra.Command{
		Use:     "publish <id>",
		Short:   "Publish collector YAML as the configuration's next immutable version",
		Example: "  o2 fleet config publish edge-otel -f collector.yaml --message 'raise batch size' --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFleetConfigPublish(args[0], file, message, yes)
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "OpenTelemetry collector YAML; - reads stdin (required)")
	cmd.Flags().StringVar(&message, "message", "", "note recorded on the version")
	addYesFlag(cmd, &yes, "publishing a version")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newFleetConfigVersionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "versions <id>",
		Short:   "List a configuration's published versions",
		Example: "  o2 fleet config versions edge-otel",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetConfigVersions(args[0]) },
	}
}

func newFleetConfigDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <id>",
		Short:   "Delete a configuration no fleet, collector or rollout uses",
		Example: "  o2 fleet config delete edge-otel --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetConfigDelete(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "deleting the configuration and its versions")
	return cmd
}

func newFleetTokenCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "token",
		Aliases: []string{"tokens"},
		Short:   "Manage the enrollment tokens collectors join fleets with",
	}
	cmd.AddCommand(newFleetTokenListCmd(), newFleetTokenCreateCmd(), newFleetTokenRevokeCmd())
	return cmd
}

func newFleetTokenListCmd() *cobra.Command {
	var fleet string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List enrollment tokens; their values are never shown",
		Example: "  o2 fleet token list --fleet edge",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetTokenList(fleet) },
	}
	cmd.Flags().StringVar(&fleet, "fleet", "", "only the tokens of this fleet (name or ID)")
	return cmd
}

func newFleetTokenCreateCmd() *cobra.Command {
	var fleet string
	var expires, maxUses int64
	var yes bool
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create an enrollment token; it is shown only now",
		Long:  longFleetTokenCreate,
		Example: `  o2 fleet token create edge-hosts --fleet edge --token-file edge.token --yes
  o2 fleet token create edge-hosts --fleet edge --expires-in-days 30 --max-uses 100 --show-token --yes`,
		Args: cobra.ExactArgs(1),
	}
	out := addTokenOutputFlags(cmd)
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return runFleetTokenCreate(cmd, args[0], fleet, expires, maxUses, out, yes)
	}
	cmd.Flags().StringVar(&fleet, "fleet", openobserve.FleetDefaultID, "fleet the enrolling collectors join (name or ID)")
	cmd.Flags().Int64Var(&expires, "expires-in-days", 0, "days until the token expires (default: never)")
	cmd.Flags().Int64Var(&maxUses, "max-uses", 0, "how many collectors may enroll with it (default: unlimited)")
	addYesFlag(cmd, &yes, "creating an enrollment token")
	return cmd
}

func newFleetTokenRevokeCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "revoke <id>",
		Short:   "Revoke an enrollment token and disconnect the collectors that enrolled with it",
		Long:    longFleetTokenRevoke,
		Example: "  o2 fleet token revoke 3NjlOvysWViGy1IJKOy24U35wPO --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetTokenRevoke(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "revoking the token")
	return cmd
}

func newFleetSettingsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Show and change the organization's fleet settings",
	}
	get := &cobra.Command{
		Use:     "get",
		Short:   "Show the fleet settings",
		Example: "  o2 fleet settings get -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetSettingsGet() },
	}
	var file string
	var yes bool
	set := &cobra.Command{
		Use:     "set",
		Short:   "Change fleet settings; fields the file leaves out keep their values",
		Long:    longFleetSettingsSet,
		Example: "  o2 fleet settings set -f fleet-settings.json --yes",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runFleetSettingsSet(file, yes) },
	}
	set.Flags().StringVarP(&file, "file", "f", "", "JSON or YAML object of the settings to change; - reads stdin (required)")
	addYesFlag(set, &yes, "changing the fleet settings of the whole organization")
	_ = set.MarkFlagRequired("file")
	cmd.AddCommand(get, set)
	return cmd
}

func runFleetList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListFleets(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list fleets")
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	if done, err := printList(list, len(list), "fleets"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tCONFIG\tVERSION")
	for _, f := range list {
		config, version := "-", "-"
		if d := f.Desired(); d != nil {
			config, version = d.Config, fmt.Sprint(d.Version)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", f.ID, f.Name, config, version)
	}
	return nil
}

func runFleetGet(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	f, err := lookupFleet(ctx, s, ref)
	if err != nil {
		return err
	}
	if outputFormat == "crd" {
		spec, notes := openobserve.FleetSpecFromServer(*f, "")
		spec.ConfigRef = o2types.ConfigReference{Name: crdConfigRef}
		return writeExport([]exportedObject{{kind: kindOf("fleet"), name: f.Name, spec: spec, notes: notes}}, exportOptions{namespace: crdNamespace})
	}
	if printed, err := printAPIObject(f); printed || err != nil {
		return err
	}
	config := "-"
	if d := f.Desired(); d != nil {
		config = fmt.Sprintf("%s version %d", d.Config, d.Version)
	}
	raw, _ := json.Marshal(f.Settings)
	fmt.Fprintf(output.Stdout, "ID:        %s\nName:      %s\nRuns:      %s\nOverrides: %s\n", f.ID, f.Name, config, string(raw))
	return nil
}

func runFleetCreate(cmd *cobra.Command, name string, t *fleetTarget, yes bool) error {
	if err := t.check(cmd); err != nil {
		return err
	}
	settings, err := t.settings()
	if err != nil {
		return err
	}
	if err := requireYes(yes, "creating fleet "+name); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	id, err := s.client.CreateFleet(ctx, s.org, name)
	if err != nil {
		return fleetFail(err, "create fleet "+name)
	}
	output.PrintSuccess(fmt.Sprintf("Fleet '%s' created with ID %s", name, id))
	return applyFleetTarget(ctx, s, id, name, t, settings)
}

func runFleetUpdate(cmd *cobra.Command, ref, rename string, t *fleetTarget, yes bool) error {
	if rename == "" && t.config == "" && t.settingsFile == "" {
		return errors.New("give --name, --config-id or --settings-file")
	}
	if err := t.check(cmd); err != nil {
		return err
	}
	settings, err := t.settings()
	if err != nil {
		return err
	}
	if err := requireYes(yes, "changing fleet "+ref); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	f, err := lookupFleet(ctx, s, ref)
	if err != nil {
		return err
	}
	name := f.Name
	if rename != "" && rename != f.Name {
		if err := s.client.RenameFleet(ctx, s.org, f.ID, rename); err != nil {
			return fleetFail(err, "rename fleet "+f.Name)
		}
		output.PrintSuccess(fmt.Sprintf("Fleet %s renamed from '%s' to '%s'", f.ID, f.Name, rename))
		name = rename
	}
	return applyFleetTarget(ctx, s, f.ID, name, t, settings)
}

// applyFleetTarget replaces the overrides and sets the configuration version a create or update names
func applyFleetTarget(ctx context.Context, s *session, id, name string, t *fleetTarget, settings *openobserve.FleetSettings) error {
	if settings != nil {
		if err := s.client.PutFleetSettings(ctx, s.org, id, *settings); err != nil {
			return fleetFail(err, "set the overrides of fleet "+name)
		}
		output.PrintSuccess(fmt.Sprintf("Fleet '%s': overrides replaced", name))
	}
	if t.config == "" {
		return nil
	}
	version := t.version
	if version == 0 {
		cfg, err := s.client.GetFleetConfig(ctx, s.org, t.config)
		if err != nil {
			return fleetFail(err, "read fleet configuration "+t.config)
		}
		if cfg == nil || cfg.LatestVersion == 0 {
			return fail(errors.New("not published"), fmt.Sprintf("fleet configuration '%s' does not exist or has no published version", t.config))
		}
		version = cfg.LatestVersion
	}
	if err := s.client.SetFleetDesired(ctx, s.org, id, openobserve.FleetVersion{Config: t.config, Version: version}); err != nil {
		return fleetFail(err, fmt.Sprintf("roll fleet %s to %s version %d", name, t.config, version))
	}
	output.PrintSuccess(fmt.Sprintf("Fleet '%s' runs %s version %d; the server rolls it out", name, t.config, version))
	return nil
}

// check refuses a --config-version that has no --config-id to apply to
func (t *fleetTarget) check(cmd *cobra.Command) error {
	if cmd.Flags().Changed("config-version") && t.config == "" {
		return errors.New("--config-version needs --config-id")
	}
	return nil
}

// settings reads --settings-file, or nil when none was given
func (t *fleetTarget) settings() (*openobserve.FleetSettings, error) {
	if t.settingsFile == "" {
		return nil, nil
	}
	m, err := readJSONObject(t.settingsFile)
	if err != nil {
		return nil, err
	}
	var out openobserve.FleetSettings
	if err := decodeStrict(m, &out); err != nil {
		return nil, fmt.Errorf("%s: %w", t.settingsFile, err)
	}
	return &out, nil
}

func runFleetDelete(ref string, yes bool) error {
	if err := requireYes(yes, "deleting fleet "+ref); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	f, err := lookupFleet(ctx, s, ref)
	if err != nil {
		return err
	}
	if err := s.client.DeleteFleet(ctx, s.org, f.ID); err != nil {
		if openobserve.IsFleetConflict(err) {
			return fail(err, fmt.Sprintf("OpenObserve keeps fleet '%s' while it has collectors or unrevoked tokens: %s", f.Name, oneLine(openobserve.OncallMessage(err))))
		}
		return fleetFail(err, "delete fleet "+f.Name)
	}
	output.PrintSuccess(fmt.Sprintf("Fleet '%s' (ID %s) deleted", f.Name, f.ID))
	return nil
}

func runFleetConfigList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListFleetConfigs(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list fleet configurations")
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	if done, err := printList(list, len(list), "fleet configurations"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tLATEST\tLIVE\tCOLLECTORS\tDESCRIPTION")
	for _, c := range list {
		live := "-"
		if c.LiveVersion != nil {
			live = fmt.Sprint(*c.LiveVersion)
		}
		fmt.Fprintf(w, "%s\t%d\t%s\t%d\t%s\n", c.ID, c.LatestVersion, live, c.Collectors, c.Description)
	}
	return nil
}

func runFleetConfigGet(id string, yamlOnly, showSecrets bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := lookupFleetConfig(ctx, s, id)
	if err != nil {
		return err
	}
	if yamlOnly {
		text, err := fleetConfigYAML(ctx, s.client, s.org, d)
		if err != nil {
			return fleetFail(err, "read the YAML of fleet configuration "+id)
		}
		if !showSecrets {
			text = redactedCollectorYAML(text)
		}
		_, err = fmt.Fprint(output.Stdout, text)
		return err
	}
	if d.Draft != nil && !showSecrets {
		d.Draft.YAML = redactedCollectorYAML(d.Draft.YAML)
	}
	if printed, err := printAPIObject(d); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nDescription: %s\nLatest:      %d\nDraft:       %t\nCollectors:  %d\n",
		d.ID, d.Description, d.LatestVersion, d.Draft != nil, d.Collectors)
	return nil
}

func runFleetConfigCreate(id, file, description string, yes bool) error {
	text, err := readCollectorYAML(file)
	if err != nil {
		return err
	}
	if err := refuseWithheldSecrets(file, text); err != nil {
		return err
	}
	if err := requireYes(yes, "creating fleet configuration "+id); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if err := validateCollectorYAML(ctx, s, text); err != nil {
		return err
	}
	if err := s.client.CreateFleetConfig(ctx, s.org, id, description, text); err != nil {
		if openobserve.IsFleetConflict(err) {
			return fail(err, fmt.Sprintf("fleet configuration '%s' already exists (publish a new version with 'o2 fleet config publish')", id))
		}
		return fleetFail(err, "create fleet configuration "+id)
	}
	output.PrintSuccess(fmt.Sprintf("Fleet configuration '%s' created with the file as its draft; 'o2 fleet config publish' makes it a version", id))
	return nil
}

func runFleetConfigValidate(file string) error {
	text, err := readCollectorYAML(file)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	issues, err := s.client.ValidateFleetConfig(ctx, s.org, text)
	if err != nil {
		return fleetFail(err, "validate the configuration")
	}
	issues = scrubbedIssues(issues, collectorYAMLSecrets(text))
	if printed, err := printAPIObject(issues); printed || err != nil {
		if err == nil && len(issues.Errors()) > 0 {
			return &exitError{code: 1, err: errors.New("the configuration has errors"), silent: true}
		}
		return err
	}
	for _, line := range fleetIssueLines(issues) {
		fmt.Fprintln(output.Stdout, line)
	}
	if errs := issues.Errors(); len(errs) > 0 {
		return fail(errors.New("invalid"), fmt.Sprintf("OpenObserve refuses this configuration: %s", plural(len(errs), "error")))
	}
	output.PrintSuccess("The configuration is valid")
	return nil
}

func runFleetConfigPublish(id, file, message string, yes bool) error {
	text, err := readCollectorYAML(file)
	if err != nil {
		return err
	}
	if err := refuseWithheldSecrets(file, text); err != nil {
		return err
	}
	if err := requireYes(yes, "publishing a new version of fleet configuration "+id); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	version, err := s.client.PublishFleetConfigVersion(ctx, s.org, id, text, message)
	if issues, ok := openobserve.FleetValidationIssues(err); ok {
		return fail(err, "OpenObserve refused to publish the configuration: "+refusedIssues(issues.Errors()))
	}
	if err != nil {
		return fleetFail(err, "publish fleet configuration "+id)
	}
	output.PrintSuccess(fmt.Sprintf("Fleet configuration '%s' version %d published; fleets move to it only when set to it", id, version))
	return nil
}

func runFleetConfigVersions(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := lookupFleetConfig(ctx, s, id)
	if err != nil {
		return err
	}
	if done, err := printList(d.Versions, len(d.Versions), "published versions"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "VERSION\tLIVE\tAUTHOR\tPUBLISHED\tMESSAGE")
	for _, v := range d.Versions {
		fmt.Fprintf(w, "%d\t%t\t%s\t%s\t%s\n", v.Version, v.Live, v.Author, millisText(v.At), v.Message)
	}
	return nil
}

func runFleetConfigDelete(id string, yes bool) error {
	if err := requireYes(yes, "deleting fleet configuration "+id+" and its versions"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if _, err := lookupFleetConfig(ctx, s, id); err != nil {
		return err
	}
	if err := s.client.DeleteFleetConfig(ctx, s.org, id); err != nil {
		if openobserve.IsFleetInUse(err) {
			return fail(err, fmt.Sprintf("OpenObserve keeps fleet configuration '%s' while it is used: %s", id, oneLine(openobserve.OncallMessage(err))))
		}
		return fleetFail(err, "delete fleet configuration "+id)
	}
	output.PrintSuccess(fmt.Sprintf("Fleet configuration '%s' deleted", id))
	return nil
}

func runFleetTokenList(fleet string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListFleetTokens(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list enrollment tokens")
	}
	if fleet != "" {
		f, err := lookupFleet(ctx, s, fleet)
		if err != nil {
			return err
		}
		kept := list[:0]
		for _, t := range list {
			if t.Fleet.ID == f.ID {
				kept = append(kept, t)
			}
		}
		list = kept
	}
	if done, err := printList(list, len(list), "enrollment tokens"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tPREFIX\tFLEET\tUSES\tEXPIRES\tREVOKED")
	for _, t := range list {
		uses := fmt.Sprint(t.Uses)
		if t.MaxUses != nil {
			uses += fmt.Sprintf("/%d", *t.MaxUses)
		}
		expires := "never"
		if t.ExpiresAt != nil {
			expires = millisText(*t.ExpiresAt)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%t\n", t.ID, t.Name, t.Prefix, t.Fleet.ID, uses, expires, t.Revoked)
	}
	return nil
}

func runFleetTokenCreate(cmd *cobra.Command, name, fleet string, expires, maxUses int64, out *tokenOutput, yes bool) error {
	if err := out.check(); err != nil {
		return err
	}
	if err := requireYes(yes, "an enrollment token lets any holder add collectors to the fleet"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	f, err := lookupFleet(ctx, s, fleet)
	if err != nil {
		return err
	}
	req := openobserve.FleetTokenRequest{Name: name, Fleet: f.ID}
	if cmd.Flags().Changed("expires-in-days") {
		req.ExpiresInDays = &expires
	}
	if cmd.Flags().Changed("max-uses") {
		req.MaxUses = &maxUses
	}
	tok, err := s.client.CreateFleetToken(ctx, s.org, req)
	if err != nil {
		return fleetFail(err, "create enrollment token "+name)
	}
	output.PrintSuccess(fmt.Sprintf("Enrollment token '%s' created with ID %s for fleet '%s'", name, tok.ID, f.Name))
	return emitToken(out, tok.Token)
}

func runFleetTokenRevoke(id string, yes bool) error {
	if err := requireYes(yes, "revoking enrollment token "+id+" disconnects the collectors that enrolled with it"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	tok, err := s.client.FindFleetToken(ctx, s.org, id)
	if err != nil {
		return enterpriseFail(err, "list enrollment tokens")
	}
	if tok == nil {
		return fail(errors.New("not found"), fmt.Sprintf("enrollment token '%s' not found", id))
	}
	if err := s.client.RevokeFleetToken(ctx, s.org, id); err != nil {
		return fleetFail(err, "revoke enrollment token "+id)
	}
	output.PrintSuccess(fmt.Sprintf("Enrollment token '%s' (ID %s) revoked; it stays listed until its fleet is deleted", tok.Name, id))
	return nil
}

func runFleetSettingsGet() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	got, err := s.client.GetFleetOrgSettings(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "read the fleet settings")
	}
	if printed, err := printAPIObject(got); printed || err != nil {
		return err
	}
	var m map[string]interface{}
	raw, _ := json.Marshal(got)
	_ = json.Unmarshal(raw, &m)
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "FIELD\tVALUE")
	for _, kv := range flatten("", m) {
		fmt.Fprintf(w, "%s\t%s\n", kv[0], kv[1])
	}
	return nil
}

func runFleetSettingsSet(file string, yes bool) error {
	change, err := readJSONObject(file)
	if err != nil {
		return err
	}
	var check openobserve.FleetOrgSettings
	if err := decodeStrict(change, &check); err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if err := requireYes(yes, "fleet settings apply to every fleet of the organization"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := s.client.GetFleetOrgSettings(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "read the fleet settings")
	}
	// The PUT replaces every field, so the file is laid over the current settings.
	var base map[string]interface{}
	raw, _ := json.Marshal(current)
	_ = json.Unmarshal(raw, &base)
	var next openobserve.FleetOrgSettings
	if err := decodeStrict(mergeJSON(base, change), &next); err != nil {
		return err
	}
	if err := s.client.PutFleetOrgSettings(ctx, s.org, next); err != nil {
		return fleetFail(err, "write the fleet settings")
	}
	output.PrintSuccess("Fleet settings updated")
	return nil
}

// lookupFleet finds a fleet by ID, then by name from the list
func lookupFleet(ctx context.Context, s *session, ref string) (*openobserve.Fleet, error) {
	f, err := s.client.GetFleet(ctx, s.org, ref)
	if err != nil && !isFleetLookupMiss(err) {
		return nil, enterpriseFail(err, "read fleet "+ref)
	}
	if f != nil {
		return f, nil
	}
	f, err = s.client.FindFleet(ctx, s.org, ref)
	if err != nil {
		return nil, enterpriseFail(err, "list fleets")
	}
	if f == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("fleet '%s' not found", ref))
	}
	return f, nil
}

// isFleetLookupMiss is the answer to a name tried as an ID, which some releases give as 400 or 403 rather than 404
func isFleetLookupMiss(err error) bool {
	if openobserve.IsEnterpriseRequired(err) || openobserve.IsFeatureDisabled(err) {
		return false
	}
	code, _ := openobserve.APIStatus(err)
	return code == 400 || code == 403 || code == 404
}

func lookupFleetConfig(ctx context.Context, s *session, id string) (*openobserve.FleetConfigDetail, error) {
	d, err := s.client.GetFleetConfigDetail(ctx, s.org, id)
	if err != nil {
		return nil, enterpriseFail(err, "read fleet configuration "+id)
	}
	if d == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("fleet configuration '%s' not found", id))
	}
	return d, nil
}

// fleetConfigYAML is the YAML of the latest published version, or the draft's when none is published
func fleetConfigYAML(ctx context.Context, client *openobserve.Client, org string, d *openobserve.FleetConfigDetail) (string, error) {
	if d.LatestVersion > 0 {
		return client.FleetConfigVersionYAML(ctx, org, d.ID, d.LatestVersion)
	}
	if d.Draft != nil {
		return d.Draft.YAML, nil
	}
	return "", nil
}

// validateCollectorYAML refuses, before anything is saved, YAML the server's validation finds errors in
func validateCollectorYAML(ctx context.Context, s *session, text string) error {
	issues, err := s.client.ValidateFleetConfig(ctx, s.org, text)
	if err != nil {
		return fleetFail(err, "validate the configuration")
	}
	if errs := issues.Errors(); len(errs) > 0 {
		return fail(errors.New("invalid"), "OpenObserve refuses this configuration, so nothing was saved: "+refusedIssues(errs))
	}
	return nil
}

// redactedCollectorYAML withholds the credentials of collector YAML; YAML that does not parse is withheld whole
func redactedCollectorYAML(text string) string {
	out, _, err := openobserve.FleetConfigYAMLRedact(text)
	if err != nil {
		output.PrintWarning("the collector YAML does not parse, so it is withheld; pass --show-secrets to see it")
		return openobserve.SecretPlaceholder + "\n"
	}
	return out
}

// refuseWithheldSecrets stops, before any request, a write of YAML that still holds an export's placeholder
func refuseWithheldSecrets(file, text string) error {
	if openobserve.FleetConfigYAMLHasPlaceholder(text) {
		return fmt.Errorf("%s still holds %s; put the real credentials in it, or use 'o2 apply', which keeps the server's values", file, openobserve.SecretPlaceholder)
	}
	return nil
}

func readCollectorYAML(file string) (string, error) {
	data, err := readManifestFile(file)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("%s is empty", file)
	}
	return string(data), nil
}

// refusedIssues counts a refused configuration's errors; their text may quote the YAML's credentials, so only validate prints it
func refusedIssues(errs []string) string {
	return plural(len(errs), "error") + "; 'o2 fleet config validate -f FILE' lists them"
}

// scrubbedIssues is issues with the YAML's credentials, in every form a server may echo them in, removed from their text
func scrubbedIssues(issues openobserve.FleetConfigIssues, secrets []string) openobserve.FleetConfigIssues {
	out := make(openobserve.FleetConfigIssues, len(issues))
	for k, list := range issues {
		for _, i := range list {
			i.Text = scrubSecrets(i.Text, secrets)
			out[k] = append(out[k], i)
		}
	}
	return out
}

func fleetIssueLines(issues openobserve.FleetConfigIssues) []string {
	keys := make([]string, 0, len(issues))
	for k := range issues {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		where := "configuration"
		if k != "" {
			where = "pipeline " + k
		}
		for _, i := range issues[k] {
			out = append(out, fmt.Sprintf("%s: %s: %s", i.Severity, where, i.Text))
		}
	}
	return out
}

// fleetFail reports a 400, 409 or 422 as the server's message, so the line does not carry a whole response body
func fleetFail(err error, action string) error {
	if code, _ := openobserve.APIStatus(err); code == 400 || code == 409 || code == 422 {
		return fail(err, fmt.Sprintf("Failed to %s: OpenObserve refused it: %s", action, oneLine(openobserve.OncallMessage(err))))
	}
	return enterpriseFail(err, action)
}

// decodeStrict decodes a JSON object into out, refusing fields out does not have
func decodeStrict(m map[string]interface{}, out interface{}) error {
	raw, _ := json.Marshal(m)
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("invalid settings: %w", err)
	}
	return nil
}

// millisText shows a millisecond timestamp as RFC 3339 UTC
func millisText(ms int64) string {
	if ms == 0 {
		return "-"
	}
	return time.UnixMilli(ms).UTC().Format(time.RFC3339)
}
