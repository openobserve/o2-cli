package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// ledgerRun is the run prefix the ledger tests use
const ledgerRun = "o2e2e_20261221000000_abcd"

// ledgerServer is the endpoint the ledger harness runs against, which every ledger entry names
const ledgerServer = "https://stub.invalid"

// ledgerHarness sources remote-ledger.sh with an api that answers GETs from $STUBS and records every other request,
// then runs $STEP; the stub file of a GET path is the path with every character but letters, digits and _ turned into _
const ledgerHarness = `set -u
P=` + ledgerRun + `
org=default
base=` + ledgerServer + `
failed=0
ok() { echo "ok      $1"; }
bad() { echo "FAIL    $1"; failed=$((failed + 1)); }
api() {
  local method="$1" path="$2" key
  echo "${method} ${path}" >>"${work}/calls"
  key="$(printf '%s' "$path" | tr -c 'A-Za-z0-9_' '_')"
  if [[ "$method" != GET ]]; then printf 200 >"${work}/api.status"; return 0; fi
  if [[ -f "${STUBS}/${key}" ]]; then printf 200 >"${work}/api.status"; cat "${STUBS}/${key}"; return 0; fi
  printf 404 >"${work}/api.status"
  return 1
}
sleep() { :; }
source ./remote-ledger.sh
eval "$STEP"
echo "failed=${failed}"
`

