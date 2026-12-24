package commands

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/config"
	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// applyTimeout bounds a whole apply or diff run
const applyTimeout = 30 * time.Minute

// objectPlan is what applying one document would do to the server
type objectPlan struct {
	label  string
	exists bool
	diffs  []fieldDiff
	// prefix is put before field paths when they are shown, "spec" for a CRD
	prefix string
	create func(ctx context.Context) error
	update func(ctx context.Context) error
	// secrets are credential values the writes carry, removed from the errors they return
	secrets []string
}

// Format prints a plan with every verb, %#v included, as its label and counts, so a printed plan never holds a credential it carries.
func (p objectPlan) Format(f fmt.State, _ rune) {
	fmt.Fprintf(f, "objectPlan{label: %q, exists: %t, diffs: %d, secrets: %d withheld}", p.label, p.exists, len(p.diffs), len(p.secrets))
}

// planner resolves documents against the server: their organization, the stored object and the differences
type planner struct {
	ctx    context.Context
	client *openobserve.Client
	prof   *config.Profile
	orgs   map[string]string
	// orgErrs remembers organizations that failed to resolve, so each is asked about once
	orgErrs map[string]error
	// refs are the Alert resources and Secrets of the files, which composites, SLOs and synthetics refer to
	refs *manifestRefs
}

func newApplyCmd() *cobra.Command {
	var files []string
	var crd, dryRun, yes bool
	cmd := &cobra.Command{
		Use:   "apply",
		Short: "Create or update objects from files, leaving unchanged ones alone",
		Long:  longApply,
		Example: `  o2 apply -f ./crds --crd
  o2 apply -f ./crds --crd --dry-run
  o2 apply -f alert.json -f dashboard.json
  o2 export --kind alert | o2 apply -f - --crd --org staging`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runApply(files, crd, dryRun, yes)
		},
	}
	cmd.Flags().StringSliceVarP(&files, "file", "f", nil, "file or directory to apply, repeatable; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read Kubernetes CRD YAML (multi-document) instead of raw API JSON")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "only print what would be created and updated, and the fields that would change")
	addYesFlag(cmd, &yes, "creating or updating kinds that change the whole organization")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newDiffCmd() *cobra.Command {
	var files []string
	var crd bool
	cmd := &cobra.Command{
		Use:   "diff",
		Short: "Compare objects in files with the server, field by field",
		Long:  longDiff,
		Example: `  o2 diff -f ./crds --crd
  o2 diff -f alert.json
  o2 export --kind dashboard --folder Team | o2 diff -f - --crd --org staging`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{errorExitCodeAnnotation: "2"},
		RunE: func(cmd *cobra.Command, args []string) error {
			changed, err := runDiff(files, crd)
			if err != nil {
				return &exitError{code: 2, err: err}
			}
			if changed {
				return &exitError{code: 1, err: errors.New("the files differ from the server"), silent: true}
			}
			return nil
		},
	}
	cmd.Flags().StringSliceVarP(&files, "file", "f", nil, "file or directory to compare, repeatable; - reads stdin (required)")
	cmd.Flags().BoolVar(&crd, "crd", false, "read Kubernetes CRD YAML (multi-document) instead of raw API JSON")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}

func newPlanner(ctx context.Context) (*planner, error) {
	prof, err := loadProfile()
	if err != nil {
		return nil, err
	}
	return &planner{ctx: ctx, client: newClient(prof).WithContext(ctx), prof: prof, orgs: map[string]string{}, orgErrs: map[string]error{}}, nil
}

// orgName is the organization name a document goes to before it is resolved: --org, then the document's own, then the profile's
func (p *planner) orgName(docOrg string) string {
	name := p.prof.Organization
	if docOrg != "" {
		name = docOrg
	}
	if orgOverride != "" {
		name = orgOverride
	}
	return name
}

