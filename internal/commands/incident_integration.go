package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// incidentListNotice is printed on stderr before every read of the integration list, which is not free of side effects
const incidentListNotice = "reading the incident integration list; the server creates the organization's built-in \"default\" integration when it has none"

// eventsPathToken stands for the token in an events path the CLI prints
const eventsPathToken = "<token>"

var _ = registerCommand("", newIncidentIntegrationCmd)

var _ = registerCRDKind(crdKind{kind: "IncidentIntegration", name: "incident-integration", plural: "incident-integrations", order: 570,
	collect: func(e *exporter) ([]exportedObject, error) { return e.incidentIntegrations("") },
	plan:    (*planner).planIncidentIntegration})

func newIncidentIntegrationCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "incident-integration",
		Aliases: []string{"incident-integrations"},
		Short:   "Manage incident integrations, the endpoints external alert sources post to (Enterprise)",
		Long:    longIncidentIntegration,
	}
	cmd.AddCommand(newIncidentListCmd(), newIncidentGetCmd(), newIncidentCreateCmd(), newIncidentUpdateCmd(), newIncidentToggleCmd(true),
		newIncidentToggleCmd(false), newIncidentDeleteCmd(), newIncidentRotateCmd(), newIncidentSendersCmd())
	return cmd
}

func newIncidentListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List incident integrations, without their tokens",
		Long: `List incident integrations; tokens are never printed. The server has no read
without side effects: listing creates the organization's built-in "default"
integration when it has none, and the command says so on stderr.`,
		Example: "  o2 incident-integration list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runIncidentList() },
	}
}

func newIncidentGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name-or-id>",
		Short: "Show an incident integration, without its token",
		Long: `Show an incident integration, given by name or ID; its token is never printed.
The server has no read by ID, so this reads the list, which creates the
organization's built-in "default" integration when it has none; the command
says so on stderr. With -o crd it is printed as the IncidentIntegration CRD
the OpenObserve operator applies, without a token.`,
		Example: `  o2 incident-integration get grafana-prod
  o2 incident-integration get grafana-prod -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runIncidentGet(args[0]) },
	}
}

func newIncidentCreateCmd() *cobra.Command {
	var name, sourceType, configFile, idFile string
	var destinations []string
	var disabled bool
	var tok *tokenOutput
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an incident integration and receive its token",
		Long:  longIncidentCreate,
		Example: `  o2 incident-integration create --name grafana-prod --source-type grafana --token-file ./grafana.token
  o2 incident-integration create --name am --source-type alertmanager --destination oncall-hook --show-token`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runIncidentCreate(name, sourceType, configFile, idFile, destinations, disabled, tok)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "integration name, unique in the organization and not default (required)")
	cmd.Flags().StringVar(&sourceType, "source-type", "auto", "auto, grafana, alertmanager or generic")
	cmd.Flags().StringVar(&configFile, "config-file", "", "JSON object of the integration's settings")
	cmd.Flags().StringSliceVar(&destinations, "destination", nil, "alert destination notified when this source's alerts open or join an incident, repeatable")
	cmd.Flags().BoolVar(&disabled, "disabled", false, "create it switched off, refusing alerts until enabled")
	cmd.Flags().StringVar(&idFile, "id-file", "", "write the new integration's ID to this new file as soon as OpenObserve confirms the create, before any later step")
	tok = addTokenOutputFlags(cmd)
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newIncidentUpdateCmd() *cobra.Command {
	var name string
	var destinations []string
	cmd := &cobra.Command{
		Use:   "update <id>",
		Short: "Set an incident integration's name and destinations",
		Long: `Set an incident integration's name and destinations, given by ID. Both are
replaced: --destination lists every destination it keeps, and none clears them.
The source type and settings cannot change after the create.`,
		Example: "  o2 incident-integration update 3NjP7ba46dp6qjYfICGO2ZOLAGv --name grafana-prod --destination oncall-hook",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runIncidentUpdate(args[0], name, destinations) },
	}
	cmd.Flags().StringVar(&name, "name", "", "name to keep or set (required)")
	cmd.Flags().StringSliceVar(&destinations, "destination", nil, "alert destination, repeatable; replaces every destination")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newIncidentToggleCmd(enable bool) *cobra.Command {
	use, short := "disable", "Refuse alerts sent to an incident integration"
	if enable {
		use, short = "enable", "Accept alerts sent to an incident integration"
	}
	return &cobra.Command{
		Use:     use + " <id>",
		Short:   short,
		Example: "  o2 incident-integration " + use + " 3NjP7ba46dp6qjYfICGO2ZOLAGv",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runIncidentToggle(args[0], enable) },
	}
}

func newIncidentDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "delete <id>",
		Short:   "Delete an incident integration; its token stops working",
		Example: "  o2 incident-integration delete 3NjP7ba46dp6qjYfICGO2ZOLAGv",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runIncidentDelete(args[0]) },
	}
}

func newIncidentRotateCmd() *cobra.Command {
	var tok *tokenOutput
	cmd := &cobra.Command{
		Use:   "rotate <id>",
		Short: "Issue a new token; the old one stops working at once",
		Long: `Issue a new token for an incident integration, given by ID. The old token stops
