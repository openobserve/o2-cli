package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hookAccountPassword is the account password the stubbed hooks run with; no process argument or file may hold it
const hookAccountPassword = "acct-pa55word"

// hookPrelude gives a sourced hook the variables and helpers of the script that runs it, with o2, curl and jq stubbed
const hookPrelude = `set -euo pipefail
passed=0
failed=0
ok() { echo "ok      $1"; passed=$((passed + 1)); }
bad() { echo "FAIL    $1"; failed=$((failed + 1)); }
check() {
  local what="$1"; shift
  if "$@" >"${work}/out" 2>"${work}/err"; then ok "$what"; last_ok=1; else bad "${what}: $(tail -n 3 "${work}/err")"; last_ok=0; fi
}
expect() {
  local what="$1" filter="$2"; shift 2
  if "$@" -o json 2>"${work}/err" >"${work}/out" && jq -e "$filter" "${work}/out" >/dev/null; then ok "$what"; else bad "$what"; fi
}
fails() {
  local what="$1" pattern="$2"; shift 2
  local rc=0
  "$@" >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq 1 && ! -s "${work}/out" && $(wc -l <"${work}/err") -eq 1 ]] && grep -q -- "$pattern" "${work}/err"; then ok "$what"; else bad "${what}: rc=${rc}"; fi
}
listed() { [[ -z "${STUB_UNLISTED:-}" ]]; }
source "$HOOK"
echo "passed=${passed} failed=${failed}"
`

