package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// withPolicy puts managementPolicy into the spec of the document of manifest whose metadata.name is name
func withPolicy(t *testing.T, manifest, name, policy string) string {
	t.Helper()
	anchor := "  name: " + name + "\nspec:\n"
	if !strings.Contains(manifest, anchor) {
		t.Fatalf("no document %s", name)
	}
	return strings.Replace(manifest, anchor, anchor+"  managementPolicy: "+policy+"\n", 1)
}

func TestApplySkipsDryRunDocumentsAndAppliesTheOthers(t *testing.T) {
	fs, srv := newFakeServer(t)
	applyRoutes(fs)
	manifest := withPolicy(t, withPolicy(t, applyManifest, "f-changed", "DryRun"), "t-new", "DryRun")
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "all.yaml", manifest), "--crd")
	if err != nil {
		t.Fatalf("apply: %v (%s)", err, stderr)
	}
	want := "would create template/t_new (managementPolicy DryRun, nothing written)\n" +
		"would update function/f_changed (managementPolicy DryRun, nothing written)\n" +
		"  ~ spec.function: server \".b = 1\", file \".b = 2\"\n" +
		"unchanged function/f_same\n"
	if stdout != want {
		t.Fatalf("want:\n%s\ngot:\n%s", want, stdout)
	}
	if w := fs.writes(); len(w) != 0 {
		t.Fatalf("a DryRun document was written: %+v", w)
	}

	fs, srv = newFakeServer(t)
	applyRoutes(fs)
	manifest = withPolicy(t, withPolicy(t, applyManifest, "f-changed", "Enforce"), "t-new", "DryRun")
	stdout, stderr, err = runCLI(t, srv.URL, "apply", "-f", writeFile(t, "all.yaml", manifest), "--crd")
	if err != nil || !strings.Contains(stdout, "updated function/f_changed (1 field)\n") {
		t.Fatalf("an Enforce document next to a DryRun one is applied: %v %s\n%s", err, stderr, stdout)
	}
	if put := fs.find("PUT", "/api/default/functions/f_changed"); len(put) != 1 || strings.Contains(put[0].Body, "managementPolicy") {
		t.Fatalf("want one function update that never sends managementPolicy, got %+v", put)
	}
	if n := len(fs.find("POST", "/api/default/alerts/templates")); n != 0 {
		t.Fatalf("the DryRun template was created %d times", n)
	}
}

func TestDiffIgnoresManagementPolicy(t *testing.T) {
	fs, srv := newFakeServer(t)
	applyRoutes(fs)
	same := withPolicy(t, strings.SplitN(applyManifest, "---\n", 4)[2], "f-same", "DryRun")
	stdout, _, err := runCLI(t, srv.URL, "diff", "-f", writeFile(t, "same.yaml", same), "--crd")
	if ExitCode(err) != 0 || stdout != "function/f_same: no differences\n" {
		t.Fatalf("managementPolicy must never be compared: exit %d, %q", ExitCode(err), stdout)
	}
	changed := withPolicy(t, strings.SplitN(applyManifest, "---\n", 2)[0], "f-changed", "DryRun")
	stdout, _, err = runCLI(t, srv.URL, "diff", "-f", writeFile(t, "changed.yaml", changed), "--crd")
	want := "function/f_changed: 1 difference\n  ~ spec.function: server \".b = 1\", file \".b = 2\"\n"
	if ExitCode(err) != 1 || stdout != want {
		t.Fatalf("a DryRun document is still compared field by field: exit %d, %q, want %q", ExitCode(err), stdout, want)
	}
	if n := len(fs.find("GET", "/api/default/functions")); n != 2 {
		t.Fatalf("each diff must read the server's functions, got %d reads", n)
	}
}

func TestApplyDryRunOrgWideDocumentNeedsNoYes(t *testing.T) {
	fs, srv := newFakeServer(t)
	orgAdminRoutes(fs)
	file := writeFile(t, "s.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: OrgSettings\nmetadata:\n  name: s\nspec:\n  configRef:\n    name: c\n"+
		"  managementPolicy: DryRun\n  scrapeInterval: 30\n")
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil {
		t.Fatalf("a DryRun singleton writes nothing, so it needs no --yes: %v %s", err, stderr)
	}
	if !strings.HasPrefix(stdout, "would update org-settings/default (managementPolicy DryRun, nothing written)\n  ~ spec.scrapeInterval: server 15, file 30\n") {
		t.Fatalf("stdout:\n%s", stdout)
	}
	if w := fs.writes(); len(w) != 0 {
		t.Fatalf("a DryRun singleton was written: %+v", w)
	}
}

