package commands

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	o2types "github.com/openobserve/o2-k8s-operator/v2/api/v1"
	"github.com/openobserve/o2-k8s-operator/v2/pkg/openobserve"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// fakeDomainToken is the TXT value the fake server hands out for a claim
const fakeDomainToken = "o2v_tok3n"

// basicToken is the Authorization token runCLI and testClient send
var basicToken = base64.StdEncoding.EncodeToString([]byte("root@example.com:" + testPassword))

// exportedPage is a StatusPage document of an export: its metadata.name and the Secret its passwordSecretRef names
type exportedPage struct {
	resource string
	secret   string
}

// storedPage is page P1 as the admin API returns it, with one component on check y1
func storedPage(withComponents bool) map[string]interface{} {
	page := map[string]interface{}{"id": "P1", "name": "Acme status", "slug": "s1ug", "description": "Live status", "visibility": 0,
		"password_set": false, "noindex": true, "show_uptime_percent": true, "show_timeline_bars": true, "show_response_time": false,
		"confirm_failures": 2, "confirm_recovery": 2, "brand_name": "Acme", "owner": "root@example.com", "created_at": 1, "updated_at": 2,
		"component_count": 1}
	if withComponents {
		page["components"] = []interface{}{map[string]interface{}{"id": "C1", "name": "API", "description": "REST API", "check_ids": []string{"y1"}}}
	}
	return page
}

// storedDomain is claim D1 on page P1, waiting for its TXT record
func storedDomain() map[string]interface{} {
	return map[string]interface{}{"id": "D1", "domain": "status.acme.com", "verification_state": 0, "verification_failure_reason": 0,
		"txt_name": "_o2-verify.status.acme.com", "verification_token": fakeDomainToken, "is_holder": false,
		"serving_state": "waiting_for_dns", "expires_at": 1801216865000000, "created_at": 1}
}

// statusPageRoutes serves page P1 with claim D1 and the checks y1 and y2; every route is a read but the claim's DNS check
func statusPageRoutes(fs *fakeServer) {
	fs.json("GET /config", map[string]string{"build_type": "enterprise"})
	fs.routes["GET /api/default/status_pages"] = listOfServed(fs, storedPage(false))
	servePage(fs, "P1", storedPage(true))
	fs.json("GET /api/default/synthetics", map[string]interface{}{"checks": []interface{}{
		map[string]interface{}{"id": "y1", "name": "home", "folder_id": "default", "type": "http", "target": "https://example.com"},
		map[string]interface{}{"id": "y2", "name": "login", "folder_id": "default", "type": "http", "target": "https://example.com/login"}}, "total": 2})
	fs.json("GET /api/default/status_pages/P1/domains", []interface{}{storedDomain()})
	fs.json("POST /api/default/status_pages/domains/D1/verify", storedDomain())
}

// listOfServed lists pages as OpenObserve does, each with the visibility and password state its read route serves now, so the list and
// a read agree as they do on a server
func listOfServed(fs *fakeServer, pages ...map[string]interface{}) func(http.ResponseWriter, *http.Request, string) {
	return func(w http.ResponseWriter, r *http.Request, _ string) {
		list := make([]interface{}, 0, len(pages))
		for _, p := range pages {
			entry := map[string]interface{}{}
			for k, v := range p {
				entry[k] = v
			}
			fs.mu.Lock()
			read := fs.routes["GET "+r.URL.Path+"/"+p["id"].(string)]
			fs.mu.Unlock()
			if read != nil {
				rec := httptest.NewRecorder()
				read(rec, r, "")
				var served map[string]interface{}
				if json.Unmarshal(rec.Body.Bytes(), &served) == nil {
					entry["visibility"], entry["password_set"] = served["visibility"], served["password_set"]
				}
			}
			list = append(list, entry)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"pages": list, "total": len(list)})
	}
}

// servePage serves page id's reads as OpenObserve does: with its components, [] when it has none, and their count
func servePage(fs *fakeServer, id string, page map[string]interface{}) {
	state := map[string]interface{}{}
	for k, v := range page {
		state[k] = v
	}
	if state["components"] == nil {
		state["components"] = []interface{}{}
	}
	state["component_count"] = reflect.ValueOf(state["components"]).Len()
	fs.json("GET /api/default/status_pages/"+id, state)
}

// writesOf lists the requests that changed something, as "METHOD path"
func writesOf(fs *fakeServer) []string {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var out []string
	for _, r := range fs.requests {
		if r.Method != http.MethodGet {
			out = append(out, r.Method+" "+r.Path)
		}
	}
	return out
}

// pageList serves the page list as pages, in the admin API's envelope
func pageList(pages ...map[string]interface{}) map[string]interface{} {
	list := make([]interface{}, 0, len(pages))
	for _, p := range pages {
		list = append(list, p)
	}
	return map[string]interface{}{"pages": list, "total": len(pages)}
}

// changingPageList answers the first request with first and every later one with rest
func changingPageList(first, rest map[string]interface{}) func(http.ResponseWriter, *http.Request, string) {
	var mu sync.Mutex
	calls := 0
	return func(w http.ResponseWriter, r *http.Request, body string) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		reply := rest
		if n == 1 {
			reply = first
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(reply)
	}
}

// exportedPages maps each StatusPage document of an export to its names, by spec.name
func exportedPages(t *testing.T, out string) map[string]exportedPage {
	t.Helper()
	pages := map[string]exportedPage{}
	dec := yaml.NewDecoder(strings.NewReader(out))
	for {
		var doc struct {
			Kind     string `yaml:"kind"`
			Metadata struct {
				Name string `yaml:"name"`
			} `yaml:"metadata"`
			Spec struct {
				Name              string `yaml:"name"`
				PasswordSecretRef struct {
					Name string `yaml:"name"`
				} `yaml:"passwordSecretRef"`
			} `yaml:"spec"`
		}
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("the export is not YAML: %v\n%s", err, out)
		}
		if doc.Kind == "StatusPage" {
			pages[doc.Spec.Name] = exportedPage{resource: doc.Metadata.Name, secret: doc.Spec.PasswordSecretRef.Name}
		}
	}
	return pages
}

// passwordPages serves password pages P1 "Acme status" and P3 "Acme-status", whose names map to the same metadata.name
func passwordPages(fs *fakeServer) (map[string]interface{}, map[string]interface{}) {
	a, b := storedPage(true), storedPage(true)
	a["visibility"], a["password_set"] = 2, true
	b["id"], b["name"], b["visibility"], b["password_set"] = "P3", "Acme-status", 2, true
	servePage(fs, "P1", a)
	servePage(fs, "P3", b)
	return a, b
}