// hookStubs answer the requests and commands the status page hooks run, logging each one's arguments to ${STUB_STATE}/calls.
// STUB_HTTP_CODE answers every request with that status, STUB_DOMAIN_CODE and STUB_DOMAIN_BODY the claim; STUB_LIST_FAIL fails the claim list after
// the release, STUB_EXPORT_FAIL a plain export, and STUB_NO_RECORD_VALUE and STUB_EMPTY_VERIFY leave fields out of a claim.
var hookStubs = map[string]string{
	"curl": `#!/usr/bin/env bash
state="$STUB_STATE"
echo "curl $*" >>"${state}/calls"
out="" code="${STUB_HTTP_CODE:-200}" method=GET url="" body="" prev=""
for a in "$@"; do
  case "$prev" in
    -o) out="$a" ;;
    -X) method="$a" ;;
    --data-binary) body="$a" ;;
  esac
  prev="$a"
  [[ "$a" == http* ]] && url="$a"
done
[[ "$(cat)" == "user = \"${user}:${pass}\"" ]] && echo "account config on stdin" >>"${state}/calls"
data=""
[[ "$body" == @* ]] && data="$(cat "${body#@}")"
[[ "$data" == *'"password"'* ]] && echo "password body through ${body}" >>"${state}/calls"
reply='{}'
case "$method $url" in
  "POST "*/status_pages)
    name="${data#*\"name\": \"}"; printf '%s' "${name%%\"*}" >"${state}/name"
    reply='{"id":"P1","visibility":0}' ;;
  "POST "*/domains)
    host="${data#*\"domain\": \"}"; printf '%s' "${host%%\"*}" >"${state}/host"
    code="${STUB_DOMAIN_CODE:-$code}"; reply='{"id":"D1"}'
    [[ -n "${STUB_DOMAIN_BODY:-}" ]] && reply="$STUB_DOMAIN_BODY" ;;
  "DELETE "*/domains/D1) touch "${state}/released" ;;
  "DELETE "*/status_pages/P1) touch "${state}/deleted" ;;
esac
[[ -n "$out" ]] && printf '%s' "$reply" >"$out"
printf '%s' "$code"
`,
	"jq": `#!/usr/bin/env bash
echo "jq $*" >>"${STUB_STATE}/calls"
exec "$REAL_JQ" "$@"
`,
	"o2": `#!/usr/bin/env bash
state="$STUB_STATE"
echo "o2 $*" >>"${state}/calls"
name="$(cat "${state}/name" 2>/dev/null || true)"
vis=draft num=0 set=false
[[ "$HOOK" == enterprise.d/* ]] && vis=password num=2 set=true
readonly_msg="status pages are managed by the o2-k8s-operator; the o2 CLI reads them only"
case "$*" in
  "status-page list"*)
    [[ "${STUB_HTTP_CODE:-200}" == 404 ]] && { echo "Error: status pages are switched off on this OpenObserve server" >&2; exit 1; }
    printf '[{"id":"P1","name":"%s","visibility":%s,"password_set":%s}]\n' "$name" "$num" "$set" ;;
  "status-page get"*)
    [[ -e "${state}/deleted" ]] && { echo "Error: status page 'P1' not found" >&2; exit 1; }
    case "$*" in
      *"-o crd") printf 'kind: StatusPage\nspec:\n  name: %s\n  visibility: %s\n  passwordSecretRef:\n    name: %s-0123abcd-password\n  branding:\n    logoImage: aGVsbG8=\n' \
        "$name" "$vis" "${name//_/-}" ;;
      *"-o json") printf '{"id":"P1","visibility":%s,"password_set":%s,"components":[{"id":"C1","name":"API"}]}\n' "$num" "$set" ;;
      *) printf 'ID:          P1\nVisibility:  %s\nPassword:    (%s)\n' "$vis" "$set" | sed 's/(true)/(set)/; s/(false)/-/' ;;
    esac ;;
  "export --kind status-page --name-prefix"*) printf 'kind: StatusPage\nspec:\n  name: %s\n  visibility: %s\n' "$name" "$vis" ;;
  "export --kind status-page,status-page-domain"*) printf 'kind: StatusPage\n---\nkind: StatusPageDomain\nspec:\n  statusPageRef: p\n' ;;
  "export --kind status-page-domain --name-prefix"*) printf 'kind: StatusPageDomain\nspec:\n  statusPageId: P1\n' ;;
  "export"*)
    [[ -n "${STUB_EXPORT_FAIL:-}" ]] && { echo "Error: failed to export status pages" >&2; exit 1; }
    printf 'kind: StatusPage\n' ;;
  "template create"*|"delete template"*) ;;
  "get template "*) printf 'kind: AlertTemplate\nmetadata:\n  name: %s\n' "$3" ;;
  "apply "*|"diff "*)
    i=0 other=""
    while IFS= read -r k; do
      i=$((i + 1))
      case "$k" in
        "kind: StatusPage"|"kind: StatusPageDomain") echo "Warning: ${3}#${i}: skipped ${k#kind: } p: ${readonly_msg}" >&2 ;;
        *) other="$(sed -n '/^kind: AlertTemplate$/,$ s/^  name: //p' "$3" | head -n 1)" ;;
      esac
    done < <(grep '^kind: ' "$3")
    if [[ -z "$other" ]]; then
      echo "Error: ${3} hold only status pages, custom domains or Secrets, none of which the o2 CLI writes; nothing to apply" >&2
      [[ "$1" == diff ]] && exit 2
      exit 1
    fi
    if [[ "$1" == diff ]]; then echo "template/${other}: no differences"; else echo "unchanged template/${other}"; fi ;;
  "status-page domain list"*)
    [[ "$HOOK" == cli.d/* ]] && { echo "Error: custom domains requires OpenObserve Enterprise" >&2; exit 1; }
    if [[ -e "${state}/released" ]]; then
      [[ -n "${STUB_LIST_FAIL:-}" ]] && { echo "Error: failed to list the custom domains" >&2; exit 1; }
      echo '[]'
      exit 0
    fi
    name='"record_name":"_verify.example.invalid",'
    [[ -n "${STUB_NO_RECORD_NAME:-}" ]] && name=""
    [[ -n "${STUB_BLANK_RECORD_NAME:-}" ]] && name='"record_name":"   ",'
    value='"record_value":"v",'
    [[ -n "${STUB_BLANK_RECORD_VALUE:-}" ]] && value='"record_value":"   ",'
    [[ -n "${STUB_NO_RECORD_VALUE:-}" ]] && value=""
    printf '[{"id":"D1","domain":"%s","verification_state":"pending","record_type":"TXT",%s%s"serving_state":"pending"}]\n' "$(cat "${state}/host")" "$name" "$value" ;;
  "status-page domain verify"*)
    if [[ -n "${STUB_EMPTY_VERIFY:-}" ]]; then echo '{}'; else echo '{"id":"D1","verification_state":"pending"}'; fi ;;
  *) echo "Error: the stub does not answer o2 $*" >&2; exit 3 ;;
esac
exit 0
`,
}

