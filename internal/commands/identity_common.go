package commands

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	k8syaml "sigs.k8s.io/yaml"
)

// fgaNamePattern is what OpenObserve keeps unchanged in a role or group name; it rewrites any other character
var fgaNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]+$`)

// ingestionTokenNamePattern matches the IngestionToken CRD's name rule
var ingestionTokenNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,256}$`)

// fgaPermissions are the permissions a custom role can grant
var fgaPermissions = []string{"AllowAll", "AllowGet", "AllowList", "AllowPost", "AllowPut", "AllowDelete"}

// passwordFlags are where a command reads a password from; the hidden --password exists only to refuse it
type passwordFlags struct {
	file    string
	stdin   bool
	refused string
}

// addPasswordFlags adds --password-file and --password-stdin, and a hidden --password that fails with a pointer to them
func addPasswordFlags(cmd *cobra.Command, what string) *passwordFlags {
	p := &passwordFlags{}
	cmd.Flags().StringVar(&p.file, "password-file", "", "read "+what+" from this file")
	cmd.Flags().BoolVar(&p.stdin, "password-stdin", false, "read "+what+" from stdin")
	cmd.Flags().StringVar(&p.refused, "password", "", "refused: a password on the command line lands in shell history")
	_ = cmd.Flags().MarkHidden("password")
	return p
}

// given reports whether a password source was named, and fails when --password was used
func (p *passwordFlags) given(cmd *cobra.Command) (bool, error) {
	if cmd.Flags().Changed("password") {
		return false, errors.New("a password is never taken from a flag, where it lands in shell history and process lists; use --password-file or --password-stdin")
	}
	return p.file != "" || p.stdin, nil
}

// read returns the password from the file or stdin
func (p *passwordFlags) read() (string, error) {
	return readSecretInput(p.file, p.stdin)
}

// secretYAML is where --secret-yaml writes a service account's credentials as a Kubernetes Secret manifest
type secretYAML struct {
	file      string
	name      string
	namespace string
}

// addSecretYAMLFlags adds --secret-yaml, --secret-name and --secret-namespace
func addSecretYAMLFlags(cmd *cobra.Command) *secretYAML {
	s := &secretYAML{}
	cmd.Flags().StringVar(&s.file, "secret-yaml", "", "write a Kubernetes Secret manifest with the account's username and token to this file (mode 0600)")
	cmd.Flags().StringVar(&s.name, "secret-name", "", "with --secret-yaml: metadata.name of the Secret (default: from the email)")
	cmd.Flags().StringVar(&s.namespace, "secret-namespace", "", "with --secret-yaml: metadata.namespace of the Secret")
	return s
}

// check fails before any request when the manifest would replace a file without --force or share the token's file
func (s *secretYAML) check(tok *tokenOutput) error {
	if s.file == "" {
		return nil
	}
	if tok.file != "" {
		same, err := sameOutputFile(tok.file, s.file)
		if err != nil {
			return err
		}
		if same {
			return errors.New("--secret-yaml and --token-file must name different files")
		}
	}
	return checkOutputFile(s.file, tok.force)
}

// write renders the Secret an OpenObserveConfig with credentialsSecretRef.key token reads
func (s *secretYAML) write(email, token string, force bool) error {
	name := s.name
	if name == "" {
		name = orDefaultString(toK8sName(email), "openobserve-service-account")
	}
	metadata := map[string]string{"name": name}
	if s.namespace != "" {
		metadata["namespace"] = s.namespace
	}
	doc := map[string]interface{}{"apiVersion": "v1", "kind": "Secret", "type": "Opaque", "metadata": metadata,
		"stringData": map[string]string{"username": strings.ToLower(email), "token": token}}
	text, err := k8syaml.Marshal(doc)
	if err != nil {
		return err
	}
	return writeTokenFile(s.file, strings.TrimSuffix(string(text), "\n"), force)
}

// maskToken shows only the last four characters of a credential, and nothing of a short one
func maskToken(token string) string {
	if token == "" {
		return ""
	}
	if len(token) < 12 {
		return "****"
	}
	return "****" + token[len(token)-4:]
}