// subcommandNames are the names of cmd's subcommands, sorted
func subcommandNames(cmd *cobra.Command) []string {
	var out []string
	for _, c := range cmd.Commands() {
		out = append(out, c.Name())
	}
	sort.Strings(out)
	return out
}

// errFeatureOffFor is the export error of a server without status pages
func errFeatureOffFor(t *testing.T, url string) error {
	t.Helper()
	_, err := (&exporter{ctx: t.Context(), client: testClient(t, url, false), org: "default"}).statusPages("")
	return err
}

// mustExport is the export of pages and their claims
func mustExport(t *testing.T, url string) string {
	t.Helper()
	stdout, stderr, err := runCLI(t, url, "export", "--kind", "status-page,status-page-domain")
	if err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	return stdout
}

// R4: the CLI reads status pages only; the commands that wrote pages and claims are gone.
func TestStatusPageCommandsAreReadOnly(t *testing.T) {
	page := newStatusPageCmd()
	if got := subcommandNames(page); !reflect.DeepEqual(got, []string{"domain", "get", "list"}) {
		t.Fatalf("status-page has the subcommands %v", got)
	}
	for _, c := range page.Commands() {
		if c.Name() != "domain" {
			continue
		}
		if got := subcommandNames(c); !reflect.DeepEqual(got, []string{"list", "verify"}) {
			t.Fatalf("status-page domain has the subcommands %v", got)
		}
	}
	for _, flag := range []string{"password-stdin", "id-file", "by-name", "crd", "file"} {
		for _, c := range append(page.Commands(), page) {
			if c.Flags().Lookup(flag) != nil {
				t.Fatalf("status-page %s still has --%s", c.Name(), flag)
			}
		}
	}
}

// R4: apply and diff skip every status page and custom domain document, CRD or raw, with one warning each, and do the rest of the files.
func TestStatusPageApplyAndDiffSkipStatusPageKinds(t *testing.T) {
	const skipped = ": status pages are managed by the o2-k8s-operator; the o2 CLI reads them only\n"
	template := "apiVersion: openobserve.ai/v1alpha1\nkind: AlertTemplate\nmetadata: {name: tpl}\nspec:\n  configRef: {name: o2}\n  name: tpl\n  body: hi\n---\n"
	page := "apiVersion: openobserve.ai/v1alpha1\nkind: StatusPage\nmetadata: {name: acme}\nspec:\n  configRef: {name: o2}\n  name: Acme status\n" +
		"  visibility: public\n"
	domain := "apiVersion: openobserve.ai/v1alpha1\nkind: StatusPageDomain\nmetadata: {name: d}\nspec:\n  configRef: {name: o2}\n  statusPageId: P1\n" +
		"  domain: status2.acme.com\n"
	for name, c := range map[string]struct {
		file, content, warning string
		crd                    bool
	}{
		"page CRD":   {"p.yaml", template + page, "p.yaml#2: skipped StatusPage acme" + skipped, true},
		"domain CRD": {"d.yaml", template + domain, "d.yaml#2: skipped StatusPageDomain d" + skipped, true},
		"raw page":   {"p.json", `{"name":"Acme status","visibility":"public"}`, "p.json: skipped StatusPage Acme status" + skipped, false},
		"raw domain": {"d.json", `{"domain":"status2.acme.com","status_page_id":"P1"}`, "d.json: skipped StatusPageDomain status2.acme.com" + skipped, false},
	} {
		t.Run(name, func(t *testing.T) {
			fs, srv := newFakeServer(t)
			statusPageRoutes(fs)
			applyRoutes(fs)
			file := writeFile(t, c.file, c.content)
			for _, args := range [][]string{{"apply", "-f", file}, {"apply", "-f", file, "--dry-run"}, {"diff", "-f", file}} {
				if c.crd {
					args = append(args, "--crd")
				}
				stdout, stderr, err := runCLI(t, srv.URL, args...)
				if strings.Count(stderr, "skipped ") != 1 || !strings.Contains(stderr, c.warning) {
					t.Fatalf("%v: want one warning %q: %v\n%s\n%s", args, c.warning, err, stdout, stderr)
				}
				switch {
				case !c.crd && (err == nil || !strings.Contains(stderr, "nothing to apply") || stdout != ""):
					t.Fatalf("%v: a file of only a status page must have nothing to apply: %v\n%s\n%s", args, err, stdout, stderr)
				case c.crd && args[0] == "apply" && (err != nil || !strings.Contains(stdout, "template/tpl") || strings.Contains(stdout, "status")):
					t.Fatalf("%v: the template next to the page must still be applied: %v\n%s\n%s", args, err, stdout, stderr)
				case c.crd && args[0] == "diff" && !strings.Contains(stdout, "template/tpl: not on the server"):
					t.Fatalf("%v: the template next to the page must still be compared: %v\n%s\n%s", args, err, stdout, stderr)
				}
			}
			for _, w := range writesOf(fs) {
				if w != "POST /api/default/alerts/templates" {
					t.Fatalf("a skipped status page document was written: %v", writesOf(fs))
				}
			}
		})
	}
}

// R4: a document's name in the skip warning cannot add a line or hide its end.
func TestStatusPageSkipWarningQuotesAControlCharacter(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	file := writeFile(t, "p.json", `{"name":"Acme\nError: forged","visibility":"public"}`)
	_, stderr, err := runCLI(t, srv.URL, "diff", "-f", file)
	if err == nil || !strings.Contains(stderr, `skipped StatusPage "Acme\nError: forged": `) || strings.Contains(stderr, "\nError: forged") {
		t.Fatalf("the name must be quoted: %v %q", err, stderr)
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("a skipped status page file wrote: %v", w)
	}
}

func TestStatusPageGetShowsCheckNamesAndNoPassword(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "Acme status")
	if err != nil {
		t.Fatalf("get: %v %s", err, stderr)
	}
	for _, want := range []string{"ID:          P1", "Visibility:  draft", "Password:    -", "API: home"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("get output lacks %q: %s", want, stdout)
		}
	}
	stdout, _, err = runCLI(t, srv.URL, "status-page", "get", "P1", "-o", "json")
	if err != nil || !strings.Contains(stdout, `"check_names": [`) || !strings.Contains(stdout, `"visibility": 0`) {
		t.Fatalf("get -o json: %v %s", err, stdout)
	}
	if _, stderr, err := runCLI(t, srv.URL, "status-page", "get", "nope"); err == nil || !strings.Contains(stderr, "status page 'nope' not found") {
		t.Fatalf("a missing page: %v %s", err, stderr)
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("get wrote: %v", w)
	}
}

