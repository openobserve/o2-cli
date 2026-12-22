package commands

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	neturl "net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/openobserve/o2-cli/v2/internal/output"
	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// passwordVisibility is the visibility of a page published behind a password
const passwordVisibility = "password"

// statusPageReadOnly is why apply and diff skip status page and custom domain documents: only the operator writes them
const statusPageReadOnly = "status pages are managed by the o2-k8s-operator; the o2 CLI reads them only"

// statusPageOnlyKeys are raw fields no other kind's body has, by which apply tells a page file in order to skip it
var statusPageOnlyKeys = []string{"visibility", "noindex", "show_uptime_percent", "show_timeline_bars", "show_response_time",
	"confirm_failures", "confirm_recovery", "confirm_after_secs", "brand_name", "accent_color", "logo_img", "favicon_img", "password_set"}

// statusSlugPattern is a slug that is one path segment, so the public URL built from it keeps its shape
var statusSlugPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,127}$`)

// errStatusPageReadOnly is the plan error of a status page document, a second guard behind skipStatusPageDocs
var errStatusPageReadOnly = errors.New(statusPageReadOnly + " (list, get, export)")

var _ = registerCommand("", newStatusPageCmd)

var _ = registerCRDKind(crdKind{kind: "StatusPage", name: "status-page", plural: "status-pages", order: 1250, defaultExport: true,
	collect: func(e *exporter) ([]exportedObject, error) { return e.statusPages("") },
	plan:    planStatusPageReadOnly, planRaw: planStatusPageReadOnly, rawMatch: isStatusPageBody})

// statusPageView is a page in the admin API's shape, as get -o json prints it
type statusPageView struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Slug              string `json:"slug"`
	Description       string `json:"description,omitempty"`
	Visibility        int    `json:"visibility"`
	PasswordSet       bool   `json:"password_set"`
	Noindex           bool   `json:"noindex"`
	ShowUptimePercent bool   `json:"show_uptime_percent"`
	ShowTimelineBars  bool   `json:"show_timeline_bars"`
	ShowResponseTime  bool   `json:"show_response_time"`
	ConfirmFailures   int    `json:"confirm_failures"`
	ConfirmRecovery   int    `json:"confirm_recovery"`
	ConfirmAfterSecs  *int64 `json:"confirm_after_secs,omitempty"`
	BrandName         string `json:"brand_name,omitempty"`
	AccentColor       string `json:"accent_color,omitempty"`
	LogoImg           string `json:"logo_img,omitempty"`
	FaviconImg        string `json:"favicon_img,omitempty"`
	// Components is nil only in a list, which has none; a read of one page always shows them, an empty list as []
	Components *[]statusComponentView `json:"components,omitempty"`
}

// statusComponentView is a component in the admin API's shape, with the names of its checks
type statusComponentView struct {
	ID          string   `json:"id,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	CheckIDs    []string `json:"check_ids"`
	CheckNames  []string `json:"check_names,omitempty"`
}

func newStatusPageCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "status-page",
		Aliases: []string{"status-pages"},
		Short:   "Read status pages and their custom domains; the o2-k8s-operator writes them",
		Long:    longStatusPage,
	}
	cmd.AddCommand(newStatusPageListCmd(), newStatusPageGetCmd(), newStatusPageDomainCmd())
	return cmd
}

func newStatusPageListCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "list",
		Short:   "List status pages, without their components",
		Example: "  o2 status-page list -o json",
		Args:    cobra.NoArgs,
		RunE:    func(cmd *cobra.Command, args []string) error { return runStatusPageList() },
	}
}

func newStatusPageGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <name-or-id>",
		Short: "Show a status page with its components and the checks behind them",
		Long: `Show a status page, given by name or ID, with its components and the names of
their synthetic checks. The password is never shown, only whether one is set.
With -o crd it is printed as the StatusPage CRD for the o2-k8s-operator, which
writes status pages; the o2 CLI does not apply it. Its components name their
checks by ID, and a password page keeps visibility password and names a Secret
<page>-<hash of its ID>-password, labelled
openobserve.ai/status-page-password=true, to create before the operator applies
it. A page whose list entry and read disagree on its visibility or password is
refused, as is a page given by name that is renamed while it is read.`,
		Example: `  o2 status-page get "Acme status"
  o2 status-page get 2zL9uP0mTjYk2b8m3pQf1xWvR7a -o crd`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runStatusPageGet(args[0]) },
	}
}