func TestApplyRefusesAManagementPolicyTheKindDoesNotTake(t *testing.T) {
	valid := strings.SplitN(applyManifest, "---\n", 4)[3]
	for _, policy := range []string{"Observe", "dryrun", "DRYRUN", " DryRun", "Enforced", "1"} {
		fs, srv := newFakeServer(t)
		applyRoutes(fs)
		doc := withPolicy(t, strings.SplitN(applyManifest, "---\n", 2)[0], "f-changed", `"`+policy+`"`)
		_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "f.yaml", valid+"---\n"+doc), "--crd")
		if err == nil || !strings.Contains(stderr, "is not allowed") || len(fs.requests) != 0 {
			t.Errorf("a Function with managementPolicy %q must stop the run before any request: %v %s, sent %+v", policy, err, stderr, fs.requests)
		}
	}
}

func TestApplyRefusesAManagementPolicyKeyNotSpelledExactly(t *testing.T) {
	base := strings.SplitN(applyManifest, "---\n", 4)[3]
	for name, c := range map[string]struct{ manifest, want string }{
		"case-folded second key": {strings.Replace(base, "spec:\n", "spec:\n  managementPolicy: DryRun\n  managementpolicy: Enforce\n", 1),
			"spec.managementpolicy must be spelled managementPolicy"},
		"snake case":       {strings.Replace(base, "spec:\n", "spec:\n  management_policy: DryRun\n", 1), "spec.management_policy must be spelled managementPolicy"},
		"kebab case":       {strings.Replace(base, "spec:\n", "spec:\n  management-policy: DryRun\n", 1), "spec.management-policy must be spelled managementPolicy"},
		"lower case":       {strings.Replace(base, "spec:\n", "spec:\n  managementpolicy: DryRun\n", 1), "spec.managementpolicy must be spelled managementPolicy"},
		"case-folded spec": {base + "Spec:\n  managementPolicy: Enforce\n", "Spec must be spelled spec"},
		"not a string":     {strings.Replace(base, "spec:\n", "spec:\n  managementPolicy: [DryRun]\n", 1), "spec.managementPolicy must be a string"},
		"space":            {strings.Replace(base, "spec:\n", "spec:\n  management policy: DryRun\n", 1), "spec.management policy must be spelled managementPolicy"},
		"padded key":       {strings.Replace(base, "spec:\n", "spec:\n  \"managementPolicy \": DryRun\n", 1), "spec.managementPolicy  must be spelled managementPolicy"},
		"dropped letter":   {strings.Replace(base, "spec:\n", "spec:\n  managmentPolicy: DryRun\n", 1), "spec.managmentPolicy must be spelled managementPolicy"},
		"swapped letters":  {strings.Replace(base, "spec:\n", "spec:\n  managementPolicty: DryRun\n", 1), "spec.managementPolicty must be spelled managementPolicy"},
		"wrong letter":     {strings.Replace(base, "spec:\n", "spec:\n  managementPolicu: DryRun\n", 1), "spec.managementPolicu must be spelled managementPolicy"},
		"extra letter":     {strings.Replace(base, "spec:\n", "spec:\n  managementPolicyy: DryRun\n", 1), "spec.managementPolicyy must be spelled managementPolicy"},
		"at the root":      {base + "managementPolicy: DryRun\n", "managementPolicy must be spec.managementPolicy"},
		"under metadata":   {strings.Replace(base, "metadata:\n", "metadata:\n  managementPolicy: DryRun\n", 1), "metadata.managementPolicy must be spec.managementPolicy"},
		"null":             {strings.Replace(base, "spec:\n", "spec:\n  managementPolicy: null\n", 1), "spec.managementPolicy is null"},
		"bare key":         {strings.Replace(base, "spec:\n", "spec:\n  managementPolicy:\n", 1), "spec.managementPolicy is null"},
		"empty string":     {strings.Replace(base, "spec:\n", "spec:\n  managementPolicy: \"\"\n", 1), "spec.managementPolicy is empty"},
		"blank string":     {strings.Replace(base, "spec:\n", "spec:\n  managementPolicy: \"  \"\n", 1), "spec.managementPolicy is empty"},
	} {
		fs, srv := newFakeServer(t)
		applyRoutes(fs)
		// A valid document first, so a refusal is seen to stop the whole run, not only the bad document.
		batch := strings.SplitN(applyManifest, "---\n", 2)[0] + "---\n" + c.manifest
		_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "t.yaml", batch), "--crd")
		if err == nil || !strings.Contains(stderr, c.want) || len(fs.requests) != 0 {
			t.Errorf("%s: must stop the run before any request with %q: %v %s, sent %+v", name, c.want, err, stderr, fs.requests)
		}
	}
}

