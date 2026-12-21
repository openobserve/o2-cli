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

var _ = registerCommand("", newServiceAccountCmd)

// serviceAccountFlags are the flags of the service account commands that change something
type serviceAccountFlags struct {
	email, firstName, lastName  string
	customRoles                 []string
	clearCustomRoles, yes, self bool
	tok                         *tokenOutput
	secret                      *secretYAML
}

// serviceAccountView is a service account as the CLI shows it: never the token
type serviceAccountView struct {
	Email       string   `json:"email"`
	FirstName   string   `json:"first_name"`
	LastName    string   `json:"last_name"`
	Role        string   `json:"role,omitempty"`
	IsSystem    bool     `json:"is_system,omitempty"`
	Description string   `json:"description,omitempty"`
	CreatedAt   int64    `json:"created_at"`
	CustomRoles []string `json:"custom_roles,omitempty"`
}

func newServiceAccountCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "service-account",
		Aliases: []string{"service-accounts", "sa"},
		Short:   "Manage service accounts and their API tokens",
		Long:    longServiceAccount,
	}
	cmd.AddCommand(newSAListCmd(), newSAGetCmd(), newSACreateCmd(), newSAUpdateCmd(), newSADeleteCmd(), newSARotateCmd())
	return cmd
}

func newSAListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List service accounts, without tokens",
		Example: "  o2 service-account list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runSAList() },
	}
}

func newSAGetCmd() *cobra.Command {
	f := &serviceAccountFlags{}
	cmd := &cobra.Command{
		Use:   "get <email>",
		Short: "Show a service account; its token only with --show-token or --token-file",
		Long: `Show a service account, given by email. Its token is not shown; --show-token
prints only the token on stdout and --token-file writes it with mode 0600.
Newer servers list only a masked token; then both refuse, and rotate-token
issues a token you can keep. With -o crd it is printed as the OpenObserveServiceAccount CRD the operator
applies, without a token.`,
		Example: `  o2 service-account get ci@example.com
  o2 service-account get ci@example.com --token-file ./ci.token
  o2 service-account get ci@example.com -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runSAGet(args[0], f.tok) },
	}
	f.tok = addTokenOutputFlags(cmd)
	return cmd
}

func newSACreateCmd() *cobra.Command {
	f := &serviceAccountFlags{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a service account and receive its token",
		Long: `Create a service account. Its token is withheld unless --show-token prints it,
--token-file writes it (mode 0600), or --secret-yaml writes a Kubernetes Secret
manifest an OpenObserveConfig can use. --custom-role needs Enterprise or Cloud.`,
		Example: `  o2 service-account create --email ci@example.com --first-name CI --token-file ./ci.token --yes
  o2 service-account create --email ci@example.com --secret-yaml ./ci-secret.yaml --secret-namespace observability --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runSACreate(f) },
	}
	cmd.Flags().StringVar(&f.email, "email", "", "the account's email; OpenObserve stores it lowercased (required)")
	cmd.Flags().StringVar(&f.firstName, "first-name", "", "first name")
	cmd.Flags().StringVar(&f.lastName, "last-name", "", "last name")
	cmd.Flags().StringSliceVar(&f.customRoles, "custom-role", nil, "custom role, repeatable; needs Enterprise or Cloud")
	f.tok = addTokenOutputFlags(cmd)
	f.secret = addSecretYAMLFlags(cmd)
	addYesFlag(cmd, &f.yes, "creating the service account")
	_ = cmd.MarkFlagRequired("email")
	return cmd
}

func newSAUpdateCmd() *cobra.Command {
	f := &serviceAccountFlags{}
	cmd := &cobra.Command{
		Use:   "update <email>",
		Short: "Change a service account's names or custom roles",
		Long: `Change what the flags name and leave the rest. --custom-role replaces the
account's custom roles and --clear-custom-roles revokes them all; both need
Enterprise or Cloud.`,
		Example: "  o2 service-account update ci@example.com --first-name Pipeline --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.email = args[0]
			return runSAUpdate(cmd, f)
		},
	}
	cmd.Flags().StringVar(&f.firstName, "first-name", "", "first name")
	cmd.Flags().StringVar(&f.lastName, "last-name", "", "last name")
	cmd.Flags().StringSliceVar(&f.customRoles, "custom-role", nil, "custom role, repeatable; replaces the account's custom roles")
	cmd.Flags().BoolVar(&f.clearCustomRoles, "clear-custom-roles", false, "revoke every custom role of the account")
	addYesFlag(cmd, &f.yes, "updating the service account")
	return cmd
}

