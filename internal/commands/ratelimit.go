package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newRateLimitCmd)

// rateLimitScope is the flags that pick whose rules a ratelimit command reads or writes
type rateLimitScope struct {
	global   bool
	interval string
}

// rateLimitRow is one module operation and its threshold
type rateLimitRow struct {
	module, operation string
	threshold         int64
}

func newRateLimitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "ratelimit",
		Aliases: []string{"rate-limit"},
		Short:   "Show and change the server's API rate limit rules (Enterprise)",
		Long:    longRateLimit,
	}
	cmd.AddCommand(newRateLimitModulesCmd(), newRateLimitListCmd(), newRateLimitRolesCmd(), newRateLimitUpdateCmd())
	return cmd
}

func newRateLimitModulesCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "modules",
		Short:   "List the API modules rules can name",
		Example: "  o2 ratelimit modules",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runRateLimitModules() },
	}
}

func newRateLimitListCmd() *cobra.Command {
	scope := &rateLimitScope{}
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List the module-level rules of the organization, or the instance defaults",
		Example: `  o2 ratelimit list
  o2 ratelimit list --global --interval minute -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runRateLimitRules(scope, "") },
	}
	addRateLimitScopeFlags(cmd, scope)
	return cmd
}

func newRateLimitRolesCmd() *cobra.Command {
	scope := &rateLimitScope{}
	var role string
	cmd := &cobra.Command{
		Use:     "roles",
		Short:   "List the rules of one role",
		Example: "  o2 ratelimit roles --role editor",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runRateLimitRules(scope, role) },
	}
	addRateLimitScopeFlags(cmd, scope)
	cmd.Flags().StringVar(&role, "role", "", "role name (required)")
	_ = cmd.MarkFlagRequired("role")
	return cmd
}

func newRateLimitUpdateCmd() *cobra.Command {
	scope := &rateLimitScope{}
	var file, role string
	var yes bool
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Set request thresholds; operations the file leaves out keep their rules",
		Long:  longRateLimitUpdate,
		Example: `  o2 ratelimit update -f rules.json --yes
  o2 ratelimit update -f rules.json --role editor --yes`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runRateLimitUpdate(scope, role, file, yes) },
	}
	addRateLimitScopeFlags(cmd, scope)
	cmd.Flags().StringVarP(&file, "file", "f", "", `JSON or YAML object such as {"Alerts": {"create": 10}}; - reads stdin (required)`)
	cmd.Flags().StringVar(&role, "role", "", "update this role's rules instead of the module-level ones")
	addYesFlag(cmd, &yes, "changing the API rate limits")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func addRateLimitScopeFlags(cmd *cobra.Command, scope *rateLimitScope) {
	cmd.Flags().BoolVar(&scope.global, "global", false, "the instance-wide default rules instead of the organization's")
	cmd.Flags().StringVar(&scope.interval, "interval", "", "thresholds per second, minute or hour (default: the server's, second)")
}

// query resolves the scope against the session's organization
func (r *rateLimitScope) query(org, role string) (openobserve.ServerRateLimitQuery, error) {
	if r.interval != "" && !oneOf(r.interval, "second", "minute", "hour") {
		return openobserve.ServerRateLimitQuery{}, fmt.Errorf("unknown --interval %q; use second, minute or hour", r.interval)
	}
	q := openobserve.ServerRateLimitQuery{Org: org, Role: role, Interval: r.interval}
	if r.global {
		q.Org = openobserve.ServerRateLimitGlobal
	}
	return q, nil
}

func runRateLimitModules() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	client, err := instanceClient()
	if err != nil {
		return err
	}
	modules, err := client.ServerRateLimitModules(ctx)
	if err != nil {
		return rateLimitFail(err, "list the rate limit modules")
	}
	sort.Strings(modules)
	if done, err := printList(modules, len(modules), "rate limit modules"); done || err != nil {
		return err
	}
	for _, m := range modules {
		fmt.Fprintln(output.Stdout, m)
	}
	return nil
}

func runRateLimitRules(scope *rateLimitScope, role string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	q, err := scope.query(s.org, role)
	if err != nil {
		return err
	}
	rules, err := s.client.ServerRateLimitRulesGet(ctx, q)
	if err != nil {
		return rateLimitFail(err, "read the rate limit rules")
	}
	if done, err := printList(rules, len(rules), "rate limit rules"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "MODULE\tOPERATION\tTHRESHOLD")
	for _, row := range rateLimitRows(rules) {
		threshold := fmt.Sprint(row.threshold)
		if row.threshold == 0 {
			threshold = "0 (no limit)"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\n", row.module, row.operation, threshold)
	}
	return nil
}

func runRateLimitUpdate(scope *rateLimitScope, role, file string, yes bool) error {
	body, err := readJSONObject(file)
	if err != nil {
		return err
	}
	rules, err := rateLimitRulesFrom(body)
	if err != nil {
		return fmt.Errorf("%s must map modules to operations and whole-number thresholds, such as {\"Alerts\": {\"create\": 10}}: %w", file, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	q, err := scope.query(s.org, role)
	if err != nil {
		return err
	}
	whose := "organization " + q.Org
	if scope.global {
		whose = "every organization without its own rules"
	}
	if role != "" {
		whose = "role " + role + " in " + whose
	}
	if err := requireYes(yes, fmt.Sprintf("rate limits refuse API requests over the threshold for %s", whose)); err != nil {
		return err
	}
	if err := s.client.ServerRateLimitUpdate(ctx, q, rules); err != nil {
		return rateLimitFail(err, "update the rate limit rules")
	}
	output.PrintSuccess(fmt.Sprintf("Rate limit rules updated for %s: %s", whose, plural(len(rateLimitRows(rules)), "operation")))
	return nil
}

// rateLimitFail explains the 400, 401 or 403 an account that may not use the _meta organization gets
func rateLimitFail(err error, action string) error {
	if code, _ := openobserve.APIStatus(err); (code == 400 || code == 401 || code == 403) && !openobserve.IsEnterpriseRequired(err) {
		return fail(err, fmt.Sprintf("Failed to %s: OpenObserve answered %d: %s; rules are managed through the _meta organization, by root or its admins",
			action, code, oneLine(openobserve.OncallMessage(err))))
	}
	return enterpriseFail(err, action)
}

// rateLimitRulesFrom converts a rules file's object, refusing a null or blank threshold, which would decode as 0, no limit
func rateLimitRulesFrom(body map[string]interface{}) (openobserve.ServerRateLimitRules, error) {
	if len(body) == 0 {
		return nil, errors.New("no module given")
	}
	for module, v := range body {
		ops, ok := v.(map[string]interface{})
		if !ok || len(ops) == 0 {
			return nil, fmt.Errorf("module %s has no operations", module)
		}
		for op, t := range ops {
			if _, ok := t.(float64); !ok {
				return nil, fmt.Errorf("%s.%s has no number", module, op)
			}
		}
	}
	raw, _ := json.Marshal(body)
	var rules openobserve.ServerRateLimitRules
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, err
	}
	return rules, nil
}

func rateLimitRows(rules openobserve.ServerRateLimitRules) []rateLimitRow {
	var out []rateLimitRow
	for m, ops := range rules {
		for op, t := range ops {
			out = append(out, rateLimitRow{m, op, t})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].module != out[j].module {
			return out[i].module < out[j].module
		}
		return out[i].operation < out[j].operation
	})
	return out
}