// hookRun is a hook's output, the commands and requests it ran with their arguments, and the directories it could write to
type hookRun struct {
	output, calls string
	dirs          []string
}

// diskHolds is true when a file the hook could write holds text
func (h hookRun) diskHolds(text string) bool {
	found := false
	for _, d := range h.dirs {
		_ = filepath.Walk(d, func(path string, info os.FileInfo, err error) error {
			if err == nil && info.Mode().IsRegular() {
				if data, _ := os.ReadFile(path); strings.Contains(string(data), text) {
					found = true
				}
			}
			return nil
		})
	}
	return found
}

// runHook sources hook with the stubs and env, and returns its output, the calls it made and the directories it could write to
func runHook(t *testing.T, hook string, env ...string) hookRun {
	t.Helper()
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash is not installed")
	}
	realJQ, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("jq is not installed")
	}
	dir := t.TempDir()
	bin, work, state := filepath.Join(dir, "bin"), filepath.Join(dir, "work"), filepath.Join(dir, "state")
	for _, d := range []string{bin, work, state} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range hookStubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("bash", "-c", hookPrelude)
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "HOOK="+hook, "STUB_STATE="+state,
		"REAL_JQ="+realJQ, "work="+work, "o2="+filepath.Join(bin, "o2"), "port=1", "user=root@example.com", "pass="+hookAccountPassword,
		"P=o2e2e_20261221000000_abcd", "org=default", "edition=enterprise")
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s did not run: %v\n%s", hook, err, out)
	}
	calls, _ := os.ReadFile(filepath.Join(state, "calls"))
	return hookRun{output: string(out), calls: string(calls), dirs: []string{work, state}}
}

// SP-22: only a missing status page route skips the local hooks; any other probe answer fails them.
func TestStatusPageHooksFailOnAnUnexpectedProbeAnswer(t *testing.T) {
	for _, hook := range []string{"cli.d/80-status-pages.sh", "enterprise.d/80-status-pages.sh"} {
		for _, code := range []string{"500", "401", "000"} {
			out := runHook(t, hook, "STUB_HTTP_CODE="+code).output
			if strings.Contains(out, "skip    status pages") || !strings.Contains(out, "FAIL    status pages") {
				t.Errorf("%s accepted HTTP %s:\n%s", hook, code, out)
			}
		}
		out := runHook(t, hook, "STUB_HTTP_CODE=404").output
		if !strings.Contains(out, "skip    status pages") || !strings.Contains(out, "failed=0") {
			t.Errorf("%s must skip a server without status page routes:\n%s", hook, out)
		}
	}
}

// R4: the local hooks make their page and claim through the raw API and only read them with the CLI, whose apply and diff skip them.
func TestStatusPageLocalHooksOnlyReadWithTheCLI(t *testing.T) {
	for hook, want := range map[string][]string{
		"cli.d/80-status-pages.sh": {"ok      status page get -o crd", "ok      apply skips a file of only a StatusPage", "ok      diff skips a file of only a StatusPage",
			"ok      diff skips the StatusPage and compares the template next to it", "ok      apply skips the StatusPage and applies the template next to it",
			"ok      custom domains need Enterprise", "ok      a deleted status page is gone"},
		"enterprise.d/80-status-pages.sh": {"ok      status page list: a password page with a password set", "ok      get -o crd keeps the password page a password page",
			"ok      export keeps the password page a password page", "ok      apply skips a password StatusPage and writes nothing",
			"ok      diff skips a password StatusPage", "ok      apply skips a StatusPageDomain document",
			"ok      the released claim is no longer listed", "ok      no status page output held the password"},
	} {
		run := runHook(t, hook)
		for _, w := range append(want, "failed=0") {
			if !strings.Contains(run.output, w) {
				t.Errorf("%s lacks %q:\n%s", hook, w, run.output)
			}
		}
		for _, banned := range []string{"status-page create", "status-page update", "status-page delete", "domain create", "domain delete", "--password-stdin"} {
			if strings.Contains(run.calls, "o2 "+banned) || strings.Contains(run.calls, " "+banned) {
				t.Errorf("%s ran %q:\n%s", hook, banned, run.calls)
			}
		}
	}
}

