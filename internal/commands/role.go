package commands

import (
	"context"
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newRoleCmd)

var _ = registerCommand("", newResourcesCmd)

// roleFlags are the grant and member changes of role create and update
type roleFlags struct {
	permissions, removePermissions []string
	users, removeUsers             []string
	yes                            bool
}

// roleView is a role with its grants and directly assigned users
type roleView struct {
	Name        string                      `json:"name"`
	Permissions []openobserve.FGAPermission `json:"permissions"`
	Users       []string                    `json:"users"`
}

func newRoleCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "role",
		Aliases: []string{"roles"},
		Short:   "Manage custom roles and their permissions (Enterprise with OpenFGA)",
		Long:    longRole,
	}
	cmd.AddCommand(newRoleListCmd(), newRoleGetCmd(), newRoleCreateCmd(), newRoleUpdateCmd(), newRoleDeleteCmd(), newRolePermissionsCmd(), newRoleUsersCmd())
	return cmd
}

func newRoleListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List custom roles",
		Example: "  o2 role list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runRoleList() },
	}
}

func newRoleGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name>",
		Short: "Show a custom role with its permissions and users",
		Long: `Show a custom role with its permissions and directly assigned users. With
-o crd it is printed as the OpenObserveRole CRD the operator applies.`,
		Example: `  o2 role get readers
  o2 role get readers -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runRoleGet(args[0]) },
	}
}

func newRoleCreateCmd() *cobra.Command {
	f := &roleFlags{}
	cmd := &cobra.Command{
		Use:   "create <name>",
		Short: "Create a custom role, optionally with permissions and users",
		Long: `Create a custom role. --permission grants OBJECT=PERMISSION and --user assigns
the role to a user by email; both are repeatable. A name that already exists is
refused.`,
		Example: "  o2 role create readers --permission stream=AllowList --permission stream:app_logs=AllowGet --user jane@example.com --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runRoleCreate(args[0], f) },
	}
	cmd.Flags().StringSliceVar(&f.permissions, "permission", nil, "grant OBJECT=PERMISSION, repeatable")
	cmd.Flags().StringSliceVar(&f.users, "user", nil, "assign the role to this user's email, repeatable")
	addYesFlag(cmd, &f.yes, "creating the role")
	return cmd
}

func newRoleUpdateCmd() *cobra.Command {
	f := &roleFlags{}
	cmd := &cobra.Command{
		Use:   "update <name>",
		Short: "Add or remove a role's permissions and users",
		Long: `Change a role's permissions and users. The role is read first and only the
difference is sent: a permission or user it already has is not added again, and
one it lacks is not removed.`,
		Example: `  o2 role update readers --add-permission dashboard=AllowGet --remove-permission stream:app_logs=AllowGet --yes
  o2 role update readers --add-user bob@example.com --remove-user jane@example.com --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runRoleUpdate(args[0], f) },
	}
	cmd.Flags().StringSliceVar(&f.permissions, "add-permission", nil, "grant OBJECT=PERMISSION, repeatable")
	cmd.Flags().StringSliceVar(&f.removePermissions, "remove-permission", nil, "revoke OBJECT=PERMISSION, repeatable")
	cmd.Flags().StringSliceVar(&f.users, "add-user", nil, "assign the role to this email, repeatable")
	cmd.Flags().StringSliceVar(&f.removeUsers, "remove-user", nil, "take the role from this email, repeatable")
	addYesFlag(cmd, &f.yes, "updating the role")
	return cmd
}

func newRoleDeleteCmd() *cobra.Command {
	var yes bool
	cmd := &cobra.Command{
		Use:     "delete <name>",
		Short:   "Delete a custom role; its users and groups lose its permissions",
		Example: "  o2 role delete readers --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runRoleDelete(args[0], yes) },
	}
	addYesFlag(cmd, &yes, "deleting the role")
	return cmd
}

func newRolePermissionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "permissions <name>",
		Short:   "List the permissions a custom role grants",
		Example: "  o2 role permissions readers -o json",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runRolePermissions(args[0]) },
	}
}

func newRoleUsersCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "users <name>",
		Short:   "List the users a custom role is assigned to directly",
		Example: "  o2 role users readers",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runRoleUsers(args[0]) },
	}
}

func newResourcesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "resources",
		Short: "List the resource types custom role permissions name (Enterprise)",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the resource types a permission's OBJECT can name",
		Long: `List the resource types a custom role's permission can name, such as stream or
dashboard. A type with entities also takes one object, written type:name.`,
		Example: "  o2 resources list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runResourcesList() },
	})
	return cmd
}

func runRoleList() error {
	return identityRun(func(ctx context.Context, s *session) error {
		roles, err := s.client.ListFGARoles(ctx, s.org)
		if err != nil {
			return enterpriseFail(err, "list roles")
		}
		return printNames(roles, "roles", "ROLE")
	})
}

// printNames prints a list of names as JSON, YAML or one per line under a header
func printNames(names []string, what, header string) error {
	if done, err := printList(names, len(names), what); done || err != nil {
		return err
	}
	fmt.Fprintln(output.Stdout, header)
	for _, n := range names {
		fmt.Fprintln(output.Stdout, n)
	}
	return nil
}

// requireRole fails with a one-line message when the role does not exist
func requireRole(ctx context.Context, s *session, name string) error {
	exists, err := s.client.FGARoleExists(ctx, s.org, name)
	if err != nil {
		return enterpriseFail(err, fmt.Sprintf("read role '%s'", name))
	}
	if !exists {
		return fail(errors.New("not found"), fmt.Sprintf("role '%s' not found", name))
	}
	return nil
}

func runRoleGet(name string) error {
	if err := checkFGAName("role", name); err != nil {
		return err
	}
	if outputFormat == "crd" {
		return runIdentityGetCRD("role", name)
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := requireRole(ctx, s, name); err != nil {
			return err
		}
		perms, err := s.client.FGARolePermissions(ctx, s.org, name)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("read the permissions of role '%s'", name))
		}
		users, err := s.client.FGARoleUsers(ctx, s.org, name)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("read the users of role '%s'", name))
		}
		v := roleView{Name: name, Permissions: nonNilPerms(perms), Users: nonNil(users)}
		if printed, err := printAPIObject(v); printed || err != nil {
			return err
		}
		fmt.Fprintf(output.Stdout, "Role:        %s\nUsers:       %s\nPermissions: %d\n", name, sortedJoin(users), len(perms))
		for _, p := range perms {
			fmt.Fprintf(output.Stdout, "  %s=%s\n", p.Object, p.Permission)
		}
		return nil
	})
}

func runRoleCreate(name string, f *roleFlags) error {
	if err := checkFGAName("role", name); err != nil {
		return err
	}
	if _, err := parsePermissions(f.permissions, "org"); err != nil {
		return err
	}
	if err := requireYes(f.yes, fmt.Sprintf("creating role '%s' grants permissions in the organization", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		perms, _ := parsePermissions(f.permissions, s.org)
		exists, err := s.client.FGARoleExists(ctx, s.org, name)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create role '%s'", name))
		}
		if exists {
			return fmt.Errorf("role '%s' already exists; change it with o2 role update", name)
		}
		if err := s.client.CreateFGARole(ctx, s.org, name); err != nil {
			return enterpriseFail(err, fmt.Sprintf("create role '%s'", name))
		}
		u := openobserve.FGARoleUpdate{Add: perms, AddUsers: addedMissing(nil, lowerAll(f.users))}
		if !u.Empty() {
			if err := s.client.UpdateFGARole(ctx, s.org, name, u); err != nil {
				return enterpriseFail(err, fmt.Sprintf("grant the permissions of role '%s' (the role was created)", name))
			}
		}
		output.PrintSuccess(fmt.Sprintf("Role '%s' created with %s and %s", name, plural(len(perms), "permission"), plural(len(f.users), "user")))
		return nil
	})
}