func TestStatusPageExportsAsCRD(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	stdout, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	for _, want := range []string{"kind: StatusPage", "name: Acme status", "syntheticIds:", "- y1", "brandName: Acme", "visibility: draft"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("export lacks %q:\n%s", want, stdout)
		}
	}
	for _, unwanted := range []string{"s1ug", "C1", "statusPageId", "owner"} {
		if strings.Contains(stdout, unwanted) {
			t.Errorf("export holds server-maintained %q:\n%s", unwanted, stdout)
		}
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("export wrote: %v", w)
	}
}

func TestStatusPageExportOfAPasswordPageNamesItsSecret(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	page := storedPage(true)
	page["visibility"], page["password_set"] = 2, true
	servePage(fs, "P1", page)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1", "-o", "crd")
	if err != nil {
		t.Fatalf("get -o crd: %v %s", err, stderr)
	}
	secret := withIDSuffix("acme-status", "P1") + "-password"
	if !strings.Contains(stdout, "name: "+secret) || !strings.Contains(stdout, "key: password") || !strings.Contains(stdout, "visibility: password") ||
		!strings.Contains(stderr, "create Secret "+secret) || !strings.Contains(stdout, "name: acme-status\n") {
		t.Fatalf("a password page's export: %s %s", stdout, stderr)
	}
}

// DP-04: a page the list shows protected and a read shows public, or the other way round, is never exported or shown.
func TestStatusPageExportNeverMakesAProtectedPagePublic(t *testing.T) {
	for name, c := range map[string]struct{ listed, read map[string]interface{} }{
		"listed password, read public": {
			listed: map[string]interface{}{"visibility": 2, "password_set": true}, read: map[string]interface{}{"visibility": 1, "password_set": false}},
		"listed password, read without one": {
			listed: map[string]interface{}{"visibility": 2, "password_set": true}, read: map[string]interface{}{"visibility": 2, "password_set": false}},
		"listed public, read password": {
			listed: map[string]interface{}{"visibility": 1, "password_set": false}, read: map[string]interface{}{"visibility": 2, "password_set": true}},
	} {
		t.Run(name, func(t *testing.T) {
			fs, srv := newFakeServer(t)
			statusPageRoutes(fs)
			listed, read := storedPage(false), storedPage(true)
			for k, v := range c.listed {
				listed[k] = v
			}
			for k, v := range c.read {
				read[k] = v
			}
			fs.json("GET /api/default/status_pages", pageList(listed))
			servePage(fs, "P1", read)
			for _, args := range [][]string{{"export", "--kind", "status-page"}, {"export", "--kind", "status-page,status-page-domain"},
				{"status-page", "get", "P1", "-o", "crd"}, {"status-page", "get", "Acme status", "-o", "crd"}, {"status-page", "get", "P1"},
				{"status-page", "get", "P1", "-o", "json"}} {
				stdout, stderr, err := runCLI(t, srv.URL, args...)
				if err == nil || strings.Contains(stdout, "visibility") || strings.Contains(stdout, "StatusPage") || !strings.Contains(stderr, "either may be stale") {
					t.Fatalf("%v: %v\n%s\n%s", args, err, stdout, stderr)
				}
			}
		})
	}
}

// DP-38: a slug that is not one path segment never changes the shape of the public URL; the URL is withheld instead.
func TestStatusPageURLKeepsItsShape(t *testing.T) {
	client := &openobserve.Client{BaseURL: "https://ops:hunter2pw@o2.example.com/?token=t0ken#f"}
	if got, ok := statusPageURL(client, "s1ug"); !ok || got != "https://o2.example.com/status/s1ug" {
		t.Fatalf("the public URL is %q (%t)", got, ok)
	}
	if got, ok := statusPageURL(&openobserve.Client{BaseURL: "https://o2.example.com/base/"}, "s1ug"); !ok || got != "https://o2.example.com/base/status/s1ug" {
		t.Fatalf("the public URL under a base path is %q (%t)", got, ok)
	}
	for _, slug := range []string{"../private?x=1#frag", "..", "a/b", "a?b", "a#b", "%2e%2e", "a b", "", "-x", "a\nb"} {
		if got, ok := statusPageURL(client, slug); ok || got != "" {
			t.Fatalf("slug %q gave the URL %q", slug, got)
		}
	}
	for _, in := range []string{"https://ops:hunter2pw@o2.example.com", "not a url @ hunter2pw"} {
		if got := shownEndpoint(in); strings.Contains(got, "hunter2pw") {
			t.Fatalf("shownEndpoint(%q) = %q", in, got)
		}
	}

	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	page := storedPage(true)
	page["visibility"], page["slug"] = 1, "../private?x=1#frag"
	servePage(fs, "P1", page)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1")
	if err != nil || strings.Contains(stdout, "/status/") || !strings.Contains(stdout, "Public URL:  (not shown") {
		t.Fatalf("a malformed slug: %v\n%s\n%s", err, stdout, stderr)
	}
	page["slug"] = "s1ug"
	servePage(fs, "P1", page)
	if stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1"); err != nil || !strings.Contains(stdout, "Public URL:  "+srv.URL+"/status/s1ug") {
		t.Fatalf("a public page's URL: %v\n%s\n%s", err, stdout, stderr)
	}
}

func TestStatusPagesSwitchedOffAreSkippedByAFullExport(t *testing.T) {
	fs, srv := newFakeServer(t)
	fs.routes["GET /api/default/status_pages"] = func(w http.ResponseWriter, _ *http.Request, _ string) {
		w.WriteHeader(http.StatusNotFound)
	}
	_, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err == nil || !strings.Contains(stderr, "switched off") {
		t.Fatalf("an explicit kind the server lacks fails: %v %s", err, stderr)
	}
	if skipFeatureOff(kindOf("status-page"), errFeatureOffFor(t, srv.URL), false) != nil {
		t.Fatal("a full export must skip status pages on a server without them")
	}
}

