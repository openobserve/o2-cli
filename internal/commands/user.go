package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newUserCmd)

// userFlags are the profile fields create and update set
type userFlags struct {
	email, firstName, lastName, role string
	customRoles                      []string
	clearCustomRoles, yes, self      bool
	password                         *passwordFlags
}

// userView is a user as the CLI shows it: never a token
type userView struct {
	Email       string                       `json:"email"`
	FirstName   string                       `json:"first_name"`
	LastName    string                       `json:"last_name"`
	Role        string                       `json:"role"`
	IsExternal  bool                         `json:"is_external"`
	IsSystem    bool                         `json:"is_system,omitempty"`
	CreatedAt   int64                        `json:"created_at"`
	Orgs        []openobserve.OrgUserOrgRole `json:"orgs,omitempty"`
	CustomRoles []string                     `json:"custom_roles,omitempty"`
}

func newUserCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "user",
		Aliases: []string{"users"},
		Short:   "Manage the organization's users and their roles",
		Long:    longUser,
	}
	cmd.AddCommand(newUserListCmd(), newUserGetCmd(), newUserCreateCmd(), newUserUpdateCmd(), newUserDeleteCmd(), newUserAddToOrgCmd(), newUserRolesCmd())
	return cmd
}

func newUserListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List the organization's users, without tokens",
		Example: "  o2 user list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runUserList() },
	}
}

func newUserGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <email>",
		Short: "Show a user, without a token",
		Long: `Show a user, given by email (case is ignored). On Enterprise and Cloud the
user's custom roles are shown too.`,
		Example: "  o2 user get jane@example.com -o json",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runUserGet(args[0]) },
	}
}

func newUserCreateCmd() *cobra.Command {
	f := &userFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a user with a password read from a file or stdin",
		Long: `Create a user in the organization. The password comes from --password-file or
--password-stdin. --role must be a built-in role the server offers ('o2 user
roles'); --custom-role needs Enterprise or Cloud. An email that already has an
account elsewhere is refused; add it with 'o2 user add-to-org'.`,
		Example: `  o2 user create --email jane@example.com --role admin --password-file ./jane.pw --yes
  printf '%s' "$PW" | o2 user create --email ci@example.com --role editor --custom-role readers --password-stdin --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runUserCreate(cmd, f) },
	}
	cmd.Flags().StringVar(&f.email, "email", "", "the user's email, used to sign in (required)")
	addUserProfileFlags(cmd, f)
	f.password = addPasswordFlags(cmd, "the password")
	addYesFlag(cmd, &f.yes, "creating the user")
	_ = cmd.MarkFlagRequired("email")
	_ = cmd.MarkFlagRequired("role")
	return cmd
}

func newUserUpdateCmd() *cobra.Command {
	f := &userFlags{}
	cmd := &cobra.Command{
		Use:   "update <email>",
		Short: "Change a user's names, role, custom roles or password",
		Long: `Change what the flags name and leave the rest. --custom-role replaces the
user's custom roles and --clear-custom-roles revokes them all; both send the
user's role along, so a role the server does not offer must be replaced with
--role. A new password comes from --password-file or --password-stdin.`,
		Example: `  o2 user update jane@example.com --role editor --yes
  o2 user update jane@example.com --password-file ./jane.pw --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.email = args[0]
			return runUserUpdate(cmd, f)
		},
	}
	addUserProfileFlags(cmd, f)
	cmd.Flags().BoolVar(&f.clearCustomRoles, "clear-custom-roles", false, "revoke every custom role of the user")
	f.password = addPasswordFlags(cmd, "the new password")
	addYesFlag(cmd, &f.yes, "updating the user")
	return cmd
}

func newUserDeleteCmd() *cobra.Command {
	f := &userFlags{}
	cmd := &cobra.Command{
		Use:     "delete <email>",
		Short:   "Remove a user from the organization",
		Long:    `Remove a user from the organization. The account the CLI signs in with is refused unless --self is given.`,
		Example: "  o2 user delete jane@example.com --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.email = args[0]
			return runUserDelete(f)
		},
	}
	addYesFlag(cmd, &f.yes, "removing the user")
	cmd.Flags().BoolVar(&f.self, "self", false, "allow removing the account the CLI signs in with")
	return cmd
}

func newUserAddToOrgCmd() *cobra.Command {
	f := &userFlags{}
	cmd := &cobra.Command{
		Use:   "add-to-org <email> <org>",
		Short: "Make an existing user a member of another organization",
		Long: `Make an existing user a member of the organization <org> (name or identifier)
with --role, and optionally custom roles there. A user who is already a member
is reported, not changed.`,
		Example: "  o2 user add-to-org jane@example.com staging --role admin --yes",
		Args:    cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.email = args[0]
			return runUserAddToOrg(f, args[1])
		},
	}
	cmd.Flags().StringVar(&f.role, "role", "", "built-in role in that organization (required)")
	cmd.Flags().StringSliceVar(&f.customRoles, "custom-role", nil, "custom role in that organization, repeatable (Enterprise)")
	addYesFlag(cmd, &f.yes, "adding the user to the organization")
	_ = cmd.MarkFlagRequired("role")
	return cmd
}

func newUserRolesCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "roles",
		Short: "List the built-in roles the server offers for users",
		Long: `List the built-in roles --role accepts on this server. Custom roles, on
Enterprise and Cloud with OpenFGA, are listed by 'o2 role list'.`,
		Example: "  o2 user roles -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runUserRoles() },
	}
}

// addUserProfileFlags adds the name, role and custom role flags of create and update
func addUserProfileFlags(cmd *cobra.Command, f *userFlags) {
	cmd.Flags().StringVar(&f.firstName, "first-name", "", "first name")
	cmd.Flags().StringVar(&f.lastName, "last-name", "", "last name")
	cmd.Flags().StringVar(&f.role, "role", "", "built-in role, one 'o2 user roles' lists")
	cmd.Flags().StringSliceVar(&f.customRoles, "custom-role", nil, "custom role, repeatable; needs Enterprise or Cloud")
}

func userViewOf(u openobserve.OrgUser) userView {
	return userView{Email: u.Email, FirstName: u.FirstName, LastName: u.LastName, Role: u.Role, IsExternal: u.IsExternal, IsSystem: u.IsSystem,
		CreatedAt: u.CreatedAt, Orgs: u.Orgs}
}

func runUserList() error {
	return identityRun(func(ctx context.Context, s *session) error {
		list, err := s.client.OrgUsers(ctx, s.org)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to list users: %s", oneLine(err.Error())))
		}
		views := make([]userView, 0, len(list))
		for _, u := range list {
			views = append(views, userViewOf(u))
		}
		sort.SliceStable(views, func(i, j int) bool { return strings.ToLower(views[i].Email) < strings.ToLower(views[j].Email) })
		if done, err := printList(views, len(views), "users"); done || err != nil {
			return err
		}
		w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
		defer w.Flush()
		fmt.Fprintln(w, "EMAIL\tFIRST NAME\tLAST NAME\tROLE\tEXTERNAL")
		for _, v := range views {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%t\n", v.Email, v.FirstName, v.LastName, v.Role, v.IsExternal)
		}
		return nil
	})
}

func runUserGet(email string) error {
	return identityRun(func(ctx context.Context, s *session) error {
		u, err := lookupUser(ctx, s, email)
		if err != nil {
			return err
		}
		v := userViewOf(*u)
		if bt := buildType(ctx, s.client, s.org); bt == "enterprise" || bt == "cloud" {
			roles, err := s.client.OrgUserCustomRoles(ctx, s.org, u.Email)
			switch {
			case err == nil:
				v.CustomRoles = roles
			case !openobserve.IsEnterpriseRequired(err) && !openobserve.IsFeatureDisabled(err):
				output.PrintWarning(fmt.Sprintf("custom roles not shown: %s", oneLine(err.Error())))
			}
		}
		if printed, err := printAPIObject(v); printed || err != nil {
			return err
		}
		fmt.Fprintf(output.Stdout, "Email:        %s\nName:         %s %s\nRole:         %s\nCustom roles: %s\nExternal:     %t\n",
			v.Email, v.FirstName, v.LastName, v.Role, sortedJoin(v.CustomRoles), v.IsExternal)
		return nil
	})
}

// lookupUser finds a user or fails with a one-line not-found message
func lookupUser(ctx context.Context, s *session, email string) (*openobserve.OrgUser, error) {
	u, err := s.client.OrgUserGet(ctx, s.org, email)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to read users: %s", oneLine(err.Error())))
	}
	if u == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("user '%s' not found", email))
	}
	return u, nil
}

func runUserCreate(cmd *cobra.Command, f *userFlags) error {
	given, err := f.password.given(cmd)
	if err != nil {
		return err
	}
	if !strings.Contains(f.email, "@") {
		return fmt.Errorf("--email '%s' is not an email address", f.email)
	}
	if !given {
		return errors.New("give the password with --password-file or --password-stdin")
	}
	if err := requireYes(f.yes, fmt.Sprintf("creating user '%s' lets it sign in to the organization", f.email)); err != nil {
		return err
	}
	pw, err := f.password.read()
	if err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := checkBuiltinRole(ctx, s, s.org, f.role); err != nil {
			return err
		}
		if err := requireCustomRoles(ctx, s, len(f.customRoles) > 0); err != nil {
			return err
		}
		req := openobserve.OrgUserCreateRequest{Email: f.email, FirstName: f.firstName, LastName: f.lastName, Password: pw, Role: f.role, CustomRoles: f.customRoles}
		if err := s.client.OrgUserCreate(ctx, s.org, req); err != nil {
			if openobserve.OrgUserAlreadyExists(err) {
				return fail(err, fmt.Sprintf("user '%s' already exists; add an account of another organization with o2 user add-to-org", f.email))
			}
			return fail(err, fmt.Sprintf("Failed to create user '%s': %s", f.email, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("User '%s' created with role %s", strings.ToLower(f.email), f.role))
		return nil
	})
}

