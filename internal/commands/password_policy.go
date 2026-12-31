package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	k8syaml "sigs.k8s.io/yaml"
)

var _ = registerCommand("", newPasswordPolicyCmd)

func newPasswordPolicyCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "password-policy",
		Short: "Show and change the instance-wide password policy (Enterprise)",
		Long:  longPasswordPolicy,
	}
	cmd.AddCommand(newPasswordPolicyGetCmd(), newPasswordPolicySetCmd())
	return cmd
}

func newPasswordPolicyGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "get",
		Short:   "Show the password policy",
		Example: "  o2 password-policy get -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runPasswordPolicyGet() },
	}
}

func newPasswordPolicySetCmd() *cobra.Command {
	var file string
	var yes bool
	cmd := &cobra.Command{
		Use:     "set",
		Short:   "Change the password policy of the whole instance",
		Long:    longPasswordPolicySet,
		Example: "  o2 password-policy set -f policy.json --yes",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runPasswordPolicySet(file, yes) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "JSON or YAML object of the policy fields to change; - reads stdin (required)")
	addYesFlag(cmd, &yes, "changing the password policy of every user of the instance")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

// instanceClient is a client for routes under _meta, which need no organization resolved whatever --org says
func instanceClient() (*openobserve.Client, error) {
	prof, err := loadProfile()
	if err != nil {
		return nil, err
	}
	return newClient(prof), nil
}

func runPasswordPolicyGet() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	client, err := instanceClient()
	if err != nil {
		return err
	}
	policy, err := client.PasswordPolicyGet(ctx)
	if err != nil {
		return passwordPolicyFail(err, "read the password policy")
	}
	return printPasswordPolicy(policy)
}

func runPasswordPolicySet(file string, yes bool) error {
	change, err := readJSONObject(file)
	if err != nil {
		return err
	}
	if err := requireYes(yes, "the password policy applies to every user of the whole OpenObserve instance"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	client, err := instanceClient()
	if err != nil {
		return err
	}
	current, err := client.PasswordPolicyGet(ctx)
	if err != nil {
		return passwordPolicyFail(err, "read the password policy")
	}
	output.PrintWarning("changing the password policy of the whole OpenObserve instance, not only of one organization")
	flagged, err := client.PasswordPolicyPut(ctx, openobserve.PasswordPolicy(mergeJSON(current, change)))
	if err != nil {
		return passwordPolicyFail(err, "write the password policy")
	}
	if flagged > 0 {
		output.PrintWarning(fmt.Sprintf("the stricter policy flagged %d users for a password reset", flagged))
	}
	output.PrintSuccess("Password policy updated")
	stored, err := client.PasswordPolicyGet(ctx)
	if err != nil {
		return passwordPolicyFail(err, "read the password policy back")
	}
	return printPasswordPolicy(stored)
}

// passwordPolicyFail adds why a 401 or 403 happens, which is the answer to anyone but root or an admin of _meta
func passwordPolicyFail(err error, action string) error {
	if code, _ := openobserve.APIStatus(err); (code == 401 || code == 403) && !openobserve.IsEnterpriseRequired(err) {
		return fail(err, fmt.Sprintf("Failed to %s: OpenObserve answered %d; only root or an admin of the _meta organization may manage it", action, code))
	}
	return enterpriseFail(err, action)
}

func printPasswordPolicy(policy openobserve.PasswordPolicy) error {
	if printed, err := printAPIObject(policy); printed || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "FIELD\tVALUE")
	for _, kv := range flatten("", policy) {
		fmt.Fprintf(w, "%s\t%s\n", kv[0], kv[1])
	}
	return nil
}

// flatten lists an object's scalar fields as dotted paths with their JSON values, sorted
func flatten(prefix string, m map[string]interface{}) [][2]string {
	var out [][2]string
	for k, v := range m {
		path := k
		if prefix != "" {
			path = prefix + "." + k
		}
		if sub, ok := v.(map[string]interface{}); ok {
			out = append(out, flatten(path, sub)...)
			continue
		}
		raw, _ := json.Marshal(v)
		out = append(out, [2]string{path, string(raw)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
	return out
}

// mergeJSON lays over's keys onto a copy of base, merging objects that both hold, for writes that replace every field
func mergeJSON(base, over map[string]interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		b, bok := out[k].(map[string]interface{})
		o, ook := v.(map[string]interface{})
		if bok && ook {
			out[k] = mergeJSON(b, o)
			continue
		}
		out[k] = v
	}
	return out
}

// readJSONObject reads a JSON or YAML object from a file or stdin
func readJSONObject(file string) (map[string]interface{}, error) {
	data, err := readManifestFile(file)
	if err != nil {
		return nil, err
	}
	raw, err := k8syaml.YAMLToJSON(data)
	if err != nil {
		return nil, fmt.Errorf("not JSON or YAML: %w", yamlKubernetesFileError(file, data, err))
	}
	var out map[string]interface{}
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return nil, fmt.Errorf("%s must hold a JSON or YAML object", file)
	}
	return out, nil
}
