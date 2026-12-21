package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

var _ = registerCommand("", newRegexPatternCmd)

var _ = registerCRDKind(crdKind{kind: "RegexPattern", name: "regex-pattern", plural: "regex-patterns", order: 150, defaultExport: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.regexPatterns("") },
	plan:    (*planner).planRegexPattern})

var _ = registerCRDKind(crdKind{kind: "StreamPatternAssociation", name: "stream-pattern-association", plural: "stream-pattern-associations",
	order: 160, defaultExport: true, collect: (*exporter).streamPatternAssociations, plan: (*planner).planStreamPatternAssociation})

// patternAssociationTypes are the stream types whose fields a pattern can apply to
var patternAssociationTypes = []string{"logs", "metrics", "traces"}

func newRegexPatternCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "regex-pattern",
		Aliases: []string{"regex-patterns", "pattern"},
		Short:   "Manage regex patterns and the stream fields they apply to (Enterprise)",
		Long:    longRegexPattern,
	}
	cmd.AddCommand(newPatternListCmd(), newPatternGetCmd(), newPatternCreateCmd(), newPatternUpdateCmd(), newPatternDeleteCmd(),
		newPatternAssociationsCmd(), newPatternAssociateCmd(), newPatternDissociateCmd())
	return cmd
}

func newPatternListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List regex patterns",
		Example: "  o2 regex-pattern list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runPatternList() },
	}
}

func newPatternGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name-or-id>",
		Short: "Show a regex pattern",
		Long: `Show a regex pattern, given by ID or name. With -o crd it is printed as the
RegexPattern CRD the OpenObserve operator applies.`,
		Example: `  o2 regex-pattern get emails
  o2 regex-pattern get emails -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runPatternGet(args[0]) },
	}
}

func newPatternCreateCmd() *cobra.Command {
	var file string
	var crd bool
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create regex patterns from a file",
		Long: `Create regex patterns. The file is raw API JSON with name, description and
pattern, or RegexPattern CRD YAML with --crd. The expression uses the Hyperscan
(Vectorscan) dialect: no backreferences or lookaround. Names are unique in the
organization and cannot contain ':'; the server cannot rename a pattern or
change its description later.`,
		Example: `  o2 regex-pattern create -f pattern.json
  o2 regex-pattern create -f pattern.yaml --crd`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runPatternCreate(file, crd) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "raw API JSON, or RegexPattern CRD YAML with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newPatternUpdateCmd() *cobra.Command {
	var file string
	var crd bool
	cmd := &cobra.Command{
		Use:   "update [name-or-id]",
		Short: "Change a regex pattern's expression, keeping its ID",
		Long: `Change a regex pattern's expression. The server keeps the pattern's name and
description; only the expression changes, and the stream fields it applies to
use the new one.`,
		Example: `  o2 regex-pattern update emails -f pattern.json
  o2 regex-pattern update -f pattern.yaml --crd`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runPatternUpdate(firstArg(args), file, crd) },
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "raw API JSON, or a RegexPattern CRD with --crd; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read --file as Kubernetes CRD YAML")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newPatternDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "delete <name-or-id>",
		Short:   "Delete a regex pattern that no stream field uses",
		Example: "  o2 regex-pattern delete emails",
		Args:    cobra.ExactArgs(1),
		RunE:    func(cmd *cobra.Command, args []string) error { return runPatternDelete(args[0]) },
	}
}

func newPatternAssociationsCmd() *cobra.Command {
	var stream, streamType string
	cmd := &cobra.Command{
		Use:   "associations",
		Short: "List the patterns applied to a stream's fields",
		Example: `  o2 regex-pattern associations --stream app_logs
  o2 regex-pattern associations --stream app_traces --type traces -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error { return runPatternAssociations(stream, streamType) },
	}
	cmd.Flags().StringVar(&stream, "stream", "", "stream name (required)")
	cmd.Flags().StringVar(&streamType, "type", "logs", "stream type: logs, metrics or traces")
	_ = cmd.MarkFlagRequired("stream")
	return cmd
}