func newSADeleteCmd() *cobra.Command {
	f := &serviceAccountFlags{}
	cmd := &cobra.Command{
		Use:     "delete <email>",
		Short:   "Delete a service account; its token stops working",
		Long:    `Delete a service account and revoke its token. The account the CLI signs in with is refused unless --self is given.`,
		Example: "  o2 service-account delete ci@example.com --yes",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.email = args[0]
			return runSADelete(f)
		},
	}
	addYesFlag(cmd, &f.yes, "deleting the service account")
	cmd.Flags().BoolVar(&f.self, "self", false, "allow deleting the account the CLI signs in with")
	return cmd
}

func newSARotateCmd() *cobra.Command {
	f := &serviceAccountFlags{}
	cmd := &cobra.Command{
		Use:   "rotate-token <email>",
		Short: "Issue a new token; the old one stops working at once",
		Long:  longServiceAccountRotate,
		Example: `  o2 service-account rotate-token ci@example.com --token-file ./ci.token --force --yes
  o2 service-account rotate-token ci@example.com --secret-yaml ./ci-secret.yaml --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			f.email = args[0]
			return runSARotate(f)
		},
	}
	f.tok = addTokenOutputFlags(cmd)
	f.secret = addSecretYAMLFlags(cmd)
	addYesFlag(cmd, &f.yes, "rotating the token")
	cmd.Flags().BoolVar(&f.self, "self", false, "allow rotating the token of the account the CLI signs in with")
	return cmd
}

func saViewOf(a openobserve.ServiceAccount) serviceAccountView {
	return serviceAccountView{Email: a.Email, FirstName: a.FirstName, LastName: a.LastName, Role: a.Role, IsSystem: a.IsSystem,
		Description: a.Description, CreatedAt: a.CreatedAt}
}

func runSAList() error {
	return identityRun(func(ctx context.Context, s *session) error {
		list, err := s.client.ListServiceAccounts(ctx, s.org)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to list service accounts: %s", oneLine(err.Error())))
		}
		views := make([]serviceAccountView, 0, len(list))
		for _, a := range list {
			views = append(views, saViewOf(a))
		}
		sort.SliceStable(views, func(i, j int) bool { return strings.ToLower(views[i].Email) < strings.ToLower(views[j].Email) })
		if done, err := printList(views, len(views), "service accounts"); done || err != nil {
			return err
		}
		w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
		defer w.Flush()
		fmt.Fprintln(w, "EMAIL\tFIRST NAME\tLAST NAME\tSYSTEM\tDESCRIPTION")
		for _, v := range views {
			fmt.Fprintf(w, "%s\t%s\t%s\t%t\t%s\n", v.Email, v.FirstName, v.LastName, v.IsSystem, v.Description)
		}
		return nil
	})
}

// lookupServiceAccount finds an account or fails with a one-line not-found message
func lookupServiceAccount(ctx context.Context, s *session, email string) (*openobserve.ServiceAccount, error) {
	a, err := s.client.GetServiceAccount(ctx, s.org, email)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to read service accounts: %s", oneLine(err.Error())))
	}
	if a == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("service account '%s' not found", email))
	}
	return a, nil
}

func runSAGet(email string, tok *tokenOutput) error {
	if err := tok.check(); err != nil {
		return err
	}
	if outputFormat == "crd" {
		return runIdentityGetCRD("service-account", email)
	}
	return identityRun(func(ctx context.Context, s *session) error {
		a, err := lookupServiceAccount(ctx, s, email)
		if err != nil {
			return err
		}
		if tok.requested() {
			// Newer servers list only a masked token such as abcd********, which no request accepts.
			if a.Token == "" || strings.Contains(a.Token, "*") {
				return fmt.Errorf("the server lists only a masked token for '%s'; o2 service-account rotate-token --token-file issues one you can keep", a.Email)
			}
			return emitToken(tok, a.Token)
		}
		v := saViewOf(*a)
		if bt := buildType(ctx, s.client, s.org); bt == "enterprise" || bt == "cloud" {
			if roles, err := s.client.ServiceAccountCustomRoles(ctx, s.org, a.Email); err == nil {
				v.CustomRoles = roles
			}
		}
		if printed, err := printAPIObject(v); printed || err != nil {
			return err
		}
		fmt.Fprintf(output.Stdout, "Email:        %s\nName:         %s %s\nCustom roles: %s\nSystem:       %t\nToken:        (not shown)\n",
			v.Email, v.FirstName, v.LastName, sortedJoin(v.CustomRoles), v.IsSystem)
		return nil
	})
}

func runSACreate(f *serviceAccountFlags) error {
	if !strings.Contains(f.email, "@") {
		return fmt.Errorf("--email '%s' is not an email address", f.email)
	}
	if err := f.tok.check(); err != nil {
		return err
	}
	if err := f.secret.check(f.tok); err != nil {
		return err
	}
	if err := requireYes(f.yes, fmt.Sprintf("creating service account '%s' mints an API token", f.email)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if err := requireCustomRoles(ctx, s, len(f.customRoles) > 0); err != nil {
			return err
		}
		created, err := s.client.CreateServiceAccount(ctx, s.org, f.email, f.firstName, f.lastName)
		if err != nil {
			if openobserve.IsServiceAccountExists(err) {
				return fail(err, fmt.Sprintf("service account '%s' already exists", f.email))
			}
			return fail(err, fmt.Sprintf("Failed to create service account '%s': %s", f.email, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("Service account '%s' created", created.User))
		if len(f.customRoles) > 0 {
			if err := s.client.SetServiceAccountCustomRoles(ctx, s.org, f.email, f.customRoles); err != nil {
				_ = deliverSAToken(f, f.email, created.Token)
				return enterpriseFail(err, fmt.Sprintf("grant custom roles to '%s' (the account was created)", f.email))
			}
		}
		return deliverSAToken(f, f.email, created.Token)
	})
}

// deliverSAToken writes the Secret manifest when asked and sends the token wherever the token flags say
func deliverSAToken(f *serviceAccountFlags, email, token string) error {
	if f.secret.file != "" {
		if err := f.secret.write(email, token, f.tok.force); err != nil {
			return err
		}
		if !f.tok.requested() {
			return nil
		}
	}
	return emitToken(f.tok, token)
}

func runSAUpdate(cmd *cobra.Command, f *serviceAccountFlags) error {
	if f.clearCustomRoles && len(f.customRoles) > 0 {
		return errors.New("pass --custom-role or --clear-custom-roles, not both")
	}
	names := cmd.Flags().Changed("first-name") || cmd.Flags().Changed("last-name")
	roles := f.clearCustomRoles || len(f.customRoles) > 0
	if !names && !roles {
		return errors.New("nothing to change; pass --first-name, --last-name, --custom-role or --clear-custom-roles")
	}
	if err := requireYes(f.yes, fmt.Sprintf("updating service account '%s' changes what it can do", f.email)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		a, err := lookupServiceAccount(ctx, s, f.email)
		if err != nil {
			return err
		}
		if names {
			first, last := a.FirstName, a.LastName
			if cmd.Flags().Changed("first-name") {
				first = f.firstName
			}
			if cmd.Flags().Changed("last-name") {
				last = f.lastName
			}
			if err := s.client.UpdateServiceAccount(ctx, s.org, a.Email, first, last); err != nil {
				return fail(err, fmt.Sprintf("Failed to update service account '%s': %s", a.Email, oneLine(err.Error())))
			}
		}
		if roles {
			if err := s.client.SetServiceAccountCustomRoles(ctx, s.org, a.Email, append([]string{}, f.customRoles...)); err != nil {
				return enterpriseFail(err, fmt.Sprintf("set the custom roles of '%s'", a.Email))
			}
		}
		output.PrintSuccess(fmt.Sprintf("Service account '%s' updated", a.Email))
		return nil
	})
}

func runSADelete(f *serviceAccountFlags) error {
	if err := requireYes(f.yes, fmt.Sprintf("deleting service account '%s' revokes its token", f.email)); err != nil {
		return err
	}
	if !f.self && isProfileAccount(f.email) {
		return fmt.Errorf("'%s' is the account the CLI signs in with; pass --self to delete it anyway", f.email)
	}
	return identityRun(func(ctx context.Context, s *session) error {
		a, err := lookupServiceAccount(ctx, s, f.email)
		if err != nil {
			return err
		}
		if err := s.client.DeleteServiceAccount(ctx, s.org, a.Email); err != nil {
			return fail(err, fmt.Sprintf("Failed to delete service account '%s': %s", a.Email, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("Service account '%s' deleted; its token no longer works", a.Email))
		return nil
	})
}

func runSARotate(f *serviceAccountFlags) error {
	if !f.tok.requested() && f.secret.file == "" {
		return errors.New("rotating stops the old token at once; pass --token-file, --show-token or --secret-yaml so the new one is not lost")
	}
	if err := f.tok.check(); err != nil {
		return err
	}
	if err := f.secret.check(f.tok); err != nil {
		return err
	}
	if !f.self && isProfileAccount(f.email) {
		return fmt.Errorf("'%s' is the account the CLI signs in with, and rotating cuts the CLI off; pass --self to rotate it anyway", f.email)
	}
	if err := requireYes(f.yes, fmt.Sprintf("rotating the token of '%s' stops the old one at once", f.email)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		a, err := lookupServiceAccount(ctx, s, f.email)
		if err != nil {
			return err
		}
		rotated, err := s.client.RotateServiceAccountToken(ctx, s.org, a.Email)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to rotate the token of '%s': %s", a.Email, oneLine(err.Error())))
		}
		output.PrintSuccess(fmt.Sprintf("Service account '%s' has a new token; the old one no longer works", a.Email))
		return deliverSAToken(f, a.Email, rotated.Token)
	})
}