func TestApplyDryRunIncidentIntegrationNeverListsIntegrations(t *testing.T) {
	fs, srv := newFakeServer(t)
	file := writeFile(t, "ii.yaml", "apiVersion: openobserve.ai/v1alpha1\nkind: IncidentIntegration\nmetadata:\n  name: preview\nspec:\n"+
		"  configRef:\n    name: c\n  managementPolicy: DryRun\n  name: preview\n")
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	if err != nil || !strings.HasPrefix(stdout, "not compared incident-integration/preview (managementPolicy DryRun, nothing written): ") {
		t.Fatalf("apply: %v %q %s", err, stdout, stderr)
	}
	if len(fs.requests) != 0 || strings.Contains(stderr, incidentListNotice) {
		t.Fatalf("the integration list creates the default integration, so a DryRun document must not read it: %+v %s", fs.requests, stderr)
	}
}

func TestApplyDryRunDestinationIsNoCompetingWriter(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	preview := strings.Replace(hfDestination("token"), "spec:\n  name: hook\n", "spec:\n  managementPolicy: DryRun\n  name: hook\n", 1)
	enforced := strings.Replace(hfDestination("token"), "  name: hook\n  namespace: team\n", "  name: hook2\n  namespace: team\n", 1)
	file := writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+preview+"---\n"+enforced)
	stdout, stderr, err := runCLI(t, srv.URL, "apply", "-f", file, "--crd")
	want := "would create destination/hook (managementPolicy DryRun, nothing written)\ncreated destination/hook\n"
	if err != nil || stdout != want {
		t.Fatalf("a DryRun destination writes nothing, so it cannot collide: %v %q %s", err, stdout, stderr)
	}
	if n := len(fs.find("POST", "/api/default/alerts/destinations")); n != 1 {
		t.Fatalf("want one create, got %d", n)
	}
	if _, stderr, err := runCLI(t, srv.URL, "diff", "-f", file, "--crd"); err == nil || !strings.Contains(stderr, "both write destination hook") {
		t.Fatalf("diff keeps refusing two documents of one destination with headersFrom: %v %s", err, stderr)
	}
}

func TestApplyRefusesAnInvalidDestinationPolicyBeforeResolvingItsOrganization(t *testing.T) {
	fs, srv := newFakeServer(t)
	hfRoutes(fs)
	dest := strings.Replace(hfDestination("token"), "spec:\n  name: hook\n", "spec:\n  managementPolicy: dryrun\n  org: production\n  name: hook\n", 1)
	_, stderr, err := runCLI(t, srv.URL, "apply", "-f", writeFile(t, "hook.yaml", hfSecret("token-v1", true)+"---\n"+dest), "--crd")
	if err == nil || !strings.Contains(stderr, `managementPolicy "dryrun" is not allowed`) || len(fs.requests) != 0 {
		t.Fatalf("must be refused before any request: %v %s, sent %+v", err, stderr, fs.requests)
	}
}

func TestExportNeverEmitsManagementPolicyForAPlainKind(t *testing.T) {
	fs, srv := newFakeServer(t)
	applyRoutes(fs)
	dir := t.TempDir()
	if _, stderr, err := runCLI(t, srv.URL, "export", "--kind", "function", "--dir", dir); err != nil {
		t.Fatalf("export: %v %s", err, stderr)
	}
	files, err := filepath.Glob(filepath.Join(dir, "functions", "*.yaml"))
	if err != nil || len(files) != 2 {
		t.Fatalf("want two exported functions, got %v %v", files, err)
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "managementPolicy") {
			t.Fatalf("%s holds managementPolicy:\n%s", f, data)
		}
	}
}

func TestPolicyLikeMatchesOnlyNearSpellings(t *testing.T) {
	for key, want := range map[string]bool{
		"managementPolicy": true, "ManagementPolicy": true, "management.policy": true, "managementPolcy": true, "managementPloicy": true,
		"xmanagementPolicy": true, "managementPolicies": false, "policy": false, "management": false, "resetOnDelete": false,
		"configRef": false, "name": false, "managementPolicyRef": false, "": false,
	} {
		if got := policyLike(key); got != want {
			t.Errorf("policyLike(%q) = %t, want %t", key, got, want)
		}
	}
}