// DP-13: no account or page password is in any process's arguments; the account goes to curl on stdin and the page password in a
// request body through a pipe.
func TestStatusPageHooksKeepCredentialsOutOfArguments(t *testing.T) {
	for _, hook := range []string{"cli.d/80-status-pages.sh", "enterprise.d/80-status-pages.sh"} {
		run := runHook(t, hook)
		for _, line := range strings.Split(run.calls, "\n") {
			if strings.Contains(line, hookAccountPassword) || strings.Contains(line, `"password": "sp`) || strings.HasPrefix(line, "curl ") && strings.Contains(line, " -u ") {
				t.Fatalf("%s put a credential in a process's arguments: %s", hook, line)
			}
		}
		if !strings.Contains(run.calls, "account config on stdin") {
			t.Fatalf("%s did not hand curl the account on stdin:\n%s", hook, run.calls)
		}
	}
	if run := runHook(t, "enterprise.d/80-status-pages.sh"); !strings.Contains(run.calls, "password body through @/dev/fd/") {
		t.Fatalf("the page password must reach curl through a pipe:\n%s", run.calls)
	}
}

// DP-14: no account or page password is written to a file the hooks can write.
func TestStatusPageHooksKeepCredentialsOffDisk(t *testing.T) {
	for _, hook := range []string{"cli.d/80-status-pages.sh", "enterprise.d/80-status-pages.sh", "remote.d/70-status-pages.sh"} {
		run := runHook(t, hook)
		if run.diskHolds(hookAccountPassword) || run.diskHolds(`"password": "sp`) || run.diskHolds("stringData") {
			t.Fatalf("%s wrote a credential to disk:\n%s", hook, run.output)
		}
	}
}

// SP-23: a failed listing or export never counts as the absence a negative check looks for.
func TestStatusPageHooksNeedASuccessfulReadForAnAbsence(t *testing.T) {
	const hook = "enterprise.d/80-status-pages.sh"
	out := runHook(t, hook, "STUB_LIST_FAIL=1").output
	if strings.Contains(out, "ok      the released claim is no longer listed") || !strings.Contains(out, "FAIL    custom domain list after the release") {
		t.Errorf("a failed domain list passed:\n%s", out)
	}
	out = runHook(t, hook, "STUB_EXPORT_FAIL=1").output
	if strings.Contains(out, "ok      a plain export leaves custom domain claims out") || !strings.Contains(out, "FAIL    plain export") {
		t.Errorf("a failed plain export passed the exclusion check:\n%s", out)
	}
	if out := runHook(t, hook).output; !strings.Contains(out, "ok      a plain export leaves custom domain claims out") {
		t.Errorf("a plain export without claims must pass:\n%s", out)
	}
}