// org resolves the organization of a document: --org, then the document's own, then the profile's
func (p *planner) org(docOrg string) (string, error) {
	name := p.orgName(docOrg)
	if id, ok := p.orgs[name]; ok {
		return id, nil
	}
	if err, ok := p.orgErrs[name]; ok {
		return "", err
	}
	id, err := resolveOrg(p.ctx, p.client, name)
	if err != nil {
		p.orgErrs[name] = fmt.Errorf("failed to resolve organization '%s': %w", name, err)
		return "", p.orgErrs[name]
	}
	p.orgs[name] = id
	return id, nil
}

func runApply(files []string, crd, dryRun, yes bool) error {
	docs, refs, err := loadApplyDocs(files, crd)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), applyTimeout)
	defer cancel()
	p, err := newPlanner(ctx)
	if err != nil {
		return err
	}
	p.refs = refs
	if err := p.checkDestinationTargets(docs); err != nil {
		return err
	}
	guard := !dryRun && !yes
	if guard {
		if err := confirmOrgWide(p, docs); err != nil {
			return err
		}
	}
	failed := 0
	for _, doc := range docs {
		if err := applyOne(ctx, p, doc, dryRun, guard && doc.kind.orgWide); err != nil {
			output.PrintError(fmt.Sprintf("%s: %v", doc.source, err))
			failed++
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d objects could not be applied", failed, len(docs))
	}
	return nil
}

// applyOne plans one document and, unless dryRun, creates or updates it; unconfirmed refuses any write, which --yes would have confirmed
func applyOne(ctx context.Context, p *planner, doc manifestDoc, dryRun, unconfirmed bool) error {
	plan, err := p.plan(doc)
	if err != nil {
		return err
	}
	if unconfirmed && (!plan.exists || len(plan.diffs) > 0) {
		return requireYes(false, fmt.Sprintf("%s changed on the server after the check, and applying it changes the whole organization", plan.label))
	}
	switch {
	case !plan.exists && dryRun:
		fmt.Fprintf(output.Stdout, "would create %s\n", plan.label)
	case !plan.exists:
		if err := plan.create(ctx); err != nil {
			return fmt.Errorf("failed to create %s: %w", plan.label, scrubbedError{err: err, secrets: plan.secrets})
		}
		fmt.Fprintf(output.Stdout, "created %s\n", plan.label)
	case len(plan.diffs) == 0:
		fmt.Fprintf(output.Stdout, "unchanged %s\n", plan.label)
	case dryRun:
		fmt.Fprintf(output.Stdout, "would update %s\n", plan.label)
		printDiffs(plan)
	default:
		if err := plan.update(ctx); err != nil {
			return fmt.Errorf("failed to update %s: %w", plan.label, scrubbedError{err: err, secrets: plan.secrets})
		}
		fmt.Fprintf(output.Stdout, "updated %s (%s)\n", plan.label, plural(len(plan.diffs), "field"))
	}
	return nil
}

// confirmOrgWide plans the org-wide documents and refuses, before any write, when one would be created or updated
func confirmOrgWide(p *planner, docs []manifestDoc) error {
	var changes []string
	for _, doc := range docs {
		if !doc.kind.orgWide {
			continue
		}
		plan, err := p.plan(doc)
		if err != nil {
			return fmt.Errorf("%s: %w", doc.source, err)
		}
		if !plan.exists || len(plan.diffs) > 0 {
			changes = append(changes, plan.label)
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return requireYes(false, fmt.Sprintf("applying %s changes the whole organization", strings.Join(changes, ", ")))
}

// runDiff prints the differences of every document and reports whether any differs or is missing
func runDiff(files []string, crd bool) (bool, error) {
	docs, refs, err := loadApplyDocs(files, crd)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), applyTimeout)
	defer cancel()
	p, err := newPlanner(ctx)
	if err != nil {
		return false, err
	}
	p.refs = refs
	if err := p.checkDestinationTargets(docs); err != nil {
		return false, err
	}
	changed, failed := false, 0
	for _, doc := range docs {
		plan, err := p.plan(doc)
		switch {
		case err != nil:
			output.PrintError(fmt.Sprintf("%s: %v", doc.source, err))
			failed++
		case !plan.exists:
			fmt.Fprintf(output.Stdout, "%s: not on the server\n", plan.label)
			changed = true
		case len(plan.diffs) == 0:
			fmt.Fprintf(output.Stdout, "%s: no differences\n", plan.label)
		default:
			fmt.Fprintf(output.Stdout, "%s: %s\n", plan.label, plural(len(plan.diffs), "difference"))
			printDiffs(plan)
			changed = true
		}
	}
	if failed > 0 {
		return changed, fmt.Errorf("%d of %d objects could not be compared", failed, len(docs))
	}
	return changed, nil
}

