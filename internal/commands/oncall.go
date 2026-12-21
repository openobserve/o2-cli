package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newOncallCmd)

var _ = registerCRDKind(crdKind{kind: "OncallTeam", name: "oncall-team", plural: "oncall-teams", order: 550, defaultExport: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.oncallTeams("") },
	plan:    (*planner).planOncallTeam})

var _ = registerCRDKind(crdKind{kind: "OncallOwnershipRule", name: "oncall-ownership-rule", plural: "oncall-ownership-rules", order: 560,
	defaultExport: true, collect: (*exporter).oncallOwnershipRules, plan: (*planner).planOncallOwnershipRule})

func newOncallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "oncall",
		Short: "Manage on-call teams, their members, schedules, escalation and ownership (Enterprise)",
		Long:  longOncall,
	}
	team := &cobra.Command{Use: "team", Aliases: []string{"teams"}, Short: "Manage on-call teams"}
	team.AddCommand(newOncallTeamListCmd(), newOncallTeamGetCmd(), newOncallTeamCreateCmd(), newOncallTeamUpdateCmd(), newOncallTeamDeleteCmd())
	member := &cobra.Command{Use: "member", Aliases: []string{"members"}, Short: "Manage the members of an on-call team"}
	member.AddCommand(newOncallMemberListCmd(), newOncallMemberChangeCmd(true), newOncallMemberChangeCmd(false))
	ownership := &cobra.Command{Use: "ownership", Short: "Manage the rules that give teams ownership of dimension paths"}
	ownership.AddCommand(newOwnershipListCmd(), newOwnershipCreateCmd(), newOwnershipUpdateCmd(), newOwnershipDeleteCmd())
	cmd.AddCommand(team, member, newOncallPartCmd("schedule", "the team's rotations"), newOncallPartCmd("policy", "the team's escalation policy"),
		newOncallPartCmd("channel", "the alert destinations the team's pages are posted to"), ownership)
	return cmd
}

func newOncallTeamListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List on-call teams",
		Example: "  o2 oncall team list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallTeamList() },
	}
}

func newOncallTeamGetCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "get <team-name-or-id>",
		Short: "Show an on-call team with its members",
		Long: `Show an on-call team with its members. With -o crd it is printed as the
OncallTeam CRD the OpenObserve operator applies, with its members, schedule,
escalation policy and channel; it holds users' emails.`,
		Example: `  o2 oncall team get payments
  o2 oncall team get payments -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runOncallTeamGet(args[0]) },
	}
	addCRDFlags(cmd)
	return cmd
}

func newOncallTeamCreateCmd() *cobra.Command {
	var timezone, description, file string
	var members []string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create [name]",
		Short: "Create an on-call team",
		Long:  longOncallTeamCreate,
		Example: `  o2 oncall team create payments --timezone Europe/Berlin --member alice@example.com
  o2 oncall team create -f team.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if crd {
				return runOncallTeamApplyFile(file, "", true)
			}
			if len(args) != 1 || file != "" {
				return errors.New("give the team's name, or -f with --crd")
			}
			return runOncallTeamCreate(args[0], timezone, description, members)
		},
	}
	cmd.Flags().StringVar(&timezone, "timezone", "UTC", "IANA timezone the team's schedule is read in")
	cmd.Flags().StringVar(&description, "description", "", "free text about the team")
	cmd.Flags().StringSliceVar(&members, "member", nil, "email of a user of the organization to add, repeatable; none by default")
	cmd.Flags().StringVarP(&file, "file", "f", "", "with --crd: OncallTeam CRD YAML, with the Secrets its emailFrom names; - reads stdin")
	cmd.Flags().BoolVar(&crd, "crd", false, "create from --file, with members, schedule, escalation policy and channel")
	return cmd
}