func runStatusPageList() error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	list, err := statusAPI(s.client).ListStatusPages(ctx, s.org)
	if err != nil {
		return enterpriseFail(err, "list status pages")
	}
	sort.SliceStable(list, func(i, j int) bool { return strings.ToLower(list[i].Name) < strings.ToLower(list[j].Name) })
	views := make([]statusPageView, 0, len(list))
	for i := range list {
		views = append(views, statusPageViewOf(&list[i], nil, false))
	}
	if done, err := printList(views, len(views), "status pages"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	defer w.Flush()
	fmt.Fprintln(w, "ID\tNAME\tVISIBILITY\tPASSWORD\tSLUG")
	for _, p := range list {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", p.ID, p.Name, p.Visibility, setText(p.PasswordSet), p.Slug)
	}
	return nil
}

func runStatusPageGet(ref string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	if outputFormat == "crd" {
		e, err := newExporter(ctx, exportOptions{configRef: crdConfigRef, namespace: crdNamespace})
		if err != nil {
			return err
		}
		page, err := lookupStatusPage(ctx, e.client, e.org, ref)
		if err != nil {
			return err
		}
		objs, err := e.statusPages(page.ID)
		if err != nil {
			return enterpriseFail(err, fmt.Sprintf("export status page '%s'", ref))
		}
		if len(objs) == 0 {
			return fail(errors.New("not found"), fmt.Sprintf("status page '%s' not found; it was deleted while it was read", ref))
		}
		// The export reads the page again, so a page found by name must still have it there.
		if ref != page.ID {
			if err := checkStillNamed(&openobserve.StatusPage{ID: page.ID, Name: objs[0].name}, ref); err != nil {
				return err
			}
		}
		return writeExport(objs, exportOptions{namespace: crdNamespace, names: e.opts.names})
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	page, err := lookupStatusPage(ctx, s.client, s.org, ref)
	if err != nil {
		return err
	}
	view := statusPageViewOf(page, checkNames(ctx, s.client, s.org), true)
	if printed, err := printAPIObject(view); printed || err != nil {
		return err
	}
	fmt.Fprintf(output.Stdout, "ID:          %s\nName:        %s\nVisibility:  %s\nPassword:    %s\nSlug:        %s\n",
		page.ID, page.Name, page.Visibility, setText(page.PasswordSet), page.Slug)
	if page.Visibility != "draft" {
		if u, ok := statusPageURL(s.client, page.Slug); ok {
			fmt.Fprintf(output.Stdout, "Public URL:  %s\n", u)
		} else {
			fmt.Fprintln(output.Stdout, "Public URL:  (not shown: the slug is not one path segment of letters, digits, _ and -)")
		}
	}
	if len(*view.Components) == 0 {
		fmt.Fprintln(output.Stdout, "Components:  -")
		return nil
	}
	fmt.Fprintln(output.Stdout, "Components:")
	for _, c := range *view.Components {
		fmt.Fprintf(output.Stdout, "  %s: %s\n", c.Name, sortedJoin(c.CheckNames))
	}
	return nil
}

// lookupStatusPage finds a page by ID, else by name, and reads it with its components; a read that disagrees with the list is refused
func lookupStatusPage(ctx context.Context, client *openobserve.Client, org, ref string) (*openobserve.StatusPage, error) {
	list, err := statusAPI(client).ListStatusPages(ctx, org)
	if err != nil {
		return nil, enterpriseFail(err, "list status pages")
	}
	var named []openobserve.StatusPage
	matchedID := false
	for _, p := range list {
		if p.ID == ref {
			named, matchedID = []openobserve.StatusPage{p}, true
			break
		}
		if p.Name == ref {
			named = append(named, p)
		}
	}
	switch len(named) {
	case 0:
		return nil, fail(errors.New("not found"), fmt.Sprintf("status page '%s' not found", ref))
	case 1:
	default:
		return nil, fmt.Errorf("%d status pages are named '%s'; give the page's ID", len(named), ref)
	}
	page, err := readStatusPageSnapshot(ctx, client, org, named[0].ID)
	if err != nil {
		return nil, enterpriseFail(err, fmt.Sprintf("read status page '%s'", ref))
	}
	if !matchedID {
		if err := checkStillNamed(page, ref); err != nil {
			return nil, err
		}
	}
	if err := checkListedProtection(named[0], page); err != nil {
		return nil, err
	}
	return page, nil
}

// checkListedProtection refuses a page whose list entry and read disagree on its visibility or password, since either may be stale
func checkListedProtection(listed openobserve.StatusPage, read *openobserve.StatusPage) error {
	if listed.Visibility == read.Visibility && listed.PasswordSet == read.PasswordSet {
		return nil
	}
	return fmt.Errorf("OpenObserve lists status page %s as %s with password %s but reads it as %s with password %s; either may be stale, so run the command again",
		read.ID, listed.Visibility, setText(listed.PasswordSet), read.Visibility, setText(read.PasswordSet))
}

// checkStillNamed refuses a page found by name whose read shows another name, since a rename in between makes it another page
func checkStillNamed(page *openobserve.StatusPage, name string) error {
	if page.Name == name {
		return nil
	}
	return fmt.Errorf("status page %s was renamed from '%s' to '%s' while it was read; run the command again, or give the page's ID",
		page.ID, name, page.Name)
}

// statusPageViewOf is a page in the admin API's shape, with its components when detailed; names maps check IDs to names, and nil leaves them out
func statusPageViewOf(p *openobserve.StatusPage, names map[string]string, detailed bool) statusPageView {
	v := statusPageView{ID: p.ID, Name: p.Name, Slug: p.Slug, Description: p.Description, Visibility: visibilityNumber(p.Visibility),
		PasswordSet: p.PasswordSet, Noindex: p.Noindex, ShowUptimePercent: p.ShowUptimePercent, ShowTimelineBars: p.ShowTimelineBars,
		ShowResponseTime: p.ShowResponseTime, ConfirmFailures: p.ConfirmFailures, ConfirmRecovery: p.ConfirmRecovery,
		ConfirmAfterSecs: p.ConfirmAfterSecs, BrandName: p.BrandName, AccentColor: p.AccentColor, LogoImg: p.LogoImg, FaviconImg: p.FaviconImg}
	if !detailed {
		return v
	}
	comps := []statusComponentView{}
	for _, c := range p.Components {
		cv := statusComponentView{ID: c.ID, Name: c.Name, Description: c.Description, CheckIDs: nonNil(c.CheckIDs)}
		if names != nil {
			for _, id := range c.CheckIDs {
				cv.CheckNames = append(cv.CheckNames, orDefaultString(names[id], id))
			}
		}
		comps = append(comps, cv)
	}
	v.Components = &comps
	return v
}

// visibilityNumber is a visibility name as the API's number
func visibilityNumber(name string) int {
	for i := 0; ; i++ {
		v := openobserve.StatusPageVisibility(i)
		if v == name || strings.HasPrefix(v, "unknown(") {
			return i
		}
	}
}

// checkNames maps the organization's synthetic check IDs to their names; a failed read leaves the IDs to show
func checkNames(ctx context.Context, client *openobserve.Client, org string) map[string]string {
	names := map[string]string{}
	list, err := client.ListSyntheticChecks(ctx, org, "")
	if err != nil {
		output.PrintWarning(fmt.Sprintf("showing check IDs: the synthetic checks could not be read (%s)", oneLine(err.Error())))
		return names
	}
	for _, c := range list {
		names[c.ID] = c.Name
	}
	return names
}

// statusPageURL is where a published page is served, on the endpoint without its credentials; false when the slug or endpoint
// cannot make a URL of that shape
func statusPageURL(client *openobserve.Client, slug string) (string, bool) {
	if !statusSlugPattern.MatchString(slug) {
		return "", false
	}
	u, err := neturl.Parse(shownEndpoint(client.BaseURL))
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	u.Path, u.RawPath = strings.TrimRight(u.Path, "/")+"/status/"+slug, ""
	return u.String(), true
}

// setText shows whether a password is set, never the password
func setText(set bool) string {
	if set {
		return "(set)"
	}
	return "-"
}

// isStatusPageBody tells a raw status page by the fields only a page has, a list of components among them
func isStatusPageBody(obj map[string]interface{}) bool {
	for _, k := range statusPageOnlyKeys {
		if _, ok := obj[k]; ok {
			return true
		}
	}
	_, isList := obj["components"].([]interface{})
	return isList
}

// planStatusPageReadOnly is the plan of a status page or custom domain document, which apply and diff skip
func planStatusPageReadOnly(_ *planner, _ manifestDoc) (*objectPlan, error) {
	return nil, errStatusPageReadOnly
}

// skipStatusPageDocs drops the status page and custom domain documents with a warning for each, so the rest of an export still applies
func skipStatusPageDocs(docs []manifestDoc) ([]manifestDoc, int) {
	kept := make([]manifestDoc, 0, len(docs))
	for _, doc := range docs {
		if doc.kind.name != "status-page" && doc.kind.name != "status-page-domain" {
			kept = append(kept, doc)
			continue
		}
		output.PrintWarning(fmt.Sprintf("%s: skipped %s %s: %s", doc.source, doc.kind.kind, statusDocName(doc), statusPageReadOnly))
	}
	return kept, len(docs) - len(kept)
}

// statusDocName is a skipped document's metadata.name, or its raw name or domain, quoted when it holds a control character
func statusDocName(doc manifestDoc) string {
	name, _ := docMeta(doc)
	if !doc.crd {
		var body struct {
			Name   string `json:"name"`
			Domain string `json:"domain"`
		}
		if json.Unmarshal(doc.raw, &body) == nil {
			name = orDefaultString(body.Name, body.Domain)
		}
	}
	if name == "" || strings.ContainsFunc(name, unicode.IsControl) {
		return strconv.Quote(name)
	}
	return name
}

// withIDSuffix is a Kubernetes name of base with a hash of a server ID, so it names one object whatever else is exported
func withIDSuffix(base, id string) string {
	sum := sha256.Sum256([]byte(id))
	suffix := "-" + hex.EncodeToString(sum[:4])
	return strings.TrimRight(base[:min(len(base), 63-len(suffix))], "-") + suffix
}

// statusPageResourceNames gives every listed page a metadata.name that depends on the set of pages, never on the listing order:
// a name another page also maps to takes the page's ID, and a name still shared goes to a page's own name first, then by ID.
func statusPageResourceNames(kind crdKind, list []openobserve.StatusPage) map[string]string {
	bases := map[string]int{}
	for _, p := range list {
		bases[crdResourceName(kind, p.Name)]++
	}
	type candidate struct {
		id, name string
		derived  bool
	}
	cands := make([]candidate, 0, len(list))
	for _, p := range list {
		c := candidate{id: p.ID, name: crdResourceName(kind, p.Name)}
		if bases[c.name] > 1 {
			c.name, c.derived = withIDSuffix(c.name, p.ID), true
		}
		cands = append(cands, c)
	}
	sort.Slice(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.name != b.name {
			return a.name < b.name
		}
		if a.derived != b.derived {
			return !a.derived
		}
		return a.id < b.id
	})
	used, out := map[string]bool{}, map[string]string{}
	for _, c := range cands {
		name := c.name
		for i := 2; used[name]; i++ {
			suffix := fmt.Sprintf("-%d", i)
			name = strings.TrimRight(c.name[:min(len(c.name), 63-len(suffix))], "-") + suffix
		}
		used[name] = true
		out[c.id] = name
	}
	return out
}

