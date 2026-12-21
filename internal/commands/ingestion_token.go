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

var _ = registerCommand("", newIngestionTokenCmd)

// ingestionTokenView is a token as the CLI lists it: the value masked to its last four characters
type ingestionTokenView struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Enabled     bool   `json:"enabled"`
	IsDefault   bool   `json:"is_default"`
	CreatedBy   string `json:"created_by,omitempty"`
	CreatedAt   int64  `json:"created_at"`
	Token       string `json:"token"`
}

func newIngestionTokenCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "ingestion-token",
		Aliases: []string{"ingestion-tokens"},
		Short:   "Manage ingestion tokens, the credentials data is sent with",
		Long:    longIngestionToken,
	}
	cmd.AddCommand(newIngestTokenListCmd(), newIngestTokenGetCmd(), newIngestTokenCreateCmd(), newIngestTokenToggleCmd(true), newIngestTokenToggleCmd(false))
	return cmd
}

func newIngestTokenListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List ingestion tokens, each masked to its last four characters",
		Example: "  o2 ingestion-token list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runIngestTokenList() },
	}
}

func newIngestTokenGetCmd() *cobra.Command {
	var tok *tokenOutput
	cmd := &cobra.Command{
		Use:   "get <name>",
		Short: "Show an ingestion token; its value only with --show-token or --token-file",
		Long: `Show an ingestion token with its value masked. --show-token prints only the
token on stdout and --token-file writes it with mode 0600. With -o crd it is
printed as the IngestionToken CRD the operator applies, without the value.`,
		Example: `  o2 ingestion-token get collectors
  o2 ingestion-token get collectors --show-token
  o2 ingestion-token get collectors -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runIngestTokenGet(args[0], tok) },
	}
	tok = addTokenOutputFlags(cmd)
	return cmd
}

func newIngestTokenCreateCmd() *cobra.Command {
	var name, description string
	var disabled, yes bool
	var tok *tokenOutput
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create an ingestion token and receive its value",
		Long: `Create an ingestion token. Its value is withheld unless --show-token prints it
or --token-file writes it (mode 0600); 'get --token-file' reads it later. The
name can never be reused, because OpenObserve cannot delete a token, and the
description cannot change after the create.`,
		Example: `  o2 ingestion-token create --name collectors --description "OTel collectors" --token-file ./collectors.token --yes`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runIngestTokenCreate(name, description, disabled, yes, tok)
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "token name: letters, digits, _ and -; it can never be reused (required)")
	cmd.Flags().StringVar(&description, "description", "", "description, fixed at create")
	cmd.Flags().BoolVar(&disabled, "disabled", false, "create it disabled, refusing data until enabled")
	tok = addTokenOutputFlags(cmd)
	addYesFlag(cmd, &yes, "creating the token")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func newIngestTokenToggleCmd(enable bool) *cobra.Command {
	var yes bool
	use, short, long := "disable", "Revoke an ingestion token; the closest thing to a delete",
		`Disable an ingestion token, which revokes it: data sent with it is refused.
OpenObserve has no delete; the record and its name stay, and the name can never
be reused. 'enable' accepts the token again.`
	if enable {
		use, short, long = "enable", "Accept data sent with an ingestion token again", "Enable an ingestion token, so data sent with it is accepted."
	}
	cmd := &cobra.Command{
		Use:     use + " <name>",
		Short:   short,
		Long:    long,
		Example: "  o2 ingestion-token " + use + " collectors --yes",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runIngestTokenToggle(args[0], enable, yes) },
	}
	addYesFlag(cmd, &yes, use+" the token")
	return cmd
}

func ingestTokenViewOf(t openobserve.IngestionToken) ingestionTokenView {
	return ingestionTokenView{Name: t.Name, Description: t.Description, Enabled: t.Enabled, IsDefault: t.IsDefault, CreatedBy: t.CreatedBy,
		CreatedAt: t.CreatedAt, Token: maskToken(t.Token)}
}

func runIngestTokenList() error {
	return identityRun(func(ctx context.Context, s *session) error {
		list, err := s.client.ListIngestionTokens(ctx, s.org)
		if err != nil {
			return fail(err, fmt.Sprintf("Failed to list ingestion tokens: %s", oneLine(err.Error())))
		}
		views := make([]ingestionTokenView, 0, len(list))
		for _, t := range list {
			views = append(views, ingestTokenViewOf(t))
		}
		sort.SliceStable(views, func(i, j int) bool { return strings.ToLower(views[i].Name) < strings.ToLower(views[j].Name) })
		if done, err := printList(views, len(views), "ingestion tokens"); done || err != nil {
			return err
		}
		w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
		defer w.Flush()
		fmt.Fprintln(w, "NAME\tENABLED\tDEFAULT\tTOKEN\tDESCRIPTION")
		for _, v := range views {
			fmt.Fprintf(w, "%s\t%t\t%t\t%s\t%s\n", v.Name, v.Enabled, v.IsDefault, v.Token, v.Description)
		}
		return nil
	})
}

// lookupIngestionToken finds a token by name or fails with a one-line not-found message
func lookupIngestionToken(ctx context.Context, s *session, name string) (*openobserve.IngestionToken, error) {
	t, err := s.client.GetIngestionToken(ctx, s.org, name)
	if err != nil {
		return nil, fail(err, fmt.Sprintf("Failed to read ingestion tokens: %s", oneLine(err.Error())))
	}
	if t == nil {
		return nil, fail(errors.New("not found"), fmt.Sprintf("ingestion token '%s' not found", name))
	}
	return t, nil
}

func runIngestTokenGet(name string, tok *tokenOutput) error {
	if err := tok.check(); err != nil {
		return err
	}
	if outputFormat == "crd" {
		return runIdentityGetCRD("ingestion-token", name)
	}
	return identityRun(func(ctx context.Context, s *session) error {
		t, err := lookupIngestionToken(ctx, s, name)
		if err != nil {
			return err
		}
		if tok.requested() {
			return emitToken(tok, t.Token)
		}
		v := ingestTokenViewOf(*t)
		if printed, err := printAPIObject(v); printed || err != nil {
			return err
		}
		fmt.Fprintf(output.Stdout, "Name:        %s\nDescription: %s\nEnabled:     %t\nDefault:     %t\nToken:       %s (pass --show-token or --token-file)\n",
			v.Name, v.Description, v.Enabled, v.IsDefault, v.Token)
		return nil
	})
}

func runIngestTokenCreate(name, description string, disabled, yes bool, tok *tokenOutput) error {
	if !ingestionTokenNamePattern.MatchString(name) {
		return fmt.Errorf("ingestion token name '%s' may hold only letters, digits, _ and -, up to 256 characters", name)
	}
	if err := tok.check(); err != nil {
		return err
	}
	if err := requireYes(yes, fmt.Sprintf("creating ingestion token '%s' mints a credential whose name can never be reused", name)); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		created, err := s.client.CreateIngestionToken(ctx, s.org, name, description)
		if err != nil {
			if openobserve.IsIngestionTokenExists(err) {
				return fail(err, fmt.Sprintf("ingestion token '%s' already exists, possibly disabled; a name can never be reused", name))
			}
			return fail(err, fmt.Sprintf("Failed to create ingestion token '%s': %s", name, oneLine(err.Error())))
		}
		if disabled {
			if err := s.client.SetIngestionTokenEnabled(ctx, s.org, name, false); err != nil {
				_ = emitToken(tok, created.Token)
				return fail(err, fmt.Sprintf("Ingestion token '%s' was created but could not be disabled: %s", name, oneLine(err.Error())))
			}
		}
		output.PrintSuccess(fmt.Sprintf("Ingestion token '%s' created", name))
		return emitToken(tok, created.Token)
	})
}

func runIngestTokenToggle(name string, enable, yes bool) error {
	what := fmt.Sprintf("disabling ingestion token '%s' refuses the data sent with it", name)
	if enable {
		what = fmt.Sprintf("enabling ingestion token '%s' accepts the data sent with it", name)
	}
	if err := requireYes(yes, what); err != nil {
		return err
	}
	return identityRun(func(ctx context.Context, s *session) error {
		if _, err := lookupIngestionToken(ctx, s, name); err != nil {
			return err
		}
		if err := s.client.SetIngestionTokenEnabled(ctx, s.org, name, enable); err != nil {
			return fail(err, fmt.Sprintf("Failed to switch ingestion token '%s': %s", name, oneLine(err.Error())))
		}
		state := "disabled; data sent with it is refused"
		if enable {
			state = "enabled"
		}
		output.PrintSuccess(fmt.Sprintf("Ingestion token '%s' %s", name, state))
		return nil
	})
}