func TestStatusPageDomainListAndVerify(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "domain", "list", "P1")
	if err != nil || !strings.Contains(stdout, "TXT _o2-verify.status.acme.com "+fakeDomainToken) || !strings.Contains(stdout, "pending (record_missing)") ||
		!strings.Contains(stdout, "waiting_for_dns") {
		t.Fatalf("domain list: %v %s %s", err, stdout, stderr)
	}
	if _, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D1"); err != nil || !strings.Contains(stderr, "status.acme.com is pending (record_missing)") {
		t.Fatalf("domain verify: %v %s", err, stderr)
	}
	if w := writesOf(fs); len(w) != 1 || w[0] != "POST /api/default/status_pages/domains/D1/verify" {
		t.Fatalf("list and verify sent more than the DNS check: %v", w)
	}
	// Whether a refused verify means a missing claim is told by the claim lists, never by the reply's text.
	fs.routes["POST /api/default/status_pages/domains/D9/verify"] = replyWith(400, `{"code":400,"message":"bad request"}`)()
	if _, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D9"); err == nil || !strings.Contains(stderr, "custom domain 'D9' not found") {
		t.Fatalf("verify of a missing claim: %v %s", err, stderr)
	}
	fs.routes["POST /api/default/status_pages/domains/D1/verify"] = replyWith(400, `{"code":400,"message":"validation: domain not found"}`)()
	if _, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D1"); err == nil || strings.Contains(stderr, "not found") {
		t.Fatalf("a listed claim's refused verify was taken as a missing claim: %v %s", err, stderr)
	}
	// F15: a failure that is not a refused request is never reported as a missing claim.
	fs.routes["POST /api/default/status_pages/domains/D9/verify"] = replyWith(500, `{"code":500,"message":"busy"}`)()
	if _, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D9"); err == nil || strings.Contains(stderr, "not found") {
		t.Fatalf("a server error was taken as a missing claim: %v %s", err, stderr)
	}
}

func TestStatusPageDomainsNeedEnterprise(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	fs.routes["GET /api/default/status_pages/P1/domains"] = replyWith(403, `{"code":403,"message":"Notices and Custom Domains require an enterprise license"}`)()
	if _, stderr, err := runCLI(t, srv.URL, "status-page", "domain", "list", "P1"); err == nil ||
		!strings.Contains(stderr, "custom domains requires OpenObserve Enterprise") {
		t.Fatalf("a claim list on open source: %v %s", err, stderr)
	}
	fs.routes["GET /api/default/status_pages/P1/domains"] = replyWith(400, `{"code":400,"message":"validation: custom domains are not enabled on this installation"}`)()
	if _, stderr, err := runCLI(t, srv.URL, "status-page", "domain", "list", "P1"); err == nil ||
		!strings.Contains(stderr, "switched off on this OpenObserve server (ZO_STATUS_PAGE_DOMAIN_TLS is not set)") {
		t.Fatalf("a list with custom domains off: %v %s", err, stderr)
	}
}

func TestStatusPageDomainsAreExportedOnlyWhenNamedAndReferToTheirPage(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	for _, k := range allKindNames() {
		if k == "status-page-domain" {
			t.Fatal("status page domains must not be exported by default")
		}
	}
	stdout := mustExport(t, srv.URL)
	if !strings.Contains(stdout, "kind: StatusPageDomain") || !strings.Contains(stdout, "statusPageRef: acme-status") ||
		!strings.Contains(stdout, "domain: status.acme.com") || strings.Contains(stdout, fakeDomainToken) {
		t.Fatalf("domain export:\n%s", stdout)
	}
	stdout, _, err := runCLI(t, srv.URL, "export", "--kind", "status-page-domain")
	if err != nil || !strings.Contains(stdout, "statusPageId: P1") {
		t.Fatalf("a domain exported without its page names it by ID: %v\n%s", err, stdout)
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("export wrote: %v", w)
	}
}

// ADV-02: a password page's Secret and metadata.name follow the page's ID, whatever the listing order, the filter or the command.
func TestStatusPageExportNamesFollowThePageID(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	a, b := passwordPages(fs)
	fs.json("GET /api/default/status_pages", pageList(a, b))
	first, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	fs.json("GET /api/default/status_pages", pageList(b, a))
	second, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil {
		t.Fatalf("export in the other order: %v %s", err, stderr)
	}
	one, two := exportedPages(t, first), exportedPages(t, second)
	if one["Acme status"] != two["Acme status"] || one["Acme-status"] != two["Acme-status"] {
		t.Fatalf("the names depend on the listing order:\n%+v\n%+v", one, two)
	}
	if one["Acme status"].secret == one["Acme-status"].secret || one["Acme status"].resource == one["Acme-status"].resource {
		t.Fatalf("two pages share a name: %+v", one)
	}
	for name, id := range map[string]string{"Acme status": "P1", "Acme-status": "P3"} {
		out, stderr, err := runCLI(t, srv.URL, "status-page", "get", id, "-o", "crd")
		if err != nil {
			t.Fatalf("get %s -o crd: %v %s", id, err, stderr)
		}
		if got := exportedPages(t, out)[name]; got != one[name] {
			t.Fatalf("get %s -o crd names %+v, the export %+v", id, got, one[name])
		}
	}
}

// R8: a name the export derives from a page ID can match another page's own name; the names still never follow the listing order.
func TestStatusPageExportNamesSurviveASecondaryCollision(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	a, b := passwordPages(fs)
	literal := storedPage(true)
	literal["id"], literal["name"] = "P4", withIDSuffix("acme-status", "P1")
	servePage(fs, "P4", literal)
	fs.json("GET /api/default/status_pages", pageList(a, b, literal))
	first, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	fs.json("GET /api/default/status_pages", pageList(literal, b, a))
	second, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil {
		t.Fatalf("export in the other order: %v %s", err, stderr)
	}
	one, two := exportedPages(t, first), exportedPages(t, second)
	seen := map[string]bool{}
	for name, page := range one {
		if two[name] != page {
			t.Fatalf("reversing the list changed the names of %q: %+v vs %+v", name, one, two)
		}
		if seen[page.resource] {
			t.Fatalf("two pages share metadata.name %s: %+v", page.resource, one)
		}
		seen[page.resource] = true
	}
	for name, id := range map[string]string{"Acme status": "P1", "Acme-status": "P3", literal["name"].(string): "P4"} {
		out, stderr, err := runCLI(t, srv.URL, "status-page", "get", id, "-o", "crd")
		if err != nil || exportedPages(t, out)[name] != one[name] {
			t.Fatalf("get %s -o crd names %+v, the export %+v: %v %s", id, exportedPages(t, out)[name], one[name], err, stderr)
		}
	}
}

