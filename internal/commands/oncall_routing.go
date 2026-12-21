package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/cobra"
)

var _ = registerCommand("oncall", newOncallRoutingCmd)

func newOncallRoutingCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "routing",
		Short: "Show and set the organization's default on-call team (Enterprise)",
		Long:  longOncallRouting,
	}
	cmd.AddCommand(newOncallRoutingGetCmd(), newOncallRoutingSetCmd())
	return cmd
}

func newOncallRoutingGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get",
		Short:   "Show the default on-call team",
		Example: "  o2 oncall routing get -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runOncallRoutingGet() },
	}
}

func newOncallRoutingSetCmd() *cobra.Command {
	var team, teamID string
	var clear, yes bool
	cmd := &cobra.Command{
		Use:   "set",
		Short: "Make a team the default for incidents no ownership rule claims, or clear it",
		Example: `  o2 oncall routing set --team payments --yes
  o2 oncall routing set --team-id 3NjlKwU3F7fgMUL9IVsNGGjmdxB --yes
  o2 oncall routing set --clear --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runOncallRoutingSet(team, teamID, clear, yes) },
	}
	cmd.Flags().StringVar(&team, "team", "", "name of the team")
	cmd.Flags().StringVar(&teamID, "team-id", "", "ID of the team")
	cmd.Flags().BoolVar(&clear, "clear", false, "leave the organization without a default team")
	addYesFlag(cmd, &yes, "changing where unclaimed incidents of the whole organization go")
	return cmd
}

func runOncallRoutingGet() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	cfg, err := s.client.GetOncallRoutingConfig(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "read the on-call routing config")
	}
	if printed, err := printAPIObject(cfg); printed || err != nil {
		return err
	}
	if cfg.DefaultTeamID == nil || *cfg.DefaultTeamID == "" {
		fmt.Fprintln(output.Stdout, "Default team: none")
		return nil
	}
	name := "-"
	if cfg.DefaultTeamName != nil {
		name = *cfg.DefaultTeamName
	}
	fmt.Fprintf(output.Stdout, "Default team: %s (ID %s)\n", name, *cfg.DefaultTeamID)
	return nil
}

func runOncallRoutingSet(team, teamID string, clear, yes bool) error {
	given := 0
	for _, set := range []bool{team != "", teamID != "", clear} {
		if set {
			given++
		}
	}
	if given != 1 {
		return errors.New("give exactly one of --team, --team-id and --clear")
	}
	if err := requireYes(yes, "the default team receives every incident of the organization that no ownership rule claims"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	if clear {
		if err := s.client.SetOncallRoutingConfig(ctx, s.org, nil); err != nil {
			return oncallFail(err, "clear the default on-call team")
		}
		output.PrintSuccess("The organization has no default on-call team")
		return nil
	}
	ref := teamID
	if ref == "" {
		ref = team
	}
	found, err := lookupOncallTeam(ctx, s, ref)
	if err != nil {
		return err
	}
	if err := s.client.SetOncallRoutingConfig(ctx, s.org, &found.ID); err != nil {
		return oncallFail(err, "set the default on-call team")
	}
	output.PrintSuccess(fmt.Sprintf("Default on-call team: %s (ID %s)", found.Name, found.ID))
	return nil
}