// ADV-13: a claim check fails when its DNS record value or verification state is missing, since jq reads a missing field as null.
func TestStatusPageHooksNeedTheClaimFields(t *testing.T) {
	const hook = "enterprise.d/80-status-pages.sh"
	for env, passed := range map[string]string{
		"STUB_NO_RECORD_VALUE=1":    "ok      custom domain list: pending, with its record",
		"STUB_NO_RECORD_NAME=1":     "ok      custom domain list: pending, with its record",
		"STUB_BLANK_RECORD_NAME=1":  "ok      custom domain list: pending, with its record",
		"STUB_BLANK_RECORD_VALUE=1": "ok      custom domain list: pending, with its record",
		"STUB_EMPTY_VERIFY=1":       "ok      custom domain verify",
	} {
		if out := runHook(t, hook, env).output; strings.Contains(out, passed) || strings.Contains(out, "failed=0") {
			t.Errorf("%s passed with %s:\n%s", hook, env, out)
		}
		if out := runHook(t, hook).output; !strings.Contains(out, passed) {
			t.Errorf("%s must pass a complete claim:\n%s", hook, out)
		}
	}
}

// #22: on the Enterprise fixture only the server's own "not enabled" answer skips the claim; an edition or other refusal fails.
func TestStatusPageEnterpriseHookFailsAnUnexpectedClaimRefusal(t *testing.T) {
	const hook = "enterprise.d/80-status-pages.sh"
	for _, env := range [][]string{
		{"STUB_DOMAIN_CODE=403", `STUB_DOMAIN_BODY={"code":403,"message":"Notices and Custom Domains require an enterprise license"}`},
		{"STUB_DOMAIN_CODE=400", `STUB_DOMAIN_BODY={"code":400,"message":"custom domains requires OpenObserve Enterprise"}`},
		{"STUB_DOMAIN_CODE=400", `STUB_DOMAIN_BODY={"code":400,"message":"bad request"}`},
		{"STUB_DOMAIN_CODE=400", `STUB_DOMAIN_BODY={"code":400,"message":"custom domains requires OpenObserve Enterprise","detail":"custom domains are not enabled on this installation"}`},
		{"STUB_DOMAIN_CODE=400", `STUB_DOMAIN_BODY={"code":400,"message":"Notices and Custom Domains require an enterprise license. Custom domains are not enabled on this installation."}`},
		{"STUB_DOMAIN_CODE=400", `STUB_DOMAIN_BODY={"code":400,"message":"Notices and Custom Domains require an enterprise license"} {"code":400,"message":"custom domains are not enabled on this installation"}`},
	} {
		out := runHook(t, hook, env...).output
		if strings.Contains(out, "skip    custom domains") || !strings.Contains(out, "FAIL    custom domain claim through the raw API") {
			t.Errorf("%v must fail the claim, not skip it:\n%s", env, out)
		}
	}
	out := runHook(t, hook, "STUB_DOMAIN_CODE=400",
		`STUB_DOMAIN_BODY={"code":400,"message":"validation: custom domains are not enabled on this installation"}`).output
	if !strings.Contains(out, "skip    custom domains") || !strings.Contains(out, "failed=0") {
		t.Errorf("a server with custom domains not enabled must skip them:\n%s", out)
	}
}

// R4: on a shared server the hook only lists status pages, in a pipe, and creates, writes and keeps nothing.
func TestStatusPageRemoteHookOnlyLists(t *testing.T) {
	const hook = "remote.d/70-status-pages.sh"
	run := runHook(t, hook)
	if !strings.Contains(run.output, "ok      status page list (read-only): 1 pages") || !strings.Contains(run.output, "failed=0") {
		t.Fatalf("the remote hook must list the pages:\n%s", run.output)
	}
	for _, line := range strings.Split(strings.TrimSpace(run.calls), "\n") {
		if strings.HasPrefix(line, "curl ") || (strings.HasPrefix(line, "o2 ") && line != "o2 status-page list -o json") {
			t.Fatalf("the remote hook ran more than the list: %s\n%s", line, run.calls)
		}
	}
	if run.diskHolds(`"id":"P1"`) {
		t.Fatal("the remote hook kept the listing in a file")
	}
	run = runHook(t, hook, "STUB_UNLISTED=1")
	if !strings.Contains(run.output, "SKIP    status pages") || strings.Contains(run.calls, "o2 ") {
		t.Fatalf("a server without status pages must be skipped without a call:\n%s\n%s", run.output, run.calls)
	}
}