// SP-11: password pages whose names map to the same metadata.name still get Secrets of their own.
func TestStatusPageExportGivesEachPasswordPageItsSecret(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	a, b := passwordPages(fs)
	fs.json("GET /api/default/status_pages", pageList(a, b))
	stdout, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	p1, p3 := withIDSuffix("acme-status", "P1")+"-password", withIDSuffix("acme-status", "P3")+"-password"
	if strings.Count(stdout, "name: "+p1) != 1 || strings.Count(stdout, "name: "+p3) != 1 {
		t.Fatalf("two pages share a Secret:\n%s", stdout)
	}
	if !strings.Contains(stderr, "create Secret "+p1) || !strings.Contains(stderr, "create Secret "+p3) {
		t.Fatalf("the warnings must name each page's Secret: %s", stderr)
	}
}

// ADV-03: a page found by name is used only if the read still shows that name.
func TestStatusPageNameLookupRefusesARenamedPage(t *testing.T) {
	for _, args := range [][]string{{"status-page", "get", "Acme status"}, {"status-page", "domain", "list", "Acme status"}} {
		fs, srv := newFakeServer(t)
		statusPageRoutes(fs)
		renamed := storedPage(true)
		renamed["name"] = "Other service"
		servePage(fs, "P1", renamed)
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, "renamed") {
			t.Fatalf("%v went on with a renamed page: %v\n%s\n%s", args, err, stdout, stderr)
		}
	}
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	renamed := storedPage(true)
	renamed["name"] = "Other service"
	servePage(fs, "P1", renamed)
	if stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1"); err != nil || !strings.Contains(stdout, "Other service") {
		t.Fatalf("a page given by ID is the page whatever its name: %v %s", err, stderr)
	}
}

// R5: get by name with -o crd refuses a page renamed between the lookup and the export's own read.
func TestStatusPageGetCRDRefusesALaterRename(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	renamed := storedPage(true)
	renamed["name"] = "Other service"
	listed := storedPage(false)
	listed["name"] = "Other service"
	fs.routes["GET /api/default/status_pages"] = changingPageList(pageList(storedPage(false)), pageList(listed))
	fs.routes["GET /api/default/status_pages/P1"] = changingPageList(storedPage(true), renamed)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "Acme status", "-o", "crd")
	if err == nil || strings.Contains(stdout, "Other service") || !strings.Contains(stderr, "renamed") {
		t.Fatalf("get by the old name exported the renamed page: %v %q %s", err, stdout, stderr)
	}
}

// ADV-12: an export checks --name-prefix against the page it read, and its domains follow the pages it exported.
func TestStatusPageExportFollowsThePagesItRead(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	renamed := storedPage(true)
	renamed["name"] = "Other service"
	servePage(fs, "P1", renamed)
	stdout, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page", "--name-prefix", "Acme")
	if strings.Contains(stdout, "Other service") {
		t.Fatalf("a page renamed out of the prefix was exported: %v\n%s\n%s", err, stdout, stderr)
	}

	fs, srv = newFakeServer(t)
	statusPageRoutes(fs)
	before, after := storedPage(false), storedPage(false)
	before["name"], after["name"] = "Before", "After"
	full := storedPage(true)
	full["name"] = "Before"
	fs.routes["GET /api/default/status_pages"] = changingPageList(pageList(before), pageList(after))
	servePage(fs, "P1", full)
	stdout, stderr, err = runCLI(t, srv.URL, "export", "--kind", "status-page,status-page-domain", "--name-prefix", "Bef")
	if err != nil || !strings.Contains(stdout, "kind: StatusPageDomain") || !strings.Contains(stdout, "statusPageRef: before") {
		t.Fatalf("the exported page's domain must be exported with it: %v\n%s\n%s", err, stdout, stderr)
	}
}

// SP-17: a domain names its page by the metadata.name the page was exported under, even if the page is renamed meanwhile.
func TestStatusPageDomainExportRefersToTheExportedPage(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	before, after := storedPage(false), storedPage(false)
	before["name"], after["name"] = "Before", "After"
	full := storedPage(true)
	full["name"] = "Before"
	fs.routes["GET /api/default/status_pages"] = changingPageList(pageList(before), pageList(after))
	servePage(fs, "P1", full)
	stdout := mustExport(t, srv.URL)
	if !strings.Contains(stdout, "name: before\n") || !strings.Contains(stdout, "statusPageRef: before") {
		t.Fatalf("the domain must refer to the exported page:\n%s", stdout)
	}
}

// SP-18: get -o crd of a page that is gone by the second read fails instead of printing nothing.
func TestStatusPageGetCRDOfAVanishedPageFails(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	fs.routes["GET /api/default/status_pages"] = changingPageList(pageList(storedPage(false)), pageList())
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1", "-o", "crd")
	if err == nil || stdout != "" {
		t.Fatalf("get -o crd of a vanished page: %v %q %s", err, stdout, stderr)
	}
}

// SP-19: pages that share a name are exported with a warning, since a page is matched by name when it is applied.
func TestStatusPageExportWarnsAboutSharedNames(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	twin := storedPage(true)
	twin["id"] = "P4"
	fs.json("GET /api/default/status_pages", pageList(storedPage(false), twin))
	servePage(fs, "P4", twin)
	_, stderr, err := runCLI(t, srv.URL, "export", "--kind", "status-page")
	if err != nil || !strings.Contains(stderr, "2 status pages are named 'Acme status'") {
		t.Fatalf("an export of pages sharing a name: %v %s", err, stderr)
	}
}

// ADV-14: the export help says a claim names its page by statusPageRef only when no other page has the page's name, and that apply skips pages.
func TestStatusPageExportHelpStatesTheUniqueNameRule(t *testing.T) {
	help := strings.Join(strings.Fields(longExport), " ")
	if !strings.Contains(help, "and no other page has its name") || !strings.Contains(help, "'o2 apply' and 'o2 diff' skip both kinds with a warning") {
		t.Fatal("the export help must say that pages sharing a name are named by ID, and that apply skips status pages")
	}
}

// F4/F17: the export's passwordSecretRef and its note come once from the operator helper, with the ID-hashed name and the label.
func TestStatusPageExportWritesItsOwnSecretNote(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	page := storedPage(true)
	page["visibility"], page["password_set"] = 2, true
	servePage(fs, "P1", page)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1", "-o", "crd")
	if err != nil {
		t.Fatalf("get -o crd: %v %s", err, stderr)
	}
	secret := withIDSuffix("acme-status", "P1") + "-password"
	want := "# OpenObserve never returns the password: create Secret " + secret + " with key password and label " +
		o2types.StatusPagePasswordLabel + "=true before applying; its name carries a hash of the page ID"
	if strings.Count(stdout, "# OpenObserve never returns the password") != 1 || !strings.Contains(stdout, want) {
		t.Fatalf("the passwordSecretRef note must be the export's own, once:\n%s", stdout)
	}
	if strings.Contains(stdout, "acme-status-password") || openobserve.StatusPagePasswordSecretName("Acme status", "P1") != secret {
		t.Fatalf("the export and the operator helper must both use the ID-hashed name %s:\n%s", secret, stdout)
	}
}