// statusPages exports the organization's pages with their components, or the one whose ID is only
func (e *exporter) statusPages(only string) ([]exportedObject, error) {
	list, err := statusAPI(e.client).ListStatusPages(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("status pages", err)
	}
	kind := kindOf("status-page")
	ids := map[string][]string{}
	for _, p := range list {
		ids[p.Name] = append(ids[p.Name], p.ID)
	}
	resources := statusPageResourceNames(kind, list)
	if e.statusPageRefs == nil {
		e.statusPageRefs = map[string]string{}
	}
	if only == "" {
		e.statusPagesExported = map[string]bool{}
	}
	var out []exportedObject
	for _, item := range list {
		if (only != "" && item.ID != only) || !e.keep(item.Name) {
			continue
		}
		page, err := readStatusPageSnapshot(e.ctx, e.client, e.org, item.ID)
		if err != nil {
			return nil, fmt.Errorf("reading status page '%s': %w", item.Name, err)
		}
		// The filter and the name checks used the listed name, so a page renamed since would be exported unchecked.
		if page.Name != item.Name {
			return nil, fmt.Errorf("status page %s was renamed from '%s' to '%s' during the export; export again", page.ID, item.Name, page.Name)
		}
		// A stale read could show a password page as public, and its export would publish the page wherever it is applied.
		if err := checkListedProtection(item, page); err != nil {
			return nil, err
		}
		if n := len(ids[item.Name]); n > 1 {
			output.PrintWarning(fmt.Sprintf("%d status pages are named '%s' (IDs %s), and a page is matched by name when it is applied: rename all but one before applying this export",
				n, item.Name, strings.Join(ids[item.Name], ", ")))
		}
		spec, notes := openobserve.StatusPageSpecFromServer(page)
		switch isPassword := page.Visibility == passwordVisibility; {
		case isPassword != (spec.Visibility == passwordVisibility):
			return nil, fmt.Errorf("status page %s is a %s page but would be exported as %s; nothing was exported", page.ID, page.Visibility, orDefaultString(spec.Visibility, "draft"))
		case isPassword && spec.PasswordSecretRef == nil:
			return nil, fmt.Errorf("status page %s is a password page but its export names no passwordSecretRef; nothing was exported", page.ID)
		}
		spec.ConfigRef = e.configRef()
		name := e.names().namedAs(kind, page.ID, resources[page.ID])
		if e.statusPagesExported != nil {
			e.statusPagesExported[page.ID] = true
		}
		if len(ids[item.Name]) == 1 {
			e.statusPageRefs[page.ID] = name
		}
		if spec.PasswordSecretRef != nil {
			output.PrintWarning(fmt.Sprintf("status page '%s' has a password, which OpenObserve never returns: create Secret %s with key password and label %s=true before the operator applies it",
				page.Name, spec.PasswordSecretRef.Name, o2types.StatusPagePasswordLabel))
		}
		out = append(out, exportedObject{kind: kindOf("status-page"), name: page.Name, key: page.ID, spec: spec, notes: notes})
	}
	return out, nil
}