func newPatternAssociateCmd() *cobra.Command {
	var stream, streamType, field, policy, applyAt string
	cmd := &cobra.Command{
		Use:   "associate <pattern-name-or-id>",
		Short: "Apply a pattern to a stream field, or change how it applies",
		Long: `Apply a regex pattern to a field of an existing stream. --policy says what
happens to matching text (Redact, Hash, DropField or Detect) and --apply-at
when (AtIngestion, AtSearch or Both). Applying the same pattern to the same
field again changes its policy and apply-at in place.`,
		Example: `  o2 regex-pattern associate emails --stream app_logs --field message --policy Redact
  o2 regex-pattern associate emails --stream app_logs --field message --policy Hash --apply-at Both`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPatternAssociate(args[0], stream, streamType, field, policy, applyAt)
		},
	}
	cmd.Flags().StringVar(&stream, "stream", "", "stream name (required)")
	cmd.Flags().StringVar(&streamType, "type", "logs", "stream type: logs, metrics or traces")
	cmd.Flags().StringVar(&field, "field", "", "stream field the pattern scans (required)")
	cmd.Flags().StringVar(&policy, "policy", "", "Redact, Hash, DropField or Detect (required)")
	cmd.Flags().StringVar(&applyAt, "apply-at", "AtIngestion", "AtIngestion, AtSearch or Both")
	_ = cmd.MarkFlagRequired("stream")
	_ = cmd.MarkFlagRequired("field")
	_ = cmd.MarkFlagRequired("policy")
	return cmd
}

func newPatternDissociateCmd() *cobra.Command {
	var stream, streamType, field string
	cmd := &cobra.Command{
		Use:     "dissociate <pattern-name-or-id>",
		Short:   "Stop applying a pattern to a stream field",
		Example: "  o2 regex-pattern dissociate emails --stream app_logs --field message",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPatternDissociate(args[0], stream, streamType, field)
		},
	}
	cmd.Flags().StringVar(&stream, "stream", "", "stream name (required)")
	cmd.Flags().StringVar(&streamType, "type", "logs", "stream type: logs, metrics or traces")
	cmd.Flags().StringVar(&field, "field", "", "stream field (required)")
	_ = cmd.MarkFlagRequired("stream")
	_ = cmd.MarkFlagRequired("field")
	return cmd
}

func runPatternList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := s.client.ListRegexPatterns(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list regex patterns")
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	if done, err := printList(list, len(list), "regex patterns"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tPATTERN\tDESCRIPTION")
	for _, p := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.ID, p.Name, p.Pattern, p.Description)
	}
	return nil
}

func runPatternGet(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	p, err := lookupPattern(ctx, s, ref)
	if err != nil {
		return err
	}
	if outputFormat == "crd" {
		spec := openobserve.RegexPatternSpecFromServer(*p)
		spec.ConfigRef = o2types.ConfigReference{Name: crdConfigRef}
		return writeExport([]exportedObject{{kind: kindOf("regex-pattern"), name: p.Name, spec: spec}}, exportOptions{namespace: crdNamespace})
	}
	if printed, err := printAPIObject(p); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nPattern:     %s\nDescription: %s\n", p.ID, p.Name, p.Pattern, p.Description)
	return nil
}

// patternFromFile reads one pattern from raw JSON, or the RegexPattern documents of a CRD file
func patternsFromFile(file string, crd bool) ([]o2types.OpenObserveRegexPatternSpec, error) {
	if !crd {
		body, _, err := readRawObject(file)
		if err != nil {
			return nil, err
		}
		spec := o2types.OpenObserveRegexPatternSpec{Name: rawString(body, "name"), Description: rawString(body, "description"), Pattern: rawString(body, "pattern")}
		if spec.Name == "" || spec.Pattern == "" {
			return nil, fmt.Errorf("%s needs name and pattern", file)
		}
		return []o2types.OpenObserveRegexPatternSpec{spec}, nil
	}
	docs, _, err := readCRDsOf(file, "regex-pattern")
	if err != nil {
		return nil, err
	}
	var out []o2types.OpenObserveRegexPatternSpec
	for _, doc := range docs {
		var obj o2types.OpenObserveRegexPattern
		if err := decodeCRD(doc, &obj); err != nil {
			return nil, err
		}
		if err := requireName(doc, obj.Spec.Name); err != nil {
			return nil, err
		}
		out = append(out, obj.Spec)
	}
	return out, nil
}

func runPatternCreate(file string, crd bool) error {
	specs, err := patternsFromFile(file, crd)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	for _, spec := range specs {
		existing, err := s.client.FindRegexPattern(ctx, s.org, spec.Name)
		if err != nil {
			return enterpriseFail(err, "list regex patterns")
		}
		if existing != nil {
			return fail(errors.New("exists"), fmt.Sprintf("regex pattern '%s' already exists with ID %s (use 'o2 regex-pattern update' or 'o2 apply')", spec.Name, existing.ID))
		}
		created, err := s.client.CreateRegexPattern(ctx, s.org, spec.Name, spec.Description, spec.Pattern)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("create regex pattern '%s'", spec.Name))
		}
		output.PrintSuccess(fmt.Sprintf("Regex pattern '%s' created with ID %s", spec.Name, created.ID))
	}
	return nil
}