// DP-01: an error reply to a read never hands on the request's Authorization header.
func TestSecurityReflectedAuthorizationIsScrubbed(t *testing.T) {
	reflectAuth := func(w http.ResponseWriter, r *http.Request, _ string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": "denied for " + r.Header.Get("Authorization")})
	}
	fs, srv := newFakeServer(t)
	fs.routes["GET /api/default/status_pages/P1"] = reflectAuth
	fs.routes["DELETE /api/default/status_pages/P1"] = reflectAuth
	client := testClient(t, srv.URL, true)
	_, getErr := client.GetStatusPage(context.Background(), "default", "P1")
	delErr := client.DeleteStatusPage(context.Background(), "default", "P1")
	for name, err := range map[string]error{"GET": getErr, "DELETE": delErr} {
		if err == nil {
			t.Fatalf("%s: the refused request must fail", name)
		}
		for _, leak := range []string{basicToken, "root@example.com:" + testPassword, "Basic "} {
			if strings.Contains(err.Error(), leak) {
				t.Fatalf("%s: the error repeats the Authorization header (%q): %v", name, leak, err)
			}
		}
	}

	fs, srv = newFakeServer(t)
	statusPageRoutes(fs)
	fs.routes["GET /api/default/status_pages/P1"] = reflectAuth
	_, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1")
	if err == nil || strings.Contains(stderr, basicToken) || strings.Contains(stderr, "root@example.com:"+testPassword) {
		t.Fatalf("get printed the reflected header: %v %s", err, stderr)
	}
}

// DP-03: a plan printed with any verb shows no credential it carries.
func TestSecurityPlanFormattingWithholdsSecrets(t *testing.T) {
	const secret = "pl4n-s3cret"
	plan := &objectPlan{label: "synthetic/home", secrets: []string{secret}}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		if got := fmt.Sprintf(verb, plan) + fmt.Sprintf(verb, *plan); strings.Contains(got, secret) {
			t.Fatalf("%s printed the secret: %s", verb, got)
		}
	}
}

// DP-06: a read whose component count disagrees with its components is never shown or exported.
func TestSecurityInconsistentComponentCountIsRefused(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	hidden := storedPage(false)
	hidden["components"], hidden["component_count"] = []interface{}{}, 1
	fs.json("GET /api/default/status_pages/P1", hidden)
	for _, args := range [][]string{{"status-page", "get", "Acme status"}, {"status-page", "get", "P1", "-o", "crd"}, {"export", "--kind", "status-page"}} {
		if stdout, stderr, err := runCLI(t, srv.URL, args...); err == nil || strings.Contains(stdout, "Acme status") {
			t.Fatalf("%v: a read with component_count=1 and no components was used: %v\n%s\n%s", args, err, stdout, stderr)
		}
	}
}

// DP-07: a read of one page shows an empty component list as [], and a list shows none.
func TestSecurityGetShowsEmptyComponents(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	servePage(fs, "P1", storedPage(false))
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "Acme status", "-o", "json")
	if err != nil {
		t.Fatalf("get: %v %s", err, stderr)
	}
	var got map[string]interface{}
	if json.Unmarshal([]byte(stdout), &got) != nil {
		t.Fatalf("not JSON: %s", stdout)
	}
	if comps, ok := got["components"].([]interface{}); !ok || len(comps) != 0 {
		t.Fatalf("get -o json of a page without components must show components []: %s", stdout)
	}
	list, _, err := runCLI(t, srv.URL, "status-page", "list", "-o", "json")
	if err != nil || strings.Contains(list, "components") {
		t.Fatalf("a list has no components: %v %s", err, list)
	}
}

// DP-12: a synthetic read that returns another check is never written to.
func TestSecuritySyntheticReadMustBeTheListedCheck(t *testing.T) {
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	other := map[string]interface{}{}
	for k, v := range storedCheck {
		other[k] = v
	}
	other["id"] = "y9"
	fs.json("GET /api/default/synthetics/y1", other)
	fs.json("PUT /api/default/synthetics/y9", map[string]interface{}{"id": "y9"})
	file := writeFile(t, "s.yaml", `apiVersion: openobserve.ai/v1alpha1
kind: Synthetic
metadata: {name: home}
spec:
  configRef: {name: o2}
  name: home
  type: http
  target: https://example.com/changed
  locations: [l1]
  enabled: false
  config: {method: GET}
`)
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err == nil || len(writesOf(fs)) != 0 {
		t.Fatalf("GET y1 returned y9 and the apply wrote: %v %s %v", err, stderr, writesOf(fs))
	}
}

// ADV-08: two documents of one kind with the same metadata.name and namespace fail the files, since a reference to them is ambiguous.
func TestSecurityDuplicateReferenceNamesAreRefused(t *testing.T) {
	syn := func(name string) string {
		return "apiVersion: openobserve.ai/v1alpha1\nkind: Synthetic\nmetadata: {name: syn}\nspec:\n  configRef: {name: o2}\n  name: " + name +
			"\n  type: http\n  target: https://example.com\n  locations: [l1]\n  enabled: false\n  config: {method: GET}\n---\n"
	}
	fs, srv := newFakeServer(t)
	syntheticRoutes(fs)
	file := writeFile(t, "all.yaml", syn("home")+syn("login"))
	for _, args := range [][]string{{"apply", "-f", file, "--crd"}, {"diff", "-f", file, "--crd"}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || !strings.Contains(stderr, "twice") {
			t.Fatalf("%v accepted a repeated metadata.name: %v\n%s\n%s", args, err, stdout, stderr)
		}
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("an ambiguous reference wrote: %v", w)
	}
}

// DP-26: an ID with a dot segment or a path delimiter never reaches a request path.
func TestSecurityIDsAreOnePathSegment(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	for _, id := range []string{"..", ".", "P1/../x", "a?b"} {
		if _, _, err := runCLI(t, srv.URL, "status-page", "domain", "verify", id); err == nil {
			t.Fatalf("a domain verify of %q was accepted", id)
		}
	}
	for _, r := range fs.requests {
		if strings.Contains(r.Path, "..") || r.Method != http.MethodGet {
			t.Fatalf("an ambiguous path was requested: %s %s", r.Method, r.Path)
		}
	}
}