func runRoleUpdate(name string, f *roleFlags) error {
	if err := checkFGAName("role", name); err != nil {
		return err
	}
	if len(f.permissions)+len(f.removePermissions)+len(f.users)+len(f.removeUsers) == 0 {
		return errors.New("nothing to change; pass --add-permission, --remove-permission, --add-user or --remove-user")
	}
	if _, err := parsePermissions(append(append([]string{}, f.permissions...), f.removePermissions...), "org"); err != nil {
		return err
	}
	if err := requireYes(f.yes, fmt.Sprintf("updating role '%s' changes who may do what in the organization", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := requireRole(ctx, s, name); err != nil {
			return err
		}
		u, err := roleDelta(ctx, s, name, f)
		if err != nil {
			return err
		}
		if u.Empty() {
			output.PrintInfo(fmt.Sprintf("Role '%s' already matches; nothing was sent", name))
			return nil
		}
		if err := s.client.UpdateFGARole(ctx, s.org, name, u); err != nil {
			return enterpriseFail(err, fmt.Sprintf("update role '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Role '%s' updated: +%d -%d permissions, +%d -%d users", name, len(u.Add), len(u.Remove), len(u.AddUsers), len(u.RemoveUsers)))
		return nil
	})
}

// roleDelta reads the role and keeps only the changes it does not already have
func roleDelta(ctx context.Context, s *session, name string, f *roleFlags) (openobserve.FGARoleUpdate, error) {
	var u openobserve.FGARoleUpdate
	add, _ := parsePermissions(f.permissions, s.org)
	remove, _ := parsePermissions(f.removePermissions, s.org)
	if len(add)+len(remove) > 0 {
		current, err := s.client.FGARolePermissions(ctx, s.org, name)
		if err != nil {
			return u, enterpriseFail(err, fmt.Sprintf("read the permissions of role '%s'", name))
		}
		held := map[openobserve.FGAPermission]bool{}
		for _, p := range current {
			held[p] = true
		}
		for _, p := range add {
			if !held[p] {
				u.Add, held[p] = append(u.Add, p), true
			}
		}
		for _, p := range remove {
			if held[p] {
				u.Remove, held[p] = append(u.Remove, p), false
			}
		}
	}
	if len(f.users)+len(f.removeUsers) > 0 {
		users, err := s.client.FGARoleUsers(ctx, s.org, name)
		if err != nil {
			return u, enterpriseFail(err, fmt.Sprintf("read the users of role '%s'", name))
		}
		have := lowerAll(users)
		u.AddUsers, u.RemoveUsers = addedMissing(have, lowerAll(f.users)), removedPresent(have, lowerAll(f.removeUsers))
	}
	return u, nil
}

func runRoleDelete(name string, yes bool) error {
	if err := checkFGAName("role", name); err != nil {
		return err
	}
	if err := requireYes(yes, fmt.Sprintf("deleting role '%s' takes its permissions from its users and groups", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := requireRole(ctx, s, name); err != nil {
			return err
		}
		if err := s.client.DeleteFGARole(ctx, s.org, name); err != nil {
			return enterpriseFail(err, fmt.Sprintf("delete role '%s'", name))
		}
		output.PrintSuccess(fmt.Sprintf("Role '%s' deleted", name))
		return nil
	})
}

func runRolePermissions(name string) error {
	if err := checkFGAName("role", name); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := requireRole(ctx, s, name); err != nil {
			return err
		}
		perms, err := s.client.FGARolePermissions(ctx, s.org, name)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("read the permissions of role '%s'", name))
		}
		if done, err := printList(perms, len(perms), "permissions"); done || err != nil {
			return err
		}
		w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
		defer w.Flush()
		fmt.Fprintln(w, "OBJECT\tPERMISSION")
		for _, p := range perms {
			fmt.Fprintf(w, "%s\t%s\n", p.Object, p.Permission)
		}
		return nil
	})
}

func runRoleUsers(name string) error {
	if err := checkFGAName("role", name); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := requireRole(ctx, s, name); err != nil {
			return err
		}
		users, err := s.client.FGARoleUsers(ctx, s.org, name)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("read the users of role '%s'", name))
		}
		return printNames(users, "users with role "+name, "USER")
	})
}

func runResourcesList() error {
	return identityRun(func(ctx context.Context, s *session) error {
		list, err := s.client.FGAResources(ctx, s.org)
		if err != nil {
			return enterpriseFail(err, "list resources")
		}
		if done, err := printList(list, len(list), "resources"); done || err != nil {
			return err
		}
		w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
		defer w.Flush()
		fmt.Fprintln(w, "KEY\tNAME\tPARENT\tENTITIES")
		for _, r := range list {
			fmt.Fprintf(w, "%s\t%s\t%s\t%t\n", r.Key, r.DisplayName, r.Parent, r.HasEntities)
		}
		return nil
	})
}

func nonNilPerms(in []openobserve.FGAPermission) []openobserve.FGAPermission {
	if in == nil {
		return []openobserve.FGAPermission{}
	}
	return in
}

func nonNil(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