// stubKey is the stub file name of a GET path
func stubKey(path string) string {
	var b strings.Builder
	for _, r := range path {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	return b.String()
}

// runLedger runs step with the ledger file ledger (none when nil) and the GET answers stubs; it returns the output and every
// request other than a GET
func runLedger(t *testing.T, ledger *string, stubs map[string]string, step string) (string, []string) {
	t.Helper()
	for _, tool := range []string{"bash", "jq"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	dir := t.TempDir()
	work, stubDir := filepath.Join(dir, "work"), filepath.Join(dir, "stubs")
	for _, d := range []string{work, stubDir} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range stubs {
		if err := os.WriteFile(filepath.Join(stubDir, stubKey(path)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if ledger != nil {
		if err := os.WriteFile(filepath.Join(work, "ledger.tsv"), []byte(*ledger), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-c", ledgerHarness)
	cmd.Env = append(os.Environ(), "work="+work, "STUBS="+stubDir, "STEP="+step)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the harness did not run: %v\n%s", err, out)
	}
	raw, _ := os.ReadFile(filepath.Join(work, "calls"))
	var writes []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line != "" && !strings.HasPrefix(line, "GET ") {
			writes = append(writes, line)
		}
	}
	return string(out), writes
}

// pageEntry is a ledger line for the run's status page P1
const pageEntry = "status_page\tP1\tdefault\t" + ledgerRun + "_status_page\t\t" + ledgerServer + "\n"

// Teardown deletes the ledger's page by its ID, and nothing else of a listing full of the run's prefix.
func TestLedgerDeletesOnlyItsOwnEntries(t *testing.T) {
	ledger := pageEntry
	list := `{"pages":[{"id":"P1","name":"` + ledgerRun + `_status_page"},{"id":"P9","name":"` + ledgerRun + `_status_page"},` +
		`{"id":"P8","name":"` + ledgerRun + `_other"},{"id":"P7","name":"someone_else"}],"total":4}`
	out, writes := runLedger(t, &ledger, map[string]string{"/api/default/status_pages": list}, "ledger_sweep")
	if len(writes) != 1 || writes[0] != "DELETE /api/default/status_pages/P1" || !strings.Contains(out, "failed=0") {
		t.Fatalf("teardown must delete exactly the ledger's page: %q\n%s", writes, out)
	}
}

// A hostile or broken listing never lets teardown delete, not even the ledger's own object.
func TestLedgerRefusesAHostileInventory(t *testing.T) {
	for name, list := range map[string]string{
		"renamed":   `{"pages":[{"id":"P1","name":"someone_else"}],"total":1}`,
		"empty":     ``,
		"blank":     " \n\t",
		"truncated": `{"pages":[{"id":"P1","name":"` + ledgerRun + `_status_page"}],"total":2}`,
		"malformed": `{"pages":[{"id":"P1","name":"` + ledgerRun + `_status_page"}`,
		"twoDocs":   `{"pages":[],"total":0}{"pages":[{"id":"P1","name":"` + ledgerRun + `_status_page"}],"total":1}`,
		"noList":    `{"total":0}`,
	} {
		ledger := pageEntry
		out, writes := runLedger(t, &ledger, map[string]string{"/api/default/status_pages": list}, "ledger_sweep")
		if len(writes) != 0 {
			t.Fatalf("%s: a hostile inventory led to %q\n%s", name, writes, out)
		}
	}
}

// A missing ledger, or an entry that is not the run's, deletes nothing and fails the run.
func TestLedgerMissingOrMalformedDeletesNothing(t *testing.T) {
	list := map[string]string{"/api/default/status_pages": `{"pages":[{"id":"P1","name":"someone_else"},{"id":"P2","name":"` +
		ledgerRun + `_status_page"}],"total":2}`}
	out, writes := runLedger(t, nil, list, "ledger_sweep")
	if len(writes) != 0 || !strings.Contains(out, "missing or unreadable") || strings.Contains(out, "failed=0") {
		t.Fatalf("a missing ledger: %q\n%s", writes, out)
	}
	for name, entry := range map[string]string{
		"foreignName": "status_page\tP1\tdefault\tsomeone_else\t\t" + ledgerServer + "\n",
		"otherOrg":    "status_page\tP2\tother\t" + ledgerRun + "_status_page\t\t" + ledgerServer + "\n",
		"noID":        "status_page\t\tdefault\t" + ledgerRun + "_status_page\t\t" + ledgerServer + "\n",
		"unknownKind": "user\tP2\tdefault\t" + ledgerRun + "_status_page\t\t" + ledgerServer + "\n",
	} {
		out, writes := runLedger(t, &entry, list, "ledger_sweep")
		if len(writes) != 0 || strings.Contains(out, "failed=0") {
			t.Fatalf("%s: a malformed entry led to %q\n%s", name, writes, out)
		}
	}
}

// An entry deletes the object where the listing shows it now, newest entry first, and an integration by its own ID.
func TestLedgerDeletesWhereTheObjectIsNow(t *testing.T) {
	ledger := "folder_alerts\tF1\tdefault\t" + ledgerRun + "_alerts_a\t\t" + ledgerServer + "\n" +
		"alert\tA1\tdefault\t" + ledgerRun + "_alert_raw\t\t" + ledgerServer + "\n" +
		"incident_integration\tI1\tdefault\t" + ledgerRun + "_ii\t\t" + ledgerServer + "\n" +
		"incident_integration\tI2\tdefault\t" + ledgerRun + "_ii_gone\t\t" + ledgerServer + "\n"
	stubs := map[string]string{
		"/api/v2/default/folders/alerts":                    `{"list":[{"folderId":"F1","name":"` + ledgerRun + `_alerts_a"}]}`,
		"/api/v2/default/alerts":                            `{"list":[{"alert_id":"A1","name":"` + ledgerRun + `_alert_raw","folder_id":"F2"}]}`,
		"/api/v2/default/incidents/integrations/I1/senders": `[]`,
	}
	out, writes := runLedger(t, &ledger, stubs, "ledger_sweep")
	want := []string{"DELETE /api/v2/default/incidents/integrations/I1", "DELETE /api/v2/default/alerts/A1?folder=F2",
		"DELETE /api/v2/default/folders/alerts/F1"}
	if strings.Join(writes, "\n") != strings.Join(want, "\n") {
		t.Fatalf("deletes %q, want %q\n%s", writes, want, out)
	}
}

// DP-16, DP-25: a page enters the ledger only with the ID its create answered with, never by a name a later listing shows,
// and never with an ID that is not one path segment; a kind still recorded from a listing needs exactly one object of the name.
func TestLedgerRecordNeedsTheCreatesID(t *testing.T) {
	empty := ""
	other := `{"pages":[{"id":"Other","name":"` + ledgerRun + `_status_page"}],"total":1}`
	out, _ := runLedger(t, &empty, map[string]string{"/api/default/status_pages": other},
		`record status_page "${P}_status_page" "" P1; cat "$ledger"`)
	if !strings.Contains(out, "status_page\tP1\tdefault\t"+ledgerRun+"_status_page\t-\t"+ledgerServer) || !strings.Contains(out, "failed=0") {
		t.Fatalf("record of a created page:\n%s", out)
	}
	for name, step := range map[string]string{
		"noID":      `record status_page "${P}_status_page"; cat "$ledger"`,
		"dotDot":    `record status_page "${P}_status_page" "" "../other"; cat "$ledger"`,
		"slash":     `record status_page "${P}_status_page" "" "P1/x"; cat "$ledger"`,
		"badParent": `record status_page_domain "${P//_/-}.o2e2e.invalid" "../P1" D1; cat "$ledger"`,
	} {
		out, _ := runLedger(t, &empty, map[string]string{"/api/default/status_pages": other}, step)
		if strings.Contains(out, "status_page\t") || strings.Contains(out, "failed=0") {
			t.Fatalf("%s: recorded without a create's valid ID:\n%s", name, out)
		}
	}
	two := `{"list":[{"alert_id":"A1","name":"` + ledgerRun + `_alert_raw","folder_id":"F"},{"alert_id":"A9","name":"` + ledgerRun + `_alert_raw","folder_id":"F"}]}`
	out, _ = runLedger(t, &empty, map[string]string{"/api/v2/default/alerts": two}, `record alert "${P}_alert_raw"; cat "$ledger"`)
	if strings.Contains(out, "alert\tA") || strings.Contains(out, "failed=0") {
		t.Fatalf("a name listed twice must not be recorded:\n%s", out)
	}
	out, _ = runLedger(t, &empty, map[string]string{}, `record status_page "someone_else" "" P1; cat "$ledger"`)
	if strings.Contains(out, "status_page\t") || strings.Contains(out, "failed=0") {
		t.Fatalf("a name without the run's prefix must not be recorded:\n%s", out)
	}
}

// R2-F1: an object without a parent, recorded by record, is deleted by the sweep: its empty parent does not shift the server column.
func TestLedgerSweepsAParentlessEntry(t *testing.T) {
	empty := ""
	stubs := map[string]string{
		"/api/default/alerts/templates": `[{"name":"` + ledgerRun + `_tpl"}]`,
		"/api/v2/default/alerts":        `{"list":[{"alert_id":"A1","name":"` + ledgerRun + `_alert","folder_id":"F2"}]}`,
	}
	out, writes := runLedger(t, &empty, stubs, `record template "${P}_tpl"; record alert "${P}_alert" "" A1; ledger_sweep`)
	want := []string{"DELETE /api/v2/default/alerts/A1?folder=F2", "DELETE /api/default/alerts/templates/" + ledgerRun + "_tpl"}
	if strings.Join(writes, "\n") != strings.Join(want, "\n") || !strings.Contains(out, "failed=0") {
		t.Fatalf("deletes %q, want %q\n%s", writes, want, out)
	}
}

// DP-16: teardown deletes only the ledger's exact ID: a listing that shows the name under another ID, or the ID twice, deletes nothing.
func TestLedgerDeletesOnlyAnExactMatch(t *testing.T) {
	for name, list := range map[string]string{
		"relisted":  `{"pages":[{"id":"Other","name":"` + ledgerRun + `_status_page"}],"total":1}`,
		"ambiguous": `{"pages":[{"id":"P1","name":"` + ledgerRun + `_status_page"},{"id":"P1","name":"someone_else"}],"total":2}`,
	} {
		ledger := pageEntry
		out, writes := runLedger(t, &ledger, map[string]string{"/api/default/status_pages": list}, "ledger_sweep")
		if len(writes) != 0 {
			t.Fatalf("%s: teardown deleted %q\n%s", name, writes, out)
		}
	}
	for name, entry := range map[string]string{
		"unsafeID":    "status_page\t../other\tdefault\t" + ledgerRun + "_status_page\t\t" + ledgerServer + "\n",
		"otherServer": "status_page\tP1\tdefault\t" + ledgerRun + "_status_page\t\thttps://elsewhere.invalid\n",
		"noServer":    "status_page\tP1\tdefault\t" + ledgerRun + "_status_page\t\n",
	} {
		list := `{"pages":[{"id":"P1","name":"` + ledgerRun + `_status_page"},{"id":"../other","name":"` + ledgerRun + `_status_page"}],"total":2}`
		out, writes := runLedger(t, &entry, map[string]string{"/api/default/status_pages": list}, "ledger_sweep")
		if len(writes) != 0 || strings.Contains(out, "failed=0") {
			t.Fatalf("%s: a malformed entry led to %q\n%s", name, writes, out)
		}
	}
}

// DP-24: a round trip records the recreated object as soon as its create succeeds, so a failing diff does not lose it.
func TestRoundTripRecordsTheReplacementBeforeTheDiff(t *testing.T) {
	empty := ""
	src, err := os.ReadFile("remote.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "roundtrip() {")
	end := strings.Index(text[start:], "\n}\n")
	step := text[start:start+end+3] + `
guard() { :; }
o2() { case "$1" in diff) return 1 ;; esac; return 0; }
record() { echo "record $*" >>"${work}/recorded"; }
o2=o2
roundtrip pipeline "${P}_pipe_crd"
cat "${work}/recorded"`
	out, _ := runLedger(t, &empty, map[string]string{}, step)
	if !strings.Contains(out, "record pipeline "+ledgerRun+"_pipe_crd") || !strings.Contains(out, "FAIL    pipeline") {
		t.Fatalf("the recreated pipeline is missing from the ledger after the diff failed:\n%s", out)
	}
}

// DP-18: an incident integration is recorded only from the ID file its create wrote, never from message text, and a create that
// failed after the server confirmed it (such as its --disabled step) is still recorded.
func TestIncidentRecordComesOnlyFromTheIDFile(t *testing.T) {
	src, err := os.ReadFile("remote-enterprise.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	start := strings.Index(text, "incident_id_file() {")
	end := strings.Index(text[start:], "\n# member_team")
	funcs := text[start : start+end]
	for name, c := range map[string]struct{ setup, want, banned string }{
		"errorText": {`echo "created with ID OTHER; senders post to x" >"${work}/err"`, "", "OTHER"},
		"partial":   {`printf 'I2\n' >"$(incident_id_file "${P}_ii")"; echo "Error: failed to disable" >"${work}/err"`, "incident_integration\tI2", ""},
		"unsafe":    {`printf '../I2\n' >"$(incident_id_file "${P}_ii")"`, "", "I2"},
	} {
		empty := ""
		out, _ := runLedger(t, &empty, map[string]string{}, funcs+"\n"+c.setup+"\nrecord_incident \"${P}_ii\"; cat \"$ledger\"")
		if (c.want != "" && !strings.Contains(out, c.want)) || (c.banned != "" && strings.Contains(out, "incident_integration\t")) {
			t.Fatalf("%s: the ledger after record_incident:\n%s", name, out)
		}
	}
}