// DP-29: a value the JSON decoder cannot hold is never repeated in the error.
func TestSecurityParseErrorsDoNotRepeatValues(t *testing.T) {
	const big = "98765432101234567890e999999"
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	file := writeFile(t, "p.json", `{"name":"New page","visibility":"password","password":`+big+`}`)
	for _, args := range [][]string{{"apply", "-f", file}, {"diff", "-f", file}} {
		stdout, stderr, err := runCLI(t, srv.URL, args...)
		if err == nil || strings.Contains(stdout+stderr, big) || strings.Contains(stdout+stderr, "98765432101234567890") {
			t.Fatalf("%v: the numeric password was printed: %v %s %s", args, err, stdout, stderr)
		}
	}
}

// DP-30: too many documents are refused before anything is sent.
func TestSecurityInputBounds(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	var b strings.Builder
	for i := 0; i <= maxManifestDocuments; i++ {
		fmt.Fprintf(&b, "apiVersion: v1\nkind: Secret\nmetadata: {name: s%d}\nstringData: {k: v}\n---\n", i)
	}
	if _, stderr, err := runCLI(t, srv.URL, "apply", "--crd", "-f", writeFile(t, "many.yaml", b.String())); err == nil ||
		!strings.Contains(stderr, "more than 10000 documents") {
		t.Fatalf("%d documents were read whole: %v %.300s", maxManifestDocuments+1, err, stderr)
	}
	if w := writesOf(fs); len(w) != 0 {
		t.Fatalf("an oversized input wrote: %v", w)
	}
}

// R2-F7: the document limit counts every document read, so exactly the limit is accepted, and an empty file after it too.
func TestSecurityDocumentLimitCountsEveryDocument(t *testing.T) {
	var b strings.Builder
	for i := 0; i < maxManifestDocuments; i++ {
		fmt.Fprintf(&b, "---\napiVersion: v1\nkind: Secret\nmetadata: {name: s%d}\nstringData: {k: v}\n", i)
	}
	budget := newYAMLBudget()
	if docs, err := parseCRDDocuments("many.yaml", []byte(b.String()), budget); err != nil || len(docs) != maxManifestDocuments {
		t.Fatalf("%d documents were refused: %v", maxManifestDocuments, err)
	}
	if _, err := parseCRDDocuments("empty.yaml", []byte("# nothing here\n"), budget); err != nil {
		t.Fatalf("an empty file after a full budget was refused: %v", err)
	}
	if _, err := parseCRDDocuments("more.yaml", []byte("---\n"), budget); err == nil || !strings.Contains(err.Error(), "more than 10000 documents") {
		t.Fatalf("an empty document past the limit was read: %v", err)
	}
}

// DP-18: incident integration create writes the created ID to --id-file from the create's own answer, before a later step can fail.
func TestSecurityIncidentCreateRecordsItsIDApartFromMessages(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	fs.routes["PATCH /api/v2/default/incidents/integrations/I2/enable"] = replyWith(http.StatusInternalServerError, `{"code":500,"message":"busy"}`)()
	idFile := t.TempDir() + "/ii.id"
	_, stderr, err := runCLI(t, srv.URL, "incident-integration", "create", "--name", "new", "--disabled", "--id-file", idFile,
		"--token-file", t.TempDir()+"/ii.token")
	got, readErr := os.ReadFile(idFile)
	if err == nil || readErr != nil || string(got) != "I2\n" {
		t.Fatalf("a create whose disable failed must still record I2: %v %v %q %s", err, readErr, got, stderr)
	}
	fs, srv = newFakeServer(t)
	enterpriseRoutes(fs)
	fs.routes["POST /api/v2/default/incidents/integrations"] = replyWith(http.StatusConflict, `{"code":409,"message":"created with ID OTHER; already exists"}`)()
	idFile = t.TempDir() + "/ii.id"
	if _, _, err := runCLI(t, srv.URL, "incident-integration", "create", "--name", "new", "--id-file", idFile, "--token-file", t.TempDir()+"/t"); err == nil {
		t.Fatal("a refused create succeeded")
	}
	if _, err := os.Stat(idFile); err == nil {
		t.Fatal("a refused create wrote an ID file")
	}
}

// R2-F9: a created integration whose ID cannot be used is reported as created, and as not disabled.
func TestSecurityIncidentCreateWithAnUnusableIDSaysItExists(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	fs.json("POST /api/v2/default/incidents/integrations", map[string]interface{}{"id": "I2 x", "name": "new", "token": fakeIntegrationValue})
	_, stderr, err := runCLI(t, srv.URL, "incident-integration", "create", "--name", "new", "--disabled", "--id-file", t.TempDir()+"/ii.id",
		"--token-file", t.TempDir()+"/ii.token")
	if err == nil || !strings.Contains(stderr, "was created") || !strings.Contains(stderr, "not disabled") {
		t.Fatalf("a created integration with an unusable ID: %v %s", err, stderr)
	}
}