working at once, so the new one must go somewhere: pass --token-file (written
with mode 0600) or --show-token; without either nothing is sent.`,
		Example: `  o2 incident-integration rotate 3NjP7ba46dp6qjYfICGO2ZOLAGv --token-file ./grafana.token
  o2 incident-integration rotate 3NjP7ba46dp6qjYfICGO2ZOLAGv --token-file ./grafana.token --force`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runIncidentRotate(args[0], tok) },
	}
	tok = addTokenOutputFlags(cmd)
	return cmd
}

func newIncidentSendersCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "senders <id>",
		Short: "List the senders an incident integration has seen",
		Long: `List the senders that posted to an incident integration, given by ID. This
read has no side effect, so it is also the way to check an integration exists.`,
		Example: "  o2 incident-integration senders 3NjP7ba46dp6qjYfICGO2ZOLAGv -o json",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runIncidentSenders(args[0]) },
	}
}

// incidentView is an integration as the CLI shows it: never the token, nor the events path that carries it
type incidentView struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	SourceType   string          `json:"source_type"`
	Enabled      bool            `json:"enabled"`
	Config       json.RawMessage `json:"config,omitempty"`
	Destinations []string        `json:"destinations"`
}

func viewOf(in openobserve.IncidentIntegration) incidentView {
	return incidentView{ID: in.ID, Name: in.Name, SourceType: in.SourceType, Enabled: in.Enabled, Config: in.Config, Destinations: in.Destinations}
}

// listIncidentIntegrations reads the list after saying on stderr that it may create the default integration
func listIncidentIntegrations(ctx context.Context, client *openobserve.Client, org string) ([]openobserve.IncidentIntegration, error) {
	output.PrintInfo(incidentListNotice)
	return client.ListIncidentIntegrations(ctx, org)
}

func runIncidentList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := listIncidentIntegrations(ctx, s.client, s.org)
	if err != nil {
		return enterpriseFail(err, "list incident integrations")
	}
	views := make([]incidentView, 0, len(list))
	for _, in := range list {
		views = append(views, viewOf(in))
	}
	sort.SliceStable(views, func(i, j int) bool { return strings.ToLower(views[i].Name) < strings.ToLower(views[j].Name) })
	if done, err := printList(views, len(views), "incident integrations"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tSOURCE\tENABLED\tDESTINATIONS")
	for _, v := range views {
		fmt.Fprintf(w, "%s\t%s\t%s\t%t\t%s\n", v.ID, v.Name, v.SourceType, v.Enabled, sortedJoin(v.Destinations))
	}
	return nil
}

func runIncidentGet(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := listIncidentIntegrations(ctx, s.client, s.org)
	if err != nil {
		return enterpriseFail(err, "list incident integrations")
	}
	var found *openobserve.IncidentIntegration
	for i := range list {
		if list[i].ID == ref || list[i].Name == ref {
			found = &list[i]
			break
		}
	}
	if found == nil {
		return fail(errors.New("not found"), fmt.Sprintf("incident integration '%s' not found", ref))
	}
	if outputFormat == "crd" {
		spec, notes := openobserve.IncidentIntegrationSpecFromServer(*found)
		spec.ConfigRef = o2types.ConfigReference{Name: crdConfigRef}
		return writeExport([]exportedObject{{kind: kindOf("incident-integration"), name: found.Name, spec: spec, notes: notes}}, exportOptions{namespace: crdNamespace})
	}
	v := viewOf(*found)
	if printed, err := printAPIObject(v); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:           %s\nName:         %s\nSource:       %s\nEnabled:      %t\nDestinations: %s\nToken:        (not shown)\n",
		v.ID, v.Name, v.SourceType, v.Enabled, sortedJoin(v.Destinations))
	return nil
}

func runIncidentCreate(name, sourceType, configFile, idFile string, destinations []string, disabled bool, tok *tokenOutput) error {
	if !oneOf(sourceType, "auto", "grafana", "alertmanager", "generic") {
		return fmt.Errorf("unknown --source-type '%s'; use auto, grafana, alertmanager or generic", sourceType)
	}
	if name == "default" {
		return errors.New("'default' is the name of the built-in integration; choose another")
	}
	if err := tok.check(); err != nil {
		return err
	}
	if idFile != "" {
		if err := checkOutputFile(idFile, false); err != nil {
			return err
		}
		// The token writer truncates its file, so one path for both would lose the cleanup ID and leave a credential in its place.
		if tok.file != "" {
			same, err := sameOutputFile(tok.file, idFile)
			if err != nil {
				return err
			}
			if same {
				return errors.New("--id-file and --token-file must name different files")
			}
		}
	}
	var config json.RawMessage
	if configFile != "" {
		data, err := os.ReadFile(configFile)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", configFile, err)
		}
		var obj map[string]interface{}
		if err := json.Unmarshal(data, &obj); err != nil {
			return fmt.Errorf("%s is not a JSON object: %w", configFile, err)
		}
		config = data
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	created, err := s.client.CreateIncidentIntegration(ctx, s.org, name, sourceType, config, destinations)
	if err != nil {
		if openobserve.IsNameTaken(err) {
			return fail(err, fmt.Sprintf("an incident integration named '%s' already exists", name))
		}
		return enterpriseFail(err, fmt.Sprintf("create incident integration '%s'", name))
	}
	// The ID is the create's own answer, kept apart from any message, so a caller can delete what a later failed step leaves behind.
	if idFile != "" {
		// A failed ID write stops the command before the disable and the token output, so the message names both.
		unfinished := func(done string) string {
			if disabled {
				done += "; it was not disabled"
			}
			return done + "; its token was not written or shown"
		}
		if err := checkServerID("incident integration ID", created.ID); err != nil {
			done := fmt.Sprintf("incident integration '%s' was created, but its ID was not written to %s", name, idFile)
			return &partialWriteError{done: unfinished(done), err: err}
		}
		if err := writeIDFile(idFile, created.ID); err != nil {
			done := fmt.Sprintf("incident integration '%s' created with ID %s", name, created.ID)
			return &partialWriteError{done: unfinished(done), err: err}
		}
	}
	if disabled {
		if err := s.client.SetIncidentIntegrationEnabled(ctx, s.org, created.ID, false); err != nil {
			return enterpriseFail(err, fmt.Sprintf("disable incident integration '%s' (created with ID %s)", name, created.ID))
		}
	}
	output.PrintSuccess(fmt.Sprintf("Incident integration '%s' created with ID %s; senders post to %s", name, created.ID, strings.TrimSuffix(openobserve.IncidentEventsPath(s.org, "-"), "-")+eventsPathToken))
	return emitToken(tok, created.Token)
}

func runIncidentUpdate(id, name string, destinations []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if err := s.client.UpdateIncidentIntegration(ctx, s.org, id, name, destinations); err != nil {
		return enterpriseFail(err, fmt.Sprintf("update incident integration %s", id))
	}
	output.PrintSuccess(fmt.Sprintf("Incident integration %s updated", id))
	return nil
}

func runIncidentToggle(id string, enable bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if err := s.client.SetIncidentIntegrationEnabled(ctx, s.org, id, enable); err != nil {
		return enterpriseFail(err, fmt.Sprintf("switch incident integration %s", id))
	}
	state := "disabled"
	if enable {
		state = "enabled"
	}
	output.PrintSuccess(fmt.Sprintf("Incident integration %s %s", id, state))
	return nil
}

func runIncidentDelete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	exists, err := s.client.IncidentIntegrationExists(ctx, s.org, id)
	if err != nil {
		return enterpriseFail(err, fmt.Sprintf("check incident integration %s", id))
	}
	if !exists {
		return fail(errors.New("not found"), fmt.Sprintf("incident integration '%s' not found", id))
	}
	if err := s.client.DeleteIncidentIntegration(ctx, s.org, id); err != nil {
		return enterpriseFail(err, fmt.Sprintf("delete incident integration %s", id))
	}
	output.PrintSuccess(fmt.Sprintf("Incident integration %s deleted", id))
	return nil
}

func runIncidentRotate(id string, tok *tokenOutput) error {
	if !tok.requested() {
		return errors.New("rotating stops the old token at once; pass --token-file or --show-token so the new one is not lost")
	}
	if err := tok.check(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	token, err := s.client.RotateIncidentIntegrationToken(ctx, s.org, id)
	if err != nil {
		return enterpriseFail(err, fmt.Sprintf("rotate the token of incident integration %s", id))
	}
	output.PrintSuccess(fmt.Sprintf("Incident integration %s has a new token; the old one no longer works", id))
	return emitToken(tok, token)
}

func runIncidentSenders(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	raw, err := s.client.IncidentIntegrationSenders(ctx, s.org, id)
	if err != nil {
		if openobserve.IsNotFoundError(err) && !openobserve.IsEnterpriseRequired(err) && !openobserve.IsFeatureDisabled(err) {
			return fail(err, fmt.Sprintf("incident integration '%s' not found", id))
		}
		return enterpriseFail(err, fmt.Sprintf("read the senders of incident integration %s", id))
	}
	var body struct {
		Senders []map[string]interface{} `json:"senders"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return fmt.Errorf("unexpected senders answer: %w", err)
	}
	if err := checkListFormat(); err != nil {
		return err
	}
	if printed, err := output.PrintObject(body.Senders, outputFormat); printed || err != nil {
		return err
	}
	if len(body.Senders) == 0 {
		output.PrintInfo(fmt.Sprintf("Incident integration %s has no senders yet", id))
		return nil
	}
	for _, sender := range body.Senders {
		text, _ := json.Marshal(sender)
		fmt.Fprintln(output.Stdout, string(text))
	}
	return nil
}