// checkFGAName refuses a role or group name OpenObserve would store under another name
func checkFGAName(what, name string) error {
	if !fgaNamePattern.MatchString(name) {
		return fmt.Errorf("%s name '%s' may hold only letters, digits and underscores; OpenObserve rewrites any other character", what, name)
	}
	return nil
}

// isProfileAccount reports whether email is the account the CLI signs in with
func isProfileAccount(email string) bool {
	prof, err := loadProfile()
	return err == nil && prof.Username != "" && strings.EqualFold(prof.Username, email)
}

// buildType is the server's build_type from /config, or "" when it cannot be read
func buildType(ctx context.Context, client *openobserve.Client, org string) string {
	info, err := client.GetConfigInfoForOrg(ctx, org)
	if err != nil || info == nil {
		return ""
	}
	return info.BuildType
}

// requireCustomRoles refuses custom roles, before anything is sent, on a server that is open source or whose edition is unknown
func requireCustomRoles(ctx context.Context, s *session, wanted bool) error {
	if !wanted {
		return nil
	}
	switch buildType(ctx, s.client, s.org) {
	case "opensource":
		return enterpriseFail(&openobserve.EnterpriseRequiredError{Feature: "Custom roles", Err: errors.New("nothing was sent")}, "")
	case "":
		return errors.New("cannot read the server's build type from /config; custom roles are not sent to a server that may be open source")
	}
	return nil
}

// checkBuiltinRole refuses a role the server does not offer, which OpenObserve would otherwise turn into Admin
func checkBuiltinRole(ctx context.Context, s *session, org, role string) error {
	options, err := s.client.OrgUserBuiltinRoles(ctx, org)
	if err != nil {
		return fail(err, fmt.Sprintf("cannot read the built-in roles (%s); an unknown role becomes Admin, so nothing was sent", oneLine(err.Error())))
	}
	var values []string
	for _, o := range options {
		if strings.EqualFold(o.Value, role) {
			return nil
		}
		values = append(values, o.Value)
	}
	sort.Strings(values)
	return fmt.Errorf("role '%s' is not a built-in role this server offers (%s); OpenObserve would make the user an Admin, so nothing was sent", role, strings.Join(values, ", "))
}

// parsePermission reads OBJECT=PERMISSION, expanding a bare resource type to the organization wildcard
func parsePermission(text, org string) (openobserve.FGAPermission, error) {
	i := strings.LastIndex(text, "=")
	if i <= 0 || i == len(text)-1 {
		return openobserve.FGAPermission{}, fmt.Errorf("permission '%s' must be OBJECT=PERMISSION, such as stream=AllowGet or stream:app_logs=AllowAll", text)
	}
	object, perm := strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+1:])
	if !oneOf(perm, fgaPermissions...) {
		return openobserve.FGAPermission{}, fmt.Errorf("permission '%s' is not one of %s", perm, strings.Join(fgaPermissions, ", "))
	}
	return openobserve.FGAPermission{Object: openobserve.FGAPermissionObject(object, org), Permission: perm}, nil
}

// parsePermissions reads every OBJECT=PERMISSION of a flag
func parsePermissions(texts []string, org string) ([]openobserve.FGAPermission, error) {
	out := make([]openobserve.FGAPermission, 0, len(texts))
	for _, t := range texts {
		p, err := parsePermission(t, org)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// lowerAll lowercases emails, the form OpenObserve keeps grants and memberships under
func lowerAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		out = append(out, strings.ToLower(strings.TrimSpace(s)))
	}
	return out
}

// addedMissing returns the items of want that have lacks
func addedMissing(have, want []string) []string {
	held := map[string]bool{}
	for _, h := range have {
		held[h] = true
	}
	var out []string
	for _, w := range want {
		if !held[w] {
			out = append(out, w)
			held[w] = true
		}
	}
	return out
}

// removedPresent returns the items of drop that have holds
func removedPresent(have, drop []string) []string {
	held := map[string]bool{}
	for _, h := range have {
		held[h] = true
	}
	var out []string
	for _, d := range drop {
		if held[d] {
			out = append(out, d)
			held[d] = false
		}
	}
	return out
}

// identityRun opens a session bounded by enterpriseTimeout and runs fn with it
func identityRun(fn func(ctx context.Context, s *session) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	return fn(ctx, s)
}
