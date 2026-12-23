package commands

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
)

// A claim belongs to one deployment, so applying another server's export would start a second claim; it is exported only when named.
var _ = registerCRDKind(crdKind{kind: "StatusPageDomain", name: "status-page-domain", plural: "status-page-domains", order: 1260,
	collect: func(e *exporter) ([]exportedObject, error) { return e.statusPageDomains() },
	plan:    planStatusPageReadOnly, planRaw: planStatusPageReadOnly, rawMatch: isStatusPageDomainBody})

// statusDomainView is a custom domain claim as the CLI shows it, with the DNS record that proves it
type statusDomainView struct {
	ID                string     `json:"id"`
	Domain            string     `json:"domain"`
	StatusPageID      string     `json:"status_page_id"`
	RecordType        string     `json:"record_type,omitempty"`
	RecordName        string     `json:"record_name,omitempty"`
	RecordValue       string     `json:"record_value,omitempty"`
	VerificationState string     `json:"verification_state"`
	FailureReason     string     `json:"failure_reason,omitempty"`
	ServingState      string     `json:"serving_state"`
	IsHolder          bool       `json:"is_holder"`
	VerifiedAt        *time.Time `json:"verified_at,omitempty"`
	LastCheckedAt     *time.Time `json:"last_checked_at,omitempty"`
	ExpiresAt         *time.Time `json:"expires_at,omitempty"`
}

func newStatusPageDomainCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "domain",
		Aliases: []string{"domains"},
		Short:   "Read the custom domains a status page is served on, and re-check their DNS (Enterprise)",
		Long:    longStatusPageDomain,
	}
	cmd.AddCommand(newStatusDomainListCmd(), newStatusDomainVerifyCmd())
	return cmd
}

func newStatusDomainListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list <page>",
		Short: "List a status page's custom domains, with the DNS record each needs and its state",
		Long: `List the custom domains of a status page, given by name or ID, with the DNS
record each one needs and where verification and serving stand. Claims the
server has released are left out.`,
		Example: `  o2 status-page domain list "Acme status"
  o2 status-page domain list 2zL9uP0mTjYk2b8m3pQf1xWvR7a -o json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runStatusDomainList(args[0]) },
	}
}

func newStatusDomainVerifyCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "verify <domain-id>",
		Short: "Check a custom domain's DNS record now, which keeps an unverified claim for 7 more days",
		Long: `Ask OpenObserve to check a custom domain's DNS record now. It changes no page