func newOncallTeamUpdateCmd() *cobra.Command {
	var name, timezone, description, file string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [team-name-or-id]",
		Short: "Change an on-call team, keeping its ID",
		Long: `Change an on-call team's name, timezone or description; flags not given keep
their value. With -f and --crd the team is made to match an OncallTeam CRD as
the operator does it: members not listed are removed, and the schedule,
escalation policy and channel are replaced when the file sets them.`,
		Example: `  o2 oncall team update payments --description "Payments on-call"
  o2 oncall team update -f team.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if crd {
				return runOncallTeamApplyFile(file, firstArg(args), false)
			}
			if len(args) != 1 {
				return errors.New("give the team's name or ID, or -f with --crd")
			}
			return runOncallTeamUpdate(cmd, args[0], name, timezone, description)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "new name")
	cmd.Flags().StringVar(&timezone, "timezone", "", "new IANA timezone")
	cmd.Flags().StringVar(&description, "description", "", "new description; empty clears it")
	cmd.Flags().StringVarP(&file, "file", "f", "", "with --crd: OncallTeam CRD YAML; - reads stdin")
	cmd.Flags().BoolVar(&crd, "crd", false, "update from --file")
	return cmd
}

func newOncallTeamDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "delete <team-name-or-id>",
		Short:   "Delete an on-call team with its members, schedule, policy and ownership rules",
		Example: "  o2 oncall team delete payments",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallTeamDelete(args[0]) },
	}
}

func newOncallMemberListCmd() *cobra.Command {
	var team string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List a team's members",
		Example: "  o2 oncall member list --team payments",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallMemberList(team) },
	}
	cmd.Flags().StringVar(&team, "team", "", "team name or ID (required)")
	_ = cmd.MarkFlagRequired("team")
	return cmd
}

func newOncallMemberChangeCmd(add bool) *cobra.Command {
	var team string
	var yes bool
	use, short := "remove", "Take a user off a team"
	if add {
		use, short = "add", "Add a user of the organization to a team"
	}
	cmd := &cobra.Command{
		Use:     use + " <email>",
		Short:   short,
		Example: "  o2 oncall member " + use + " alice@example.com --team payments",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallMemberChange(team, args[0], add, yes) },
	}
	if !add {
		cmd.Long = `Take a user off an on-call team. OpenObserve Enterprise deletes a team whose
last member leaves, with its schedule, policy and ownership rules, so removing
the last member needs --yes.`
		addYesFlag(cmd, &yes, "removing the team's last member, which deletes the team")
	}
	cmd.Flags().StringVar(&team, "team", "", "team name or ID (required)")
	_ = cmd.MarkFlagRequired("team")
	return cmd
}

// newOncallPartCmd is 'o2 oncall schedule|policy|channel get|set', which read and replace one part of a team
func newOncallPartCmd(part, what string) *cobra.Command {
	cmd := &cobra.Command{Use: part, Short: "Show or replace " + what}
	var getTeam, setTeam, file string
	get := &cobra.Command{
		Use:     "get",
		Short:   "Show " + what + " as the API returns it",
		Example: "  o2 oncall " + part + " get --team payments -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallPartGet(part, getTeam) },
	}
	get.Flags().StringVar(&getTeam, "team", "", "team name or ID (required)")
	_ = get.MarkFlagRequired("team")
	set := &cobra.Command{
		Use:     "set",
		Short:   "Replace " + what + " with a raw API JSON body",
		Long:    longOncallPartSet,
		Example: "  o2 oncall " + part + " set --team payments -f " + part + ".json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallPartSet(part, setTeam, file) },
	}
	set.Flags().StringVar(&setTeam, "team", "", "team name or ID (required)")
	set.Flags().StringVarP(&file, "file", "f", "", "raw API JSON body; - reads stdin (required)")
	_ = set.MarkFlagRequired("team")
	_ = set.MarkFlagRequired("file")
	cmd.AddCommand(get, set)
	return cmd
}

func newOwnershipListCmd() *cobra.Command {
	var team string
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List ownership rules",
		Example: "  o2 oncall ownership list --team payments",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOwnershipList(team) },
	}
	cmd.Flags().StringVar(&team, "team", "", "only the rules of this team (name or ID)")
	return cmd
}

func newOwnershipCreateCmd() *cobra.Command {
	var team string
	var dims []string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Give a team ownership of a dimension path",
		Long: `Give a team ownership of a path of dimensions, such as service=checkout. Every
--dimension must match; a value ending in * claims a prefix. A path another
rule already claims is refused.`,
		Example: "  o2 oncall ownership create --team payments --dimension service=checkout --dimension env=prod",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOwnershipWrite("", team, dims) },
	}
	cmd.Flags().StringVar(&team, "team", "", "team name or ID (required)")
	cmd.Flags().StringSliceVar(&dims, "dimension", nil, "KEY=VALUE that must match, repeatable (required)")
	_ = cmd.MarkFlagRequired("team")
	_ = cmd.MarkFlagRequired("dimension")
	return cmd
}

func newOwnershipUpdateCmd() *cobra.Command {
	var team string
	var dims []string
	cmd := &cobra.Command{
		Use:     "update <rule-id>",
		Short:   "Change a rule's team or dimensions, keeping its ID",
		Example: "  o2 oncall ownership update 3NjP707dTZz6tj4OCXyA6a4wxr3 --team platform",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if team == "" && len(dims) == 0 {
				return errors.New("give --team or --dimension")
			}
			return runOwnershipWrite(args[0], team, dims)
		},
	}
	cmd.Flags().StringVar(&team, "team", "", "new team (name or ID)")
	cmd.Flags().StringSliceVar(&dims, "dimension", nil, "KEY=VALUE, repeatable; replaces every dimension")
	return cmd
}

func newOwnershipDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "delete <rule-id>",
		Short:   "Delete an ownership rule",
		Example: "  o2 oncall ownership delete 3NjP707dTZz6tj4OCXyA6a4wxr3",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runOwnershipDelete(args[0]) },
	}
}

func runOncallTeamList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListOncallTeams(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list on-call teams")
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	if done, err := printList(list, len(list), "on-call teams"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tTIMEZONE")
	for _, t := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\n", t.ID, t.Name, t.Timezone)
	}
	return nil
}

func runOncallTeamGet(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	if outputFormat == "crd" {
		e := &exporter{ctx: ctx, client: s.client, org: s.org, opts: exportOptions{configRef: crdConfigRef}}
		obj, err := e.oncallTeam(*team)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("export on-call team '%s'", team.Name))
		}
		return writeExport([]exportedObject{obj}, exportOptions{namespace: crdNamespace})
	}
	members, err := s.client.ListOncallMembers(ctx, s.org, team.ID)
	if err != nil {
		return enterpriseFail(err, "list the team's members")
	}
	view := map[string]interface{}{"id": team.ID, "name": team.Name, "timezone": team.Timezone, "description": team.Description, "members": members}
	if printed, err := output.PrintObject(view, outputFormat); printed || err != nil {
		return err
	}
	desc := ""
	if team.Description != nil {
		desc = *team.Description
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nTimezone:    %s\nDescription: %s\nMembers:     %s\n", team.ID, team.Name, team.Timezone, desc, sortedJoin(members))
	return nil
}

func runOncallTeamCreate(name, timezone, description string, members []string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	existing, err := s.client.FindOncallTeam(ctx, s.org, name)
	if err != nil {
		return enterpriseFail(err, "list on-call teams")
	}
	if existing != nil {
		return fail(errors.New("exists"), fmt.Sprintf("on-call team '%s' already exists with ID %s", name, existing.ID))
	}
	team, err := s.client.CreateOncallTeam(ctx, s.org, name, timezone, description, members)
	if err != nil {
		return oncallFail(err, fmt.Sprintf("create on-call team '%s'", name))
	}
	// Older servers ignore members on create, so the missing ones are added after.
	if err := syncTeamMembers(ctx, s.client, s.org, team.ID, members, false); err != nil {
		return oncallFail(err, fmt.Sprintf("add the members of on-call team '%s'", name))
	}
	output.PrintSuccess(fmt.Sprintf("On-call team '%s' created with ID %s", name, team.ID))
	return nil
}

func runOncallTeamUpdate(cmd *cobra.Command, ref, name, timezone, description string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	newName, tz, desc := team.Name, team.Timezone, ""
	if team.Description != nil {
		desc = *team.Description
	}
	if cmd.Flags().Changed("name") {
		newName = name
	}
	if cmd.Flags().Changed("timezone") {
		tz = timezone
	}
	if cmd.Flags().Changed("description") {
		desc = description
	}
	if err := s.client.UpdateOncallTeam(ctx, s.org, team.ID, newName, tz, desc); err != nil {
		return oncallFail(err, fmt.Sprintf("update on-call team '%s'", team.Name))
	}
	output.PrintSuccess(fmt.Sprintf("On-call team '%s' (ID %s) updated", newName, team.ID))
	return nil
}

// runOncallTeamApplyFile creates (create) or updates the team an OncallTeam CRD file declares, as the operator does
func runOncallTeamApplyFile(file, ref string, create bool) error {
	if file == "" {
		return errors.New("--crd needs -f")
	}
	docs, refs, err := readCRDsOf(file, "oncall-team")
	if err != nil {
		return err
	}
	if len(docs) != 1 {
		return fmt.Errorf("%s holds %d on-call teams; give one at a time, or use 'o2 apply'", file, len(docs))
	}
	var obj o2types.OpenObserveOncallTeam
	if err := decodeCRD(docs[0], &obj); err != nil {
		return err
	}
	spec := obj.Spec
	if err := requireName(docs[0], spec.Name); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if ref == "" {
		ref = spec.Name
	}
	var current *openobserve.OncallTeam
	if create {
		if current, err = s.client.FindOncallTeam(ctx, s.org, spec.Name); err != nil {
			return enterpriseFail(err, "list on-call teams")
		}
		if current != nil {
			return fail(errors.New("exists"), fmt.Sprintf("on-call team '%s' already exists with ID %s", spec.Name, current.ID))
		}
	} else if current, err = lookupOncallTeam(ctx, s, ref); err != nil {
		return err
	}
	id, err := writeOncallTeam(ctx, s.client, s.org, current, &spec, refs.in(obj.Namespace))
	if err != nil {
		return oncallFail(err, fmt.Sprintf("write on-call team '%s'", spec.Name))
	}
	verb := "updated"
	if create {
		verb = "created"
	}
	output.PrintSuccess(fmt.Sprintf("On-call team '%s' (ID %s) %s", spec.Name, id, verb))
	return nil
}

// writeOncallTeam creates the team when current is nil or updates it, then syncs members and replaces the parts the spec sets
func writeOncallTeam(ctx context.Context, client *openobserve.Client, org string, current *openobserve.OncallTeam, spec *o2types.OpenObserveOncallTeamSpec, refs *manifestRefs) (string, error) {
	email := refs.oncallEmail
	canonical, err := openobserve.OncallTeamSpecCanonical(spec, email)
	if err != nil {
		return "", err
	}
	members := make([]string, 0, len(canonical.Members))
	for _, m := range canonical.Members {
		members = append(members, m.Email)
	}
	if current != nil && len(members) == 0 {
		return current.ID, errors.New("the team would be left without members, and OpenObserve Enterprise deletes a team whose last member leaves; list at least one member")
	}
	var id string
	if current == nil {
		team, err := client.CreateOncallTeam(ctx, org, spec.Name, canonical.Timezone, spec.Description, members)
		if err != nil {
			return "", err
		}
		id = team.ID
	} else {
		id = current.ID
		desc := ""
		if current.Description != nil {
			desc = *current.Description
		}
		if current.Name != spec.Name || current.Timezone != canonical.Timezone || desc != spec.Description {
			if err := client.UpdateOncallTeam(ctx, org, id, spec.Name, canonical.Timezone, spec.Description); err != nil {
				return id, err
			}
		}
	}
	if err := syncTeamMembers(ctx, client, org, id, members, true); err != nil {
		return id, err
	}
	if spec.Schedule != nil {
		sched, err := openobserve.OncallScheduleFromSpec(spec.Schedule, email)
		if err != nil {
			return id, err
		}
		if err := client.SetOncallSchedule(ctx, org, id, sched); err != nil {
			return id, err
		}
	}
	if spec.EscalationPolicy != nil {
		policy, err := openobserve.OncallPolicyFromSpec(spec.EscalationPolicy, email)
		if err != nil {
			return id, err
		}
		if err := client.SetOncallPolicy(ctx, org, id, policy); err != nil {
			return id, err
		}
	}
	if spec.Channel != nil {
		if err := client.SetOncallChannel(ctx, org, id, openobserve.OncallChannelFromSpec(spec.Channel)); err != nil {
			return id, err
		}
	}
	return id, nil
}

// syncTeamMembers adds the members a team lacks and, with removeOthers, takes off the ones not listed; emails match ignoring case
func syncTeamMembers(ctx context.Context, client *openobserve.Client, org, teamID string, want []string, removeOthers bool) error {
	have, err := client.ListOncallMembers(ctx, org, teamID)
	if err != nil {
		return err
	}
	haveSet, wantSet := map[string]bool{}, map[string]bool{}
	for _, e := range have {
		haveSet[strings.ToLower(e)] = true
	}
	for _, e := range want {
		wantSet[strings.ToLower(e)] = true
		if !haveSet[strings.ToLower(e)] {
			if err := client.AddOncallMember(ctx, org, teamID, e); err != nil {
				return err
			}
		}
	}
	if !removeOthers {
		return nil
	}
	if len(want) == 0 && len(have) > 0 {
		return errors.New("the team would be left without members, and OpenObserve Enterprise deletes a team whose last member leaves; list at least one member")
	}
	for _, e := range have {
		if !wantSet[strings.ToLower(e)] {
			if err := client.RemoveOncallMember(ctx, org, teamID, e); err != nil {
				return err
			}
		}
	}
	return nil
}

// oncallEmail reads an emailFrom from the Secret documents of the files
func (r *manifestRefs) oncallEmail(field string, person o2types.OncallPerson) (string, error) {
	v, ok, err := r.secretIn(person.EmailFrom.Name, person.EmailFrom.Key)
	if err != nil {
		return "", fmt.Errorf("%s.emailFrom: %w", field, err)
	}
	if !ok {
		return "", fmt.Errorf("%s.emailFrom: Secret %s with key %s is not in the files", field, person.EmailFrom.Name, person.EmailFrom.Key)
	}
	return v, nil
}

// oncallFail reports a 400 or 409 as the server's message, so the line does not carry a whole response body
func oncallFail(err error, action string) error {
	if code, _ := openobserve.APIStatus(err); code == 400 || code == 409 {
		return fail(err, fmt.Sprintf("Failed to %s: OpenObserve refused it: %s", action, oneLine(openobserve.OncallMessage(err))))
	}
	return enterpriseFail(err, action)
}

func runOncallTeamDelete(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	if err := s.client.DeleteOncallTeam(ctx, s.org, team.ID); err != nil {
		return enterpriseFail(err, fmt.Sprintf("delete on-call team '%s'", team.Name))
	}
	output.PrintSuccess(fmt.Sprintf("On-call team '%s' (ID %s) deleted", team.Name, team.ID))
	return nil
}

func runOncallMemberList(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	members, err := s.client.ListOncallMembers(ctx, s.org, team.ID)
	if err != nil {
		return enterpriseFail(err, "list the team's members")
	}
	sort.Strings(members)
	if done, err := printList(members, len(members), "members"); done || err != nil {
		return err
	}
	for _, m := range members {
		fmt.Fprintln(output.Stdout, m)
	}
	return nil
}

func runOncallMemberChange(ref, email string, add, yes bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	if add {
		if err := s.client.AddOncallMember(ctx, s.org, team.ID, email); err != nil {
			return oncallFail(err, fmt.Sprintf("add a member to on-call team '%s'", team.Name))
		}
		output.PrintSuccess(fmt.Sprintf("Member added to on-call team '%s'", team.Name))
		return nil
	}
	members, err := s.client.ListOncallMembers(ctx, s.org, team.ID)
	if err != nil {
		return enterpriseFail(err, "list the team's members")
	}
	if len(members) == 1 && strings.EqualFold(members[0], email) {
		if err := requireYes(yes, fmt.Sprintf("this is the last member of on-call team '%s', and OpenObserve Enterprise deletes a team whose last member leaves", team.Name)); err != nil {
			return err
		}
	}
	if err := s.client.RemoveOncallMember(ctx, s.org, team.ID, email); err != nil {
		return oncallFail(err, fmt.Sprintf("remove a member from on-call team '%s'", team.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Member removed from on-call team '%s'", team.Name))
	return nil
}

func runOncallPartGet(part, ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	var v interface{}
	switch part {
	case "schedule":
		v, err = s.client.GetOncallSchedule(ctx, s.org, team.ID)
	case "policy":
		v, err = s.client.GetOncallPolicy(ctx, s.org, team.ID)
	default:
		v, err = s.client.GetOncallChannel(ctx, s.org, team.ID)
	}
	if err != nil {
		return enterpriseFail(err, fmt.Sprintf("read the %s of on-call team '%s'", part, team.Name))
	}
	if outputFormat == "table" || outputFormat == "wide" {
		text, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(output.Stdout, string(text))
		return err
	}
	_, err = printAPIObject(v)
	return err
}

func runOncallPartSet(part, ref, file string) error {
	body, raw, err := readRawObject(file)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	team, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	switch part {
	case "schedule":
		var sched openobserve.OncallSchedule
		if err = json.Unmarshal(raw, &sched); err == nil {
			err = s.client.SetOncallSchedule(ctx, s.org, team.ID, &sched)
		}
	case "policy":
		var policy openobserve.OncallPolicy
		if err = json.Unmarshal(raw, &policy); err == nil {
			if _, ok := body["l0"]; !ok {
				policy.L0 = openobserve.OncallL0Defaults()
			}
			err = s.client.SetOncallPolicy(ctx, s.org, team.ID, &policy)
		}
	default:
		var ch openobserve.OncallChannel
		if err = json.Unmarshal(raw, &ch); err == nil {
			err = s.client.SetOncallChannel(ctx, s.org, team.ID, &ch)
		}
	}
	if err != nil {
		return oncallFail(err, fmt.Sprintf("set the %s of on-call team '%s'", part, team.Name))
	}
	output.PrintSuccess(fmt.Sprintf("The %s of on-call team '%s' replaced", part, team.Name))
	return nil
}

func runOwnershipList(teamRef string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListOncallOwnershipRules(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list ownership rules")
	}
	teams, err := s.client.ListOncallTeams(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list on-call teams")
	}
	names := map[string]string{}
	for _, t := range teams {
		names[t.ID] = t.Name
	}
	if teamRef != "" {
		team, err := lookupOncallTeam(ctx, s, teamRef)
		if err != nil {
			return err
		}
		var mine []openobserve.OncallOwnershipRule
		for _, r := range list {
			if r.TeamID == team.ID {
				mine = append(mine, r)
			}
		}
		list = mine
	}
	if done, err := printList(list, len(list), "ownership rules"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tTEAM\tDIMENSIONS")
	for _, r := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\n", r.ID, orDefaultString(names[r.TeamID], r.TeamID), dimensionsText(r.Dimensions))
	}
	return nil
}

func runOwnershipWrite(id, teamRef string, dims []string) error {
	dimensions, err := parseDimensions(dims)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	rule := &openobserve.OncallOwnershipRule{ID: id, Dimensions: dimensions}
	if id != "" {
		list, err := s.client.ListOncallOwnershipRules(ctx, s.org)
		if err != nil {
			return enterpriseFail(err, "list ownership rules")
		}
		var current *openobserve.OncallOwnershipRule
		for i := range list {
			if list[i].ID == id {
				current = &list[i]
			}
		}
		if current == nil {
			return fail(errors.New("not found"), fmt.Sprintf("ownership rule '%s' not found", id))
		}
		rule.TeamID = current.TeamID
		if len(dimensions) == 0 {
			rule.Dimensions = current.Dimensions
		}
	}
	if teamRef != "" {
		team, err := lookupOncallTeam(ctx, s, teamRef)
		if err != nil {
			return err
		}
		rule.TeamID = team.ID
	}
	if id == "" {
		newID, err := s.client.CreateOncallOwnershipRule(ctx, s.org, rule)
		if err != nil {
			return oncallFail(err, "create the ownership rule")
		}
		output.PrintSuccess(fmt.Sprintf("Ownership rule %s created for %s", newID, dimensionsText(rule.Dimensions)))
		return nil
	}
	if err := s.client.UpdateOncallOwnershipRule(ctx, s.org, rule); err != nil {
		return oncallFail(err, fmt.Sprintf("update ownership rule '%s'", id))
	}
	output.PrintSuccess(fmt.Sprintf("Ownership rule %s updated", id))
	return nil
}

func runOwnershipDelete(id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListOncallOwnershipRules(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list ownership rules")
	}
	found := false
	for _, r := range list {
		found = found || r.ID == id
	}
	if !found {
		return fail(errors.New("not found"), fmt.Sprintf("ownership rule '%s' not found", id))
	}
	if err := s.client.DeleteOncallOwnershipRule(ctx, s.org, id); err != nil {
		return enterpriseFail(err, fmt.Sprintf("delete ownership rule '%s'", id))
	}
	output.PrintSuccess(fmt.Sprintf("Ownership rule %s deleted", id))
	return nil
}

// parseDimensions reads KEY=VALUE pairs
func parseDimensions(pairs []string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || strings.TrimSpace(k) == "" || v == "" {
			return nil, fmt.Errorf("--dimension %q is not KEY=VALUE", p)
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

func dimensionsText(d map[string]string) string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+d[k])
	}
	return strings.Join(parts, ",")
}

// lookupOncallTeam finds a team by ID or name from the list, which also checks the server has on-call
func lookupOncallTeam(ctx context.Context, s *session, ref string) (*openobserve.OncallTeam, error) {
	list, err := s.client.ListOncallTeams(ctx, s.org)
	if err != nil {
		return nil, enterpriseFail(err, "list on-call teams")
	}
	for i := range list {
		if list[i].ID == ref || list[i].Name == ref {
			return &list[i], nil
		}
	}
	return nil, fail(errors.New("not found"), fmt.Sprintf("on-call team '%s' not found", ref))
}

// oncallTeam exports one team with its members, schedule, policy and channel
func (e *exporter) oncallTeam(t openobserve.OncallTeam) (exportedObject, error) {
	members, err := e.client.ListOncallMembers(e.ctx, e.org, t.ID)
	if err != nil {
		return exportedObject{}, err
	}
	sched, err := e.client.GetOncallSchedule(e.ctx, e.org, t.ID)
	if err != nil {
		return exportedObject{}, err
	}
	policy, err := e.client.GetOncallPolicy(e.ctx, e.org, t.ID)
	if err != nil {
		return exportedObject{}, err
	}
	channel, err := e.client.GetOncallChannel(e.ctx, e.org, t.ID)
	if err != nil {
		return exportedObject{}, err
	}
	spec, notes := openobserve.OncallTeamSpecFromServer(t, members, sched, policy, channel)
	spec.ConfigRef = e.configRef()
	return exportedObject{kind: kindOf("oncall-team"), name: t.Name, key: t.Name, spec: spec, notes: notes}, nil
}

// oncallTeams exports the organization's teams, or the one named or numbered only
func (e *exporter) oncallTeams(only string) ([]exportedObject, error) {
	list, err := e.client.ListOncallTeams(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("on-call teams", err)
	}
	var out []exportedObject
	for _, t := range list {
		if (only != "" && t.ID != only && t.Name != only) || !e.keep(t.Name) {
			continue
		}
		obj, err := e.oncallTeam(t)
		if err != nil {
			return nil, fmt.Errorf("reading on-call team '%s': %w", t.Name, err)
		}
		out = append(out, obj)
	}
	return out, nil
}

// oncallOwnershipRules exports every rule; --name-prefix filters by the team's name, and teamRef names an exported team
func (e *exporter) oncallOwnershipRules() ([]exportedObject, error) {
	rules, err := e.client.ListOncallOwnershipRules(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("on-call ownership rules", err)
	}
	teams, err := e.client.ListOncallTeams(e.ctx, e.org)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	for _, t := range teams {
		names[t.ID] = t.Name
	}
	var out []exportedObject
	for _, r := range rules {
		team := names[r.TeamID]
		if !e.keep(team) {
			continue
		}
		ref := ""
		if team != "" && e.exporting("oncall-team") {
			ref = e.resourceName("oncall-team", team)
		}
		spec := openobserve.OncallOwnershipRuleSpecFromServer(r, ref)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("oncall-ownership-rule"), name: orDefaultString(team, r.TeamID) + "-" + dimensionsText(r.Dimensions), spec: spec})
	}
	return out, nil
}

func (p *planner) planOncallTeam(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveOncallTeam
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
	refs := p.refs
	if refs == nil {
		refs = &manifestRefs{}
	}
	want, err := openobserve.OncallTeamSpecCanonical(&spec, refs.oncallEmail)
	if err != nil {
		return nil, err
	}
	plan := &objectPlan{label: "oncall-team/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		_, err := writeOncallTeam(ctx, p.client, org, nil, &spec, refs)
		return err
	}}
	current, err := p.client.FindOncallTeam(p.ctx, org, spec.Name)
	if err != nil || current == nil {
		return plan, err
	}
	plan.exists = true
	plan.label += " (" + current.ID + ")"
	e := &exporter{ctx: p.ctx, client: p.client, org: org}
	stored, err := e.oncallTeam(*current)
	if err != nil {
		return nil, err
	}
	plan.diffs, err = compareSpecs(want, stored.spec, compareRules{keepUnset: map[string]bool{"schedule": true, "escalationPolicy": true, "channel": true}})
	plan.update = func(ctx context.Context) error {
		_, err := writeOncallTeam(ctx, p.client, org, current, &spec, refs)
		return err
	}
	return plan, err
}

// teamRefID resolves a rule's teamRef through the OncallTeam document of the files to the server's team ID, or returns teamId
func (p *planner) teamRefID(org string, spec *o2types.OpenObserveOncallOwnershipRuleSpec) (string, string, error) {
	if spec.TeamRef == "" {
		if spec.TeamID == "" {
			return "", "", errors.New("give teamRef or teamId")
		}
		return spec.TeamID, spec.TeamID, nil
	}
	var team o2types.OpenObserveOncallTeam
	ok, err := p.refs.namedDoc("oncall-team", spec.TeamRef, &team)
	if err != nil {
		return "", "", err
	}
	if !ok {
		return "", "", fmt.Errorf("teamRef %q names no OncallTeam resource in the files; give the teamId instead", spec.TeamRef)
	}
	got, err := p.client.FindOncallTeam(p.ctx, org, team.Spec.Name)
	if err != nil {
		return "", "", err
	}
	if got == nil {
		return "", "", fmt.Errorf("teamRef %q: on-call team '%s' is not on the server yet", spec.TeamRef, team.Spec.Name)
	}
	return got.ID, team.Spec.Name, nil
}

func (p *planner) planOncallOwnershipRule(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveOncallOwnershipRule
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if len(spec.Dimensions) == 0 {
		return nil, errors.New("the oncall-ownership-rule has no dimensions")
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	teamID, teamName, err := p.teamRefID(org, &spec)
	if err != nil {
		return nil, err
	}
	rule := &openobserve.OncallOwnershipRule{TeamID: teamID, Dimensions: spec.Dimensions}
	plan := &objectPlan{label: fmt.Sprintf("oncall-ownership-rule/%s/%s", teamName, dimensionsText(spec.Dimensions)), prefix: "spec",
		create: func(ctx context.Context) error {
			_, err := p.client.CreateOncallOwnershipRule(ctx, org, rule)
			return err
		}}
	list, err := p.client.ListOncallOwnershipRules(p.ctx, org)
	if err != nil {
		return nil, err
	}
	// A rule has no name; like the operator, the dimensions it claims identify it.
	for i := range list {
		if !reflect.DeepEqual(list[i].Dimensions, spec.Dimensions) {
			continue
		}
		current := list[i]
		plan.exists = true
		plan.label += " (" + current.ID + ")"
		if current.TeamID != teamID {
			plan.diffs = []fieldDiff{{path: []string{"team"}, server: current.TeamID, file: teamID}}
		}
		plan.update = func(ctx context.Context) error {
			return p.client.UpdateOncallOwnershipRule(ctx, org, &openobserve.OncallOwnershipRule{ID: current.ID, TeamID: teamID, Dimensions: spec.Dimensions})
		}
		break
	}
	return plan, nil
}