// incidentIntegrations exports the organization's integrations but the built-in default, never with a token
func (e *exporter) incidentIntegrations(only string) ([]exportedObject, error) {
	list, err := listIncidentIntegrations(e.ctx, e.client, e.org)
	if err != nil {
		return nil, featureOff("incident integrations", err)
	}
	var out []exportedObject
	for _, in := range list {
		if in.Name == "default" || (only != "" && in.ID != only && in.Name != only) || !e.keep(in.Name) {
			continue
		}
		spec, notes := openobserve.IncidentIntegrationSpecFromServer(in)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("incident-integration"), name: in.Name, spec: spec, notes: notes})
	}
	return out, nil
}

func (p *planner) planIncidentIntegration(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveIncidentIntegration
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if err := requireName(doc, spec.Name); err != nil {
		return nil, err
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	enabled := spec.Enabled == nil || *spec.Enabled
	plan := &objectPlan{label: "incident-integration/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		var config json.RawMessage
		if spec.Config != nil {
			config = spec.Config.Raw
		}
		created, err := p.client.CreateIncidentIntegration(ctx, org, spec.Name, orDefaultString(spec.SourceType, "auto"), config, spec.Destinations)
		if err != nil {
			return err
		}
		output.PrintInfo(fmt.Sprintf("incident integration '%s' token withheld; rotate it with --token-file to receive one", spec.Name))
		if !enabled {
			return p.client.SetIncidentIntegrationEnabled(ctx, org, created.ID, false)
		}
		return nil
	}}
	// Matching by name needs the list, the only read with tokens, which may create the default integration.
	list, err := listIncidentIntegrations(p.ctx, p.client, org)
	if err != nil {
		return nil, err
	}
	var current *openobserve.IncidentIntegration
	for i := range list {
		if list[i].Name == spec.Name {
			current = &list[i]
		}
	}
	if current == nil {
		return plan, nil
	}
	plan.exists = true
	plan.label += " (" + current.ID + ")"
	stored, _ := openobserve.IncidentIntegrationSpecFromServer(*current)
	want := spec
	want.SourceType = orDefaultString(spec.SourceType, "auto")
	want.Enabled = &enabled
	want.TokenSecretRef, want.RotateToken = nil, 0
	plan.diffs, err = compareSpecs(want, stored, compareRules{})
	if err != nil {
		return nil, err
	}
	for _, d := range plan.diffs {
		if d.path[0] == "sourceType" || d.path[0] == "config" {
			return nil, fmt.Errorf("incident integration '%s': spec.%s cannot change after the create; delete and recreate it", spec.Name, d.path[0])
		}
	}
	id := current.ID
	plan.update = func(ctx context.Context) error {
		if err := p.client.UpdateIncidentIntegration(ctx, org, id, spec.Name, spec.Destinations); err != nil {
			return err
		}
		return p.client.SetIncidentIntegrationEnabled(ctx, org, id, enabled)
	}
	return plan, nil
}