or claim setting; an unverified claim is kept for 7 more days. A refused check
is reported as a missing claim only when the request was refused and no page of
the organization lists the claim.`,
		Example: `  o2 status-page domain verify 2zM0hQ3rVb1nYk8sT5wLd9cXfAe
  o2 status-page domain verify 2zM0hQ3rVb1nYk8sT5wLd9cXfAe -o json`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runStatusDomainVerify(args[0]) },
	}
}

func runStatusDomainList(pageRef string) error {
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	page, err := lookupStatusPage(ctx, s.client, s.org, pageRef)
	if err != nil {
		return err
	}
	list, err := statusAPI(s.client).ListStatusPageDomains(ctx, s.org, page.ID)
	if err != nil {
		return enterpriseFail(err, fmt.Sprintf("list the custom domains of status page '%s'", page.Name))
	}
	views := []statusDomainView{}
	for _, d := range list {
		if err := checkClaimOf(d, page.ID); err != nil {
			return err
		}
		if d.Live() {
			views = append(views, statusDomainViewOf(d, page.ID))
		}
	}
	sort.SliceStable(views, func(i, j int) bool { return views[i].Domain < views[j].Domain })
	if done, err := printList(views, len(views), "custom domains"); done || err != nil {
		return err
	}
	w := tabwriter.NewWriter(output.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "ID\tDOMAIN\tRECORD\tVERIFICATION\tSERVING\tHOLDER\tEXPIRES")
	for _, v := range views {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%t\t%s\n", v.ID, v.Domain, recordText(v), verificationText(v), orDefaultString(v.ServingState, "-"),
			v.IsHolder, timeText(v.ExpiresAt))
	}
	if err := w.Flush(); err != nil {
		return err
	}
	for _, v := range views {
		if v.VerificationState != "verified" && !recordComplete(v) {
			output.PrintWarning(incompleteRecordText(v, nil))
		}
	}
	return nil
}

func runStatusDomainVerify(id string) error {
	if err := checkListFormat(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), enterpriseTimeout)
	defer cancel()
	if err := checkServerID("custom domain ID", id); err != nil {
		return err
	}
	s, err := openSession(ctx)
	if err != nil {
		return err
	}
	d, err := statusAPI(s.client).VerifyStatusPageDomain(ctx, s.org, id)
	if err == nil && d.ID != id {
		err = fmt.Errorf("OpenObserve answered the verify of custom domain %s with claim %q", id, d.ID)
	}
	if err != nil {
		// A refusal never says by its text that the claim is gone, so the pages' claim lists decide it, and only for a refused request.
		var refused *statusAPIError
		if errors.As(err, &refused) && refused.status/100 == 4 && !openobserve.IsEnterpriseRequired(err) && !openobserve.IsFeatureDisabled(err) {
			if claim, _, listErr := findClaim(ctx, s.client, s.org, id); listErr == nil && claim == nil {
				return fail(err, fmt.Sprintf("custom domain '%s' not found (status %d)", id, refused.status))
			}
		}
		return enterpriseFail(err, fmt.Sprintf("verify custom domain %s", id))
	}
	v := statusDomainViewOf(*d, "")
	if printed, err := printAPIObject(v); printed || err != nil {
		return err
	}
	// The verify answer does not name the page, which the hint to read the record later needs.
	var pageErr error
	if v.StatusPageID == "" && v.VerificationState != "verified" && !recordComplete(v) {
		claim, page, err := findClaim(ctx, s.client, s.org, id)
		switch {
		case err != nil:
			pageErr = err
		case claim == nil:
			pageErr = errors.New("no page lists the claim")
		default:
			v.StatusPageID = page
		}
	}
	switch {
	case v.VerificationState == "verified" && v.IsHolder:
		output.PrintSuccess(fmt.Sprintf("Custom domain %s is verified; serving: %s", v.Domain, orDefaultString(v.ServingState, "-")))
	case v.VerificationState == "verified":
		output.PrintWarning(fmt.Sprintf("Custom domain %s is verified, but another organization holds the hostname", v.Domain))
	case !recordComplete(v):
		output.PrintWarning(incompleteRecordText(v, pageErr))
	default:
		output.PrintWarning(fmt.Sprintf("Custom domain %s is %s; publish its DNS record and verify again before %s", v.Domain, verificationText(v), timeText(v.ExpiresAt)))
	}
	return nil
}

// findClaim finds the live claim id and its page's ID among the claims of the organization's pages, nil when no page has it
func findClaim(ctx context.Context, client *openobserve.Client, org, id string) (*openobserve.StatusPageDomain, string, error) {
	pages, err := statusAPI(client).ListStatusPages(ctx, org)
	if err != nil {
		return nil, "", err
	}
	for i := range pages {
		domains, err := statusAPI(client).ListStatusPageDomains(ctx, org, pages[i].ID)
		if err != nil {
			return nil, "", err
		}
		for j := range domains {
			if err := checkClaimOf(domains[j], pages[i].ID); err != nil {
				return nil, "", err
			}
			if domains[j].ID == id && domains[j].Live() {
				return &domains[j], pages[i].ID, nil
			}
		}
	}
	return nil, "", nil
}

// checkClaimOf refuses a claim a page's claim list returned that names another page, which no command may act on as the page's
func checkClaimOf(d openobserve.StatusPageDomain, pageID string) error {
	if d.StatusPageID != "" && d.StatusPageID != pageID {
		return fmt.Errorf("OpenObserve listed custom domain %s (%s) among the claims of status page %s, but it names status page %s", d.ID, d.Domain, pageID, d.StatusPageID)
	}
	return nil
}

// statusDomainViewOf is a claim as the CLI shows it; pageID fills in the page a verify answer does not name
func statusDomainViewOf(d openobserve.StatusPageDomain, pageID string) statusDomainView {
	typ, name, value := d.DNSRecord()
	return statusDomainView{ID: d.ID, Domain: d.Domain, StatusPageID: orDefaultString(d.StatusPageID, pageID), RecordType: typ,
		RecordName: name, RecordValue: value, VerificationState: d.VerificationState, FailureReason: d.FailureReason,
		ServingState: d.ServingState, IsHolder: d.IsHolder, VerifiedAt: d.VerifiedAt, LastCheckedAt: d.LastCheckedAt, ExpiresAt: d.ExpiresAt}
}

func recordText(v statusDomainView) string {
	switch {
	case v.RecordType == "" && v.RecordName == "" && v.RecordValue == "":
		return "-"
	case !recordComplete(v):
		return "incomplete (list again later)"
	}
	return v.RecordType + " " + v.RecordName + " " + v.RecordValue
}

// recordComplete reports whether the server gave the record's type, name and value, not blank, without which it cannot be published
func recordComplete(v statusDomainView) bool {
	return strings.TrimSpace(v.RecordType) != "" && strings.TrimSpace(v.RecordName) != "" && strings.TrimSpace(v.RecordValue) != ""
}

// incompleteRecordText says a claim's state, that its DNS record is not complete yet, and how to read it later; pageErr is why the
// claim's page is not known, when it is not
func incompleteRecordText(v statusDomainView, pageErr error) string {
	later := fmt.Sprintf("read it later with 'o2 status-page domain list %s'", v.StatusPageID)
	if v.StatusPageID == "" {
		later = "read it later with 'o2 status-page domain list <page ID>' for each page that 'o2 status-page list' shows, since the o2 CLI could not find the page"
		if pageErr != nil {
			later += fmt.Sprintf(" (%v)", pageErr)
		}
	}
	expiry := ""
	if v.ExpiresAt != nil {
		expiry = ", and the claim expires at " + timeText(v.ExpiresAt)
	}
	return fmt.Sprintf("Custom domain %s (claim %s) is %s and has no complete DNS record yet: OpenObserve did not give its type, name and value; %s%s",
		v.Domain, v.ID, verificationText(v), later, expiry)
}

func verificationText(v statusDomainView) string {
	if v.FailureReason != "" && v.VerificationState != "verified" {
		return v.VerificationState + " (" + v.FailureReason + ")"
	}
	return v.VerificationState
}

func timeText(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format(time.RFC3339)
}

// isStatusPageDomainBody tells a raw custom domain claim by its hostname and page
func isStatusPageDomainBody(obj map[string]interface{}) bool {
	_, hasDomain := obj["domain"]
	_, hasPage := obj["status_page_id"]
	return hasDomain && hasPage
}

// statusPageDomains exports the live claims of the pages that pass --name-prefix, naming a page exported with them by statusPageRef
func (e *exporter) statusPageDomains() ([]exportedObject, error) {
	pages, err := statusAPI(e.client).ListStatusPages(e.ctx, e.org)
	if err != nil {
		return nil, featureOff("status pages", err)
	}
	var out []exportedObject
	for _, p := range pages {
		// With the pages exported too, a claim follows its page by ID, since this second listing may show the page renamed.
		if exported := e.statusPagesExported; (exported != nil && !exported[p.ID]) || (exported == nil && !e.keep(p.Name)) {
			continue
		}
		domains, err := statusAPI(e.client).ListStatusPageDomains(e.ctx, e.org, p.ID)
		if err != nil {
			return nil, featureOff("status page domains", err)
		}
		for _, d := range domains {
			// A claim of another page would be exported, and applied, as this page's.
			if err := checkClaimOf(d, p.ID); err != nil {
				return nil, err
			}
			if !d.Live() {
				continue
			}
			spec := openobserve.StatusPageDomainSpecFromServer(d)
			spec.ConfigRef = e.configRef()
			// The page is named by ID as it was exported, since this second listing may show it renamed.
			if ref, ok := e.statusPageRefs[p.ID]; ok {
				spec.StatusPageRef, spec.StatusPageID = ref, ""
			}
			out = append(out, exportedObject{kind: kindOf("status-page-domain"), name: d.Domain, spec: spec})
		}
	}
	return out, nil
}