func runUserUpdate(cmd *cobra.Command, f *userFlags) error {
	given, err := f.password.given(cmd)
	if err != nil {
		return err
	}
	if f.clearCustomRoles && len(f.customRoles) > 0 {
		return errors.New("pass --custom-role or --clear-custom-roles, not both")
	}
	changed := given || f.clearCustomRoles || len(f.customRoles) > 0
	for _, name := range []string{"first-name", "last-name", "role"} {
		changed = changed || cmd.Flags().Changed(name)
	}
	if !changed {
		return errors.New("nothing to change; pass --first-name, --last-name, --role, --custom-role, --clear-custom-roles or a new password")
	}
	if err := requireYes(f.yes, fmt.Sprintf("updating user '%s' changes what it can do", f.email)); err != nil {
		return err
	}
	var pw string
	if given {
		if pw, err = f.password.read(); err != nil {
			return err
		}
	}
	return identityRun(func(ctx context.Context, s *session) error {
		u, err := lookupUser(ctx, s, f.email)
		if err != nil {
			return err
		}
		req, err := userUpdateRequest(ctx, s, cmd, f, u, pw)
		if err != nil {
			return err
		}
		if err := s.client.OrgUserUpdate(ctx, s.org, u.Email, req); err != nil {
			return fail(err, fmt.Sprintf("Failed to update user '%s': %s", u.Email, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("User '%s' updated", u.Email))
		return nil
	})
}

// userUpdateRequest builds the update, checking the role it sends against the server's built-in roles
func userUpdateRequest(ctx context.Context, s *session, cmd *cobra.Command, f *userFlags, u *openobserve.OrgUser, pw string) (openobserve.OrgUserUpdateRequest, error) {
	var req openobserve.OrgUserUpdateRequest
	if cmd.Flags().Changed("first-name") {
		req.FirstName = &f.firstName
	}
	if cmd.Flags().Changed("last-name") {
		req.LastName = &f.lastName
	}
	if pw != "" {
		req.NewPassword = &pw
	}
	customChanged := f.clearCustomRoles || len(f.customRoles) > 0
	if !cmd.Flags().Changed("role") && !customChanged {
		return req, nil
	}
	role := u.Role
	if cmd.Flags().Changed("role") {
		role = f.role
	}
	if err := checkBuiltinRole(ctx, s, s.org, role); err != nil {
		return req, err
	}
	req.Role = &role
	if customChanged {
		if err := requireCustomRoles(ctx, s, true); err != nil {
			return req, err
		}
		req.CustomRoles = append([]string{}, f.customRoles...)
	}
	return req, nil
}

func runUserDelete(f *userFlags) error {
	if err := requireYes(f.yes, fmt.Sprintf("removing user '%s' stops it signing in to the organization", f.email)); err != nil {
		return err
	}
	if !f.self && isProfileAccount(f.email) {
		return fmt.Errorf("'%s' is the account the CLI signs in with; pass --self to remove it anyway", f.email)
	}
	return identityRun(func(ctx context.Context, s *session) error {
		u, err := lookupUser(ctx, s, f.email)
		if err != nil {
			return err
		}
		if err := s.client.OrgUserDelete(ctx, s.org, u.Email); err != nil {
			return fail(err, fmt.Sprintf("Failed to remove user '%s': %s", u.Email, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("User '%s' removed from the organization", u.Email))
		return nil
	})
}

func runUserAddToOrg(f *userFlags, target string) error {
	if err := requireYes(f.yes, fmt.Sprintf("adding user '%s' to organization '%s' lets it sign in there", f.email, target)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		org, err := resolveOrg(ctx, s.client, target)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to resolve organization '%s': %s", target, oneLine(err.Error())))
		}
		if err := checkBuiltinRole(ctx, s, org, f.role); err != nil {
			return err
		}
		if err := requireCustomRoles(ctx, s, len(f.customRoles) > 0); err != nil {
			return err
		}
		if err := s.client.OrgUserAddToOrg(ctx, org, f.email, f.role, f.customRoles); err != nil {
			if openobserve.OrgUserAlreadyExists(err) {
				return fail(err, fmt.Sprintf("user '%s' is already a member of '%s'; change its role with o2 user update --org %s", f.email, target, target))
			}
			return fail(err, fmt.Sprintf("Failed to add user '%s' to '%s': %s", f.email, target, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("User '%s' added to '%s' with role %s", strings.ToLower(f.email), target, f.role))
		return nil
	})
}

func runUserRoles() error {
	return identityRun(func(ctx context.Context, s *session) error {
		roles, err := s.client.OrgUserBuiltinRoles(ctx, s.org)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to list the built-in roles: %s", oneLine(err.Error())))
		}
		if done, err := printList(roles, len(roles), "built-in roles"); done || err != nil {
			return err
		}
		w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
		defer w.Flush()
		fmt.Fprintln(w, "ROLE\tLABEL")
		for _, r := range roles {
			fmt.Fprintf(w, "%s\t%s\n", r.Value, r.Label)
		}
		return nil
	})
}