func runPatternUpdate(ref, file string, crd bool) error {
	specs, err := patternsFromFile(file, crd)
	if err != nil {
		return err
	}
	if len(specs) != 1 {
		return fmt.Errorf("%s holds %d regex patterns; update one at a time, or use 'o2 apply'", file, len(specs))
	}
	spec := specs[0]
	if ref == "" {
		ref = spec.Name
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	current, err := lookupPattern(ctx, s, ref)
	if err != nil {
		return err
	}
	if spec.Description != current.Description || spec.Name != current.Name {
		output.PrintWarning(fmt.Sprintf("regex pattern '%s': the server keeps its name and description; only the expression changes", current.Name))
	}
	want := *current
	want.Pattern = spec.Pattern
	if err := s.client.UpdateRegexPattern(ctx, s.org, &want); err != nil {
		return enterpriseFail(err, fmt.Sprintf("update regex pattern '%s'", current.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Regex pattern '%s' (ID %s) updated", current.Name, current.ID))
	return nil
}

func runPatternDelete(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	p, err := lookupPattern(ctx, s, ref)
	if err != nil {
		return err
	}
	if err := s.client.DeleteRegexPattern(ctx, s.org, p.ID); err != nil {
		if openobserve.IsRegexPatternInUse(err) {
			return fail(err, fmt.Sprintf("regex pattern '%s' still applies to a stream field; dissociate it first: %s", p.Name, oneLine(err.Error())))
		}
		return enterpriseFail(err, fmt.Sprintf("delete regex pattern '%s'", p.Name))
	}
	output.PrintSuccess(fmt.Sprintf("Regex pattern '%s' (ID %s) deleted", p.Name, p.ID))
	return nil
}

func runPatternAssociations(stream, streamType string) error {
	if err := checkPatternStreamType(streamType); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	// The pattern list checks the server has the feature; an open source stream reads as having no associations.
	if _, err := s.client.ListRegexPatterns(ctx, s.org); err != nil {
		return enterpriseFail(err, "list regex patterns")
	}
	list, found, err := s.client.GetStreamPatternAssociations(ctx, s.org, streamType, stream)
	if err != nil {
		return enterpriseFail(err, "read the stream's pattern associations")
	}
	if !found {
		return fail(errors.New("not found"), fmt.Sprintf("%s stream '%s' not found", streamType, stream))
	}
	if done, err := printList(list, len(list), "pattern associations"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "FIELD\tPATTERN\tPOLICY\tAPPLY_AT\tPATTERN_ID")
	for _, a := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", a.Field, a.PatternName, a.Policy, a.ApplyAt, a.PatternID)
	}
	return nil
}

func runPatternAssociate(ref, stream, streamType, field, policy, applyAt string) error {
	if err := checkPatternStreamType(streamType); err != nil {
		return err
	}
	if !oneOf(policy, "Redact", "Hash", "DropField", "Detect") {
		return fmt.Errorf("unknown --policy '%s'; use Redact, Hash, DropField or Detect", policy)
	}
	if !oneOf(applyAt, "AtIngestion", "AtSearch", "Both") {
		return fmt.Errorf("unknown --apply-at '%s'; use AtIngestion, AtSearch or Both", applyAt)
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	p, err := lookupPattern(ctx, s, ref)
	if err != nil {
		return err
	}
	list, found, err := s.client.GetStreamPatternAssociations(ctx, s.org, streamType, stream)
	if err != nil {
		return enterpriseFail(err, "read the stream's pattern associations")
	}
	if !found {
		return fail(errors.New("not found"), fmt.Sprintf("%s stream '%s' not found; patterns apply only to existing streams", streamType, stream))
	}
	want := openobserve.PatternAssociation{Field: field, PatternName: p.Name, Description: p.Description, Pattern: p.Pattern, PatternID: p.ID, Policy: policy, ApplyAt: applyAt}
	existing := findPatternAssociation(list, field, p.ID)
	var remove []openobserve.PatternAssociation
	switch {
	case existing != nil && existing.Policy == policy && existing.ApplyAt == applyAt:
		output.PrintInfo(fmt.Sprintf("pattern '%s' already applies to field '%s' of %s stream '%s' that way", p.Name, field, streamType, stream))
		return nil
	case existing != nil:
		// The server tells an edit from a duplicate by a remove of the old association with the add of the new one.
		remove = []openobserve.PatternAssociation{*existing}
	}
	if err := s.client.UpdateStreamPatternAssociations(ctx, s.org, streamType, stream, p.ID, []openobserve.PatternAssociation{want}, remove); err != nil {
		return enterpriseFail(err, "update the stream's pattern associations")
	}
	output.PrintSuccess(fmt.Sprintf("Pattern '%s' applies to field '%s' of %s stream '%s' (%s, %s)", p.Name, field, streamType, stream, policy, applyAt))
	return nil
}

func runPatternDissociate(ref, stream, streamType, field string) error {
	if err := checkPatternStreamType(streamType); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	p, err := lookupPattern(ctx, s, ref)
	if err != nil {
		return err
	}
	list, found, err := s.client.GetStreamPatternAssociations(ctx, s.org, streamType, stream)
	if err != nil {
		return enterpriseFail(err, "read the stream's pattern associations")
	}
	existing := findPatternAssociation(list, field, p.ID)
	if !found || existing == nil {
		return fail(errors.New("not found"), fmt.Sprintf("pattern '%s' does not apply to field '%s' of %s stream '%s'", p.Name, field, streamType, stream))
	}
	if err := s.client.UpdateStreamPatternAssociations(ctx, s.org, streamType, stream, p.ID, nil, []openobserve.PatternAssociation{*existing}); err != nil {
		return enterpriseFail(err, "update the stream's pattern associations")
	}
	output.PrintSuccess(fmt.Sprintf("Pattern '%s' no longer applies to field '%s' of %s stream '%s'", p.Name, field, streamType, stream))
	return nil
}

func checkPatternStreamType(t string) error {
	if !oneOf(t, patternAssociationTypes...) {
		return fmt.Errorf("unknown stream type '%s'; patterns apply to logs, metrics or traces", t)
	}
	return nil
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// lookupPattern finds a pattern by ID or name from the list, which sees patterns the server's registry has not loaded yet
func lookupPattern(ctx context.Context, s *session, ref string) (*openobserve.RegexPattern, error) {
	list, err := s.client.ListRegexPatterns(ctx, s.org)
	if err != nil {
		return nil, enterpriseFail(err, "list regex patterns")
	}
	for i := range list {
		if list[i].ID == ref || list[i].Name == ref {
			return &list[i], nil
		}
	}
	return nil, fail(errors.New("not found"), fmt.Sprintf("regex pattern '%s' not found", ref))
}

func findPatternAssociation(list []openobserve.PatternAssociation, field, patternID string) *openobserve.PatternAssociation {
	for i := range list {
		if list[i].Field == field && list[i].PatternID == patternID {
			return &list[i]
		}
	}
	return nil
}

// regexPatterns exports the organization's patterns, or the one named or numbered only
func (e *exporter) regexPatterns(only string) ([]exportedObject, error) {
	list, err := e.client.ListRegexPatterns(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("regex patterns", err)
	}
	var out []exportedObject
	for _, p := range list {
		if (only != "" && p.ID != only && p.Name != only) || !e.keep(p.Name) {
			continue
		}
		spec := openobserve.RegexPatternSpecFromServer(p)
		spec.ConfigRef = e.configRef()
		out = append(out, exportedObject{kind: kindOf("regex-pattern"), name: p.Name, key: p.Name, spec: spec})
	}
	return out, nil
}

// streamPatternAssociations exports one CR per association, read from the stream lists; --name-prefix filters by stream
func (e *exporter) streamPatternAssociations() ([]exportedObject, error) {
	patterns, err := e.client.ListRegexPatterns(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("pattern associations", err)
	}
	// Without patterns nothing can be associated, so the stream lists are not read.
	if len(patterns) == 0 {
		return nil, nil
	}
	names := map[string]string{}
	refs := map[string]string{}
	for _, p := range patterns {
		names[p.ID] = p.Name
		if e.exporting("regex-pattern") && e.keep(p.Name) {
			refs[p.ID] = e.resourceName("regex-pattern", p.Name)
		}
	}
	var out []exportedObject
	for _, t := range patternAssociationTypes {
		list, err := e.client.ListStreamPatternAssociations(e.ctx, e.org, t)
		if err != nil {
			return nil, err
		}
		for _, sa := range list {
			if !e.keep(sa.StreamName) {
				continue
			}
			specs := openobserve.StreamPatternAssociationSpecsFromServer(sa, func(id string) string { return refs[id] })
			for i, spec := range specs {
				spec.ConfigRef = e.configRef()
				pattern := names[sa.Associations[i].PatternID]
				if pattern == "" {
					pattern = sa.Associations[i].PatternID
				}
				out = append(out, exportedObject{kind: kindOf("stream-pattern-association"), name: sa.StreamName + "-" + spec.Field + "-" + pattern, spec: spec})
			}
		}
	}
	return out, nil
}

func (p *planner) planRegexPattern(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveRegexPattern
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
	plan := &objectPlan{label: "regex-pattern/" + spec.Name, prefix: "spec", create: func(ctx context.Context) error {
		_, err := p.client.CreateRegexPattern(ctx, org, spec.Name, spec.Description, spec.Pattern)
		return err
	}}
	current, err := p.client.FindRegexPattern(p.ctx, org, spec.Name)
	if err != nil || current == nil {
		return plan, err
	}
	plan.exists = true
	if spec.Description != current.Description {
		output.PrintWarning(fmt.Sprintf("%s: the server keeps a pattern's description, so spec.description is not applied", doc.source))
	}
	plan.diffs, err = compareSpecs(spec, openobserve.RegexPatternSpecFromServer(*current), compareRules{ignore: map[string]bool{"description": true}})
	plan.update = func(ctx context.Context) error {
		want := *current
		want.Pattern = spec.Pattern
		return p.client.UpdateRegexPattern(ctx, org, &want)
	}
	return plan, err
}

// patternRefID resolves an association's patternRef through the RegexPattern document of the files to the server's pattern
func (p *planner) patternRefID(org string, spec *o2types.OpenObserveStreamPatternAssociationSpec) (*openobserve.RegexPattern, error) {
	if spec.PatternRef == "" {
		if spec.PatternID == "" {
			return nil, errors.New("give patternRef or patternId")
		}
		got, err := p.client.GetRegexPattern(p.ctx, org, spec.PatternID)
		if err == nil && got == nil {
			err = fmt.Errorf("regex pattern %s does not exist", spec.PatternID)
		}
		return got, err
	}
	var pattern o2types.OpenObserveRegexPattern
	ok, err := p.refs.namedDoc("regex-pattern", spec.PatternRef, &pattern)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("patternRef %q names no RegexPattern resource in the files; give the patternId instead", spec.PatternRef)
	}
	got, err := p.client.FindRegexPattern(p.ctx, org, pattern.Spec.Name)
	if err == nil && got == nil {
		err = fmt.Errorf("patternRef %q: regex pattern '%s' is not on the server yet", spec.PatternRef, pattern.Spec.Name)
	}
	return got, err
}

func (p *planner) planStreamPatternAssociation(doc manifestDoc) (*objectPlan, error) {
	var obj o2types.OpenObserveStreamPatternAssociation
	if err := decodeCRD(doc, &obj); err != nil {
		return nil, err
	}
	spec := obj.Spec
	if spec.StreamName == "" || spec.Field == "" {
		return nil, errors.New("the stream-pattern-association needs streamName and field")
	}
	org, err := p.org(spec.Org)
	if err != nil {
		return nil, err
	}
	pattern, err := p.patternRefID(org, &spec)
	if err != nil {
		return nil, err
	}
	streamType := orDefaultString(spec.StreamType, "logs")
	list, found, err := p.client.GetStreamPatternAssociations(p.ctx, org, streamType, spec.StreamName)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, fmt.Errorf("%s stream '%s' does not exist; patterns apply only to existing streams", streamType, spec.StreamName)
	}
	want := openobserve.PatternAssociation{Field: spec.Field, PatternName: pattern.Name, Description: pattern.Description, Pattern: pattern.Pattern,
		PatternID: pattern.ID, Policy: spec.Policy, ApplyAt: orDefaultString(spec.ApplyAt, "AtIngestion")}
	plan := &objectPlan{label: fmt.Sprintf("stream-pattern-association/%s/%s/%s", spec.StreamName, spec.Field, pattern.Name), prefix: "spec",
		create: func(ctx context.Context) error {
			return p.client.UpdateStreamPatternAssociations(ctx, org, streamType, spec.StreamName, pattern.ID, []openobserve.PatternAssociation{want}, nil)
		}}
	existing := findPatternAssociation(list, spec.Field, pattern.ID)
	if existing == nil {
		return plan, nil
	}
	plan.exists = true
	file := map[string]interface{}{"policy": want.Policy, "applyAt": want.ApplyAt}
	server := map[string]interface{}{"policy": existing.Policy, "applyAt": orDefaultString(existing.ApplyAt, "AtIngestion")}
	plan.diffs = compareValues(file, server, compareRules{})
	plan.update = func(ctx context.Context) error {
		return p.client.UpdateStreamPatternAssociations(ctx, org, streamType, spec.StreamName, pattern.ID,
			[]openobserve.PatternAssociation{want}, []openobserve.PatternAssociation{*existing})
	}
	return plan, nil
}

func orDefaultString(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