// DP-35: --id-file and --token-file naming one file are refused before the create, so the token never replaces the cleanup ID.
// The aliases go through a symlinked directory, which filepath.Abs does not resolve, so the stat and create-and-look-up checks run.
func TestSecurityIncidentIDAndTokenFilesDiffer(t *testing.T) {
	fs, srv := newFakeServer(t)
	enterpriseRoutes(fs)
	dir := t.TempDir()
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(dir, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	existing := filepath.Join(dir, "old.id")
	if err := os.WriteFile(existing, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "ii.id")
	// runIncidentCreate refuses an existing --id-file first, so the branch for two existing files is checked directly.
	if same, err := sameOutputFile(existing, filepath.Join(alias, "old.id")); err != nil || !same {
		t.Fatalf("an existing file and its alias: %t %v", same, err)
	}
	if same, err := sameOutputFile(filepath.Join(dir, "a.id"), filepath.Join(alias, "b.id")); err != nil || same {
		t.Fatalf("two different new files: %t %v", same, err)
	}
	for _, pair := range [][2]string{{path, path}, {path, filepath.Join(alias, "ii.id")}} {
		_, stderr, err := runCLI(t, srv.URL, "incident-integration", "create", "--name", "new", "--id-file", pair[0], "--token-file", pair[1], "--force")
		if err == nil || !strings.Contains(stderr, "must name different files") {
			t.Fatalf("--token-file %s with --id-file %s: %v %s", pair[1], pair[0], err, stderr)
		}
	}
	if n := len(fs.find("POST", "/api/v2/default/incidents/integrations")); n != 0 {
		t.Fatalf("a refused create was sent %d times", n)
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a refused create left a file behind")
	}
	if b, err := os.ReadFile(existing); err != nil || string(b) != "x" {
		t.Fatalf("a refused create changed an existing file: %q %v", b, err)
	}
}

// R3: a 404 on a page's route is a missing page only when the page list, read just after, lacks it; the reply text never decides.
func TestStatusPageNotFoundIsConfirmedByTheList(t *testing.T) {
	for _, c := range []struct {
		listed []interface{}
		want   bool
	}{{[]interface{}{}, true}, {[]interface{}{storedPage(false)}, false}} {
		for _, guard := range []bool{false, true} {
			fs, srv := newFakeServer(t)
			fs.json("GET /config", map[string]string{"build_type": "enterprise"})
			fs.json("GET /api/default/status_pages", map[string]interface{}{"pages": c.listed, "total": len(c.listed)})
			fs.routes["PUT /api/default/status_pages/P1"] = replyWith(http.StatusNotFound, `{"code":404,"message":"anything at all"}`)()
			err := pageSettingsWrite(context.Background(), testClient(t, srv.URL, guard))
			if openobserve.IsNotFoundError(err) != c.want {
				t.Fatalf("listed %d pages, guard %t: IsNotFoundError(%v) is not %t", len(c.listed), guard, err, c.want)
			}
		}
	}
}

// #20: get -o json and -o yaml of a page without components write an empty list, so a saved file restores the empty state.
func TestStatusPageGetWritesAnEmptyComponentList(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	listed := storedPage(false)
	listed["component_count"] = 0
	fs.routes["GET /api/default/status_pages"] = listOfServed(fs, listed)
	servePage(fs, "P1", storedPage(false))
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "get", "P1", "-o", "json")
	var page map[string]interface{}
	if err != nil || json.Unmarshal([]byte(stdout), &page) != nil {
		t.Fatalf("get -o json: %v %s %s", err, stdout, stderr)
	}
	if comps, ok := page["components"].([]interface{}); !ok || len(comps) != 0 {
		t.Fatalf("get -o json must write components: [], got %#v", page["components"])
	}
	stdout, stderr, err = runCLI(t, srv.URL, "status-page", "get", "P1", "-o", "yaml")
	page = nil
	if err != nil || yaml.Unmarshal([]byte(stdout), &page) != nil {
		t.Fatalf("get -o yaml: %v %s %s", err, stdout, stderr)
	}
	if comps, ok := page["components"].([]interface{}); !ok || len(comps) != 0 {
		t.Fatalf("get -o yaml must write components: [], got %#v", page["components"])
	}
	stdout, _, err = runCLI(t, srv.URL, "status-page", "list", "-o", "json")
	if err != nil || strings.Contains(stdout, `"components"`) {
		t.Fatalf("the list keeps its summary form without components: %v %s", err, stdout)
	}
}

// #22: a claim whose DNS record has no value is shown as incomplete, with how to read it later, never as a record to publish.
func TestStatusPageDomainWithoutARecordValueIsIncomplete(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	claim := storedDomain()
	delete(claim, "verification_token")
	fs.json("GET /api/default/status_pages/P1/domains", []interface{}{claim})
	fs.json("POST /api/default/status_pages/domains/D1/verify", claim)
	const later = "read it later with 'o2 status-page domain list P1'"
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "domain", "list", "P1")
	if err != nil || !strings.Contains(stdout, "incomplete (list again later)") || strings.Contains(stdout, "TXT _o2-verify") ||
		!strings.Contains(stderr, "has no complete DNS record yet") || !strings.Contains(stderr, later) {
		t.Fatalf("domain list: %v\n%s%s", err, stdout, stderr)
	}
	_, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D1")
	if err != nil || !strings.Contains(stderr, "has no complete DNS record yet") || !strings.Contains(stderr, later) ||
		strings.Contains(stderr, "publish its DNS record") {
		t.Fatalf("domain verify: %v %s", err, stderr)
	}
	stdout, _, err = runCLI(t, srv.URL, "status-page", "domain", "list", "P1", "-o", "json")
	if err != nil || strings.Contains(stdout, "record_value") || !strings.Contains(stdout, `"record_type": "TXT"`) {
		t.Fatalf("domain list -o json must leave the missing value out: %v %s", err, stdout)
	}
}

// R15: a DNS record field of only spaces is as incomplete as a missing one, in list and verify.
func TestStatusPageDomainWithABlankRecordValueIsIncomplete(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	claim := storedDomain()
	claim["verification_token"] = "   "
	fs.json("GET /api/default/status_pages/P1/domains", []interface{}{claim})
	fs.json("POST /api/default/status_pages/domains/D1/verify", claim)
	stdout, stderr, err := runCLI(t, srv.URL, "status-page", "domain", "list", "P1")
	if err != nil || !strings.Contains(stdout, "incomplete (list again later)") || !strings.Contains(stderr, "has no complete DNS record yet") {
		t.Fatalf("domain list: %v\n%s%s", err, stdout, stderr)
	}
	_, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D1")
	if err != nil || !strings.Contains(stderr, "has no complete DNS record yet") || strings.Contains(stderr, "publish its DNS record") {
		t.Fatalf("domain verify: %v %s", err, stderr)
	}
}

// R08, R09 (round 6): verify of an incomplete record keeps the failure and its reason, and without its page says how to find it.
func TestStatusPageDomainVerifyOfAnIncompleteRecordKeepsTheFailure(t *testing.T) {
	fs, srv := newFakeServer(t)
	statusPageRoutes(fs)
	claim := storedDomain()
	delete(claim, "verification_token")
	claim["verification_state"], claim["verification_failure_reason"] = 2, 0
	fs.json("GET /api/default/status_pages/P1/domains", []interface{}{claim})
	fs.json("POST /api/default/status_pages/domains/D1/verify", claim)
	_, stderr, err := runCLI(t, srv.URL, "status-page", "domain", "verify", "D1")
	if err != nil || !strings.Contains(stderr, "(claim D1) is failed (record_missing)") || !strings.Contains(stderr, "'o2 status-page domain list P1'") {
		t.Fatalf("verify must keep the failure: %v %s", err, stderr)
	}
	fs.routes["GET /api/default/status_pages/P1/domains"] = replyWith(503, `{"code":503,"message":"busy"}`)()
	_, stderr, err = runCLI(t, srv.URL, "status-page", "domain", "verify", "D1")
	if err != nil || strings.Contains(stderr, "shows holding it") || !strings.Contains(stderr, "could not find the page") ||
		!strings.Contains(stderr, "o2 status-page domain list <page ID>") {
		t.Fatalf("verify without the page must say how to find it: %v %s", err, stderr)
	}
}
