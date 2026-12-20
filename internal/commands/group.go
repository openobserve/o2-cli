package commands

import (
	"context"
	"errors"
	"fmt"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newGroupCmd)

// groupFlags are the member and role changes of group create and update
type groupFlags struct {
	users, removeUsers, roles, removeRoles []string
	yes                                    bool
}

func newGroupCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "group",
		Aliases: []string{"groups"},
		Short:   "Manage user groups and the custom roles they share (Enterprise with OpenFGA)",
		Long:    longGroup,
	}
	cmd.AddCommand(newGroupListCmd(), newGroupGetCmd(), newGroupCreateCmd(), newGroupUpdateCmd(), newGroupDeleteCmd())
	return cmd
}

func newGroupListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List user groups",
		Example: "  o2 group list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runGroupList() },
	}
}

func newGroupGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Show a group's members and roles",
		Long: `Show a group's members and custom roles. With -o crd it is printed as the
OpenObserveGroup CRD the operator applies.`,
		Example: `  o2 group get sre
  o2 group get sre -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runGroupGet(args[0]) },
	}
}

func newGroupCreateCmd() *cobra.Command {
	f := &groupFlags{}
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a group, optionally with members and roles",
		Long: `Create a group. It is created empty and --user and --role are added
afterwards, because OpenObserve lists a group only when it is created without
users. A name that already exists is refused.`,
		Example: "  o2 group create sre --user jane@example.com --role readers --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runGroupCreate(args[0], f) },
	}
	cmd.Flags().StringSliceVar(&f.users, "user", nil, "member email, repeatable")
	cmd.Flags().StringSliceVar(&f.roles, "role", nil, "custom role the members share, repeatable")
	addYesFlag(cmd, &f.yes, "creating the group")
	return cmd
}

func newGroupUpdateCmd() *cobra.Command {
	f := &groupFlags{}
	cmd := &cobra.Command{
		Use:   "update <name>",
		Short: "Add or remove a group's members and roles",
		Long: `Change a group's members and roles. The group is read first and only the
difference is sent.`,
		Example: "  o2 group update sre --add-user bob@example.com --remove-role readers --add-role writers --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runGroupUpdate(args[0], f) },
	}
	cmd.Flags().StringSliceVar(&f.users, "add-user", nil, "add this member email, repeatable")
	cmd.Flags().StringSliceVar(&f.removeUsers, "remove-user", nil, "remove this member email, repeatable")
	cmd.Flags().StringSliceVar(&f.roles, "add-role", nil, "grant this custom role to the members, repeatable")
	cmd.Flags().StringSliceVar(&f.removeRoles, "remove-role", nil, "take this custom role from the group, repeatable")
	addYesFlag(cmd, &f.yes, "updating the group")
	return cmd
}

func newGroupDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <name>",
		Short:   "Delete a group; its members lose the roles it gave them",
		Example: "  o2 group delete sre --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runGroupDelete(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "deleting the group")
	return cmd
}

func runGroupList() error {
	return identityRun(func(ctx context.Context, s *session) error {
		groups, err := s.client.ListFGAGroups(ctx, s.org)
		if err != nil {
			return enterpriseFail(err, "list groups")
		}
		return printNames(groups, "groups", "GROUP")
	})
}

// lookupGroup reads a group or fails with a one-line not-found message
func lookupGroup(ctx context.Context, s *session, name string) (*openobserve.FGAGroup, error) {
	g, err := s.client.GetFGAGroup(ctx, s.org, name)
	if err != nil {
		return nil, enterpriseFail(err, fmt.Sprintf("read group '%s'", name))
	}
	if g == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("group '%s' not found", name))
	}
	return g, nil
}

func runGroupGet(name string) error {
	if err := checkFGAName("group", name); err != nil {
		return err
	}
	if outputFormat == "crd" {
		return runIdentityGetCRD("group", name)
	}
	return identityRun(func(ctx context.Context, s *session) error {
		g, err := lookupGroup(ctx, s, name)
		if err != nil {
			return err
		}
		view := openobserve.FGAGroup{Name: g.Name, Users: nonNil(g.Users), Roles: nonNil(g.Roles)}
		if printed, err := printAPIObject(view); printed || err != nil {
			return err
		}
		fmt.Fprintf(output.Stdout, "Group: %s\nUsers: %s\nRoles: %s\n", g.Name, sortedJoin(g.Users), sortedJoin(g.Roles))
		return nil
	})
}

func runGroupCreate(name string, f *groupFlags) error {
	if err := checkFGAName("group", name); err != nil {
		return err
	}
	if err := requireYes(f.yes, fmt.Sprintf("creating group '%s' grants its roles to its members", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		existing, err := s.client.GetFGAGroup(ctx, s.org, name)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create group '%s'", name))
		}
		if existing != nil {
			return fmt.Errorf("group '%s' already exists; change it with o2 group update", name)
		}
		if err := s.client.CreateFGAGroup(ctx, s.org, name); err != nil {
			return enterpriseFail(err, fmt.Sprintf("create group '%s'", name))
		}
		u := openobserve.FGAGroupUpdate{AddUsers: addedMissing(nil, lowerAll(f.users)), AddRoles: addedMissing(nil, f.roles)}
		if !u.Empty() {
			if err := s.client.UpdateFGAGroup(ctx, s.org, name, u); err != nil {
				return enterpriseFail(err, fmt.Sprintf("add the members and roles of group '%s' (the group was created)", name))
			}
		}
		output.PrintSuccess(fmt.Sprintf("Group '%s' created with %s and %s", name, plural(len(u.AddUsers), "user"), plural(len(u.AddRoles), "role")))
		return nil
	})
}

func runGroupUpdate(name string, f *groupFlags) error {
	if err := checkFGAName("group", name); err != nil {
		return err
	}
	if len(f.users)+len(f.removeUsers)+len(f.roles)+len(f.removeRoles) == 0 {
		return errors.New("nothing to change; pass --add-user, --remove-user, --add-role or --remove-role")
	}
	if err := requireYes(f.yes, fmt.Sprintf("updating group '%s' changes what its members may do", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		g, err := lookupGroup(ctx, s, name)
		if err != nil {
			return err
		}
		users := lowerAll(g.Users)
		u := openobserve.FGAGroupUpdate{
			AddUsers: addedMissing(users, lowerAll(f.users)), RemoveUsers: removedPresent(users, lowerAll(f.removeUsers)),
			AddRoles: addedMissing(g.Roles, f.roles), RemoveRoles: removedPresent(g.Roles, f.removeRoles),
		}
		if u.Empty() {
			output.PrintInfo(fmt.Sprintf("Group '%s' already matches; nothing was sent", name))
			return nil
		}
		if err := s.client.UpdateFGAGroup(ctx, s.org, name, u); err != nil {
			return enterpriseFail(err, fmt.Sprintf("update group '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Group '%s' updated: +%d -%d users, +%d -%d roles", name, len(u.AddUsers), len(u.RemoveUsers), len(u.AddRoles), len(u.RemoveRoles)))
		return nil
	})
}

func runGroupDelete(name string, yes bool) error {
	if err := checkFGAName("group", name); err != nil {
		return err
	}
	if err := requireYes(yes, fmt.Sprintf("deleting group '%s' takes its roles from its members", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if _, err := lookupGroup(ctx, s, name); err != nil {
			return err
		}
		if err := s.client.DeleteFGAGroup(ctx, s.org, name); err != nil {
			return enterpriseFail(err, fmt.Sprintf("delete group '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Group '%s' deleted", name))
		return nil
	})
}