// loadApplyDocs reads the documents to apply or compare, setting aside the Secrets they refer to and skipping status pages
func loadApplyDocs(files []string, crd bool) ([]manifestDoc, *manifestRefs, error) {
	docs, err := loadManifests(files, crd)
	if err != nil {
		return nil, nil, err
	}
	refs, docs, err := collectRefs(docs)
	if err != nil {
		return nil, nil, err
	}
	if err := checkHeadersFrom(docs, refs); err != nil {
		return nil, nil, err
	}
	docs, skipped := skipStatusPageDocs(docs)
	switch {
	case len(docs) == 0 && skipped > 0:
		return nil, nil, fmt.Errorf("%s hold only status pages, custom domains or Secrets, none of which the o2 CLI writes; nothing to apply", strings.Join(files, ", "))
	case len(docs) == 0:
		return nil, nil, fmt.Errorf("%s hold only Secrets; nothing to apply", strings.Join(files, ", "))
	}
	return docs, refs, nil
}

func printDiffs(plan *objectPlan) {
	for _, d := range plan.diffs {
		fmt.Fprintf(output.Stdout, "  ~ %s\n", formatDiff(plan.prefix, d))
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// plan resolves one document against the server, its references seen from the document's namespace
func (p *planner) plan(doc manifestDoc) (*objectPlan, error) {
	scoped := *p
	scoped.refs = p.refs.in(docNamespace(doc))
	return scoped.planScoped(doc)
}

// planScoped resolves one document with a planner whose references are already scoped to it
func (p *planner) planScoped(doc manifestDoc) (*objectPlan, error) {
	if doc.crd {
		switch doc.kind.name {
		case "stream":
			return p.planStream(doc)
		case "saved-view":
			return p.planSavedView(doc)
		case "template":
			return p.planTemplate(doc)
		case "destination":
			return p.planDestination(doc)
		case "function":
			return p.planFunction(doc)
		case "folder":
			return p.planFolder(doc)
		case "alert":
			return p.planAlert(doc)
		case "composite-alert":
			return p.planCompositeAlert(doc)
		case "slo":
			return p.planSLO(doc)
		case "synthetic":
			return p.planSynthetic(doc)
		case "pipeline":
			return p.planPipeline(doc)
		default:
			if doc.kind.plan != nil {
				return doc.kind.plan(p, doc)
			}
			return p.planDashboard(doc)
		}
	}
	switch doc.kind.name {
	case "composite-alert":
		return p.planCompositeAlertRaw(doc)
	case "slo":
		return p.planSLORaw(doc)
	case "synthetic":
		return p.planSyntheticRaw(doc)
	case "template":
		return p.planTemplateRaw(doc)
	case "destination":
		return p.planDestinationRaw(doc)
	case "function":
		return p.planFunctionRaw(doc)
	case "alert":
		return p.planAlertRaw(doc)
	case "pipeline":
		return p.planPipelineRaw(doc)
	default:
		if doc.kind.planRaw != nil {
			return doc.kind.planRaw(p, doc)
		}
		if doc.kind.plan != nil {
			return nil, fmt.Errorf("%s files are applied only as CRDs; pass --crd", doc.kind.name)
		}
		return p.planDashboardRaw(doc)
	}
}

// findNamed returns the item of list whose name is name, ignoring case when fold is set
func findNamed(list []map[string]interface{}, name string, fold bool) map[string]interface{} {
	for _, item := range list {
		n, _ := item["name"].(string)
		if n == name || (fold && strings.EqualFold(n, name)) {
			return item
		}
	}
	return nil
}
