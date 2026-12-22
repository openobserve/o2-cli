package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// stubs are the commands remote.sh runs, replaced so no server is reached and every write is recorded in $STUB_LOG
var stubs = map[string]string{
	"date": `#!/usr/bin/env bash
[[ "$*" == *%Y%m%d%H%M%S* ]] && { echo 20261221000000; exit 0; }
exec /bin/date "$@"
`,
	"go": `#!/usr/bin/env bash
out=""
while [[ $# -gt 0 ]]; do [[ "$1" == -o ]] && out="$2"; shift; done
printf '#!/usr/bin/env bash\necho "o2 $*" >>"$STUB_LOG"\n' >"$out"
chmod +x "$out"
`,
	"curl": `#!/usr/bin/env bash
cat >/dev/null
method=GET out=/dev/null url=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    -X) method="$2"; shift ;;
    -o) out="$2"; shift ;;
    -w | -K | -H | --data-binary) shift ;;
    -*) ;;
    *) url="$1" ;;
  esac
  shift
done
if [[ -n "${STUB_FAIL_URL:-}" && "$url" == *"$STUB_FAIL_URL"* ]]; then
  printf '%s' "${STUB_FAIL_BODY-{\}}" >"$out"; printf '%s' "$STUB_FAIL_STATUS"; exit 0
elif [[ "$method" != GET ]]; then
  echo "curl $method $url" >>"$STUB_LOG"; echo '{}' >"$out"
elif [[ "$url" == *"/streams?type=logs"* ]]; then
  cat "$STUB_STREAMS" >"$out"
elif [[ "$url" == */status_pages ]]; then
  echo '{"pages":[],"total":0}' >"$out"
elif [[ ("$url" == */reports && "$url" != */folders/reports) || "$url" == */anomaly_detection || "$url" == */oncall/teams || "$url" == */oncall/ownership ]]; then
  echo '[]' >"$out"
elif [[ "$url" == */config ]]; then
  echo '{}' >"$out"
else
  echo '{"list":[],"dashboards":[],"views":[],"checks":[],"items":[],"patterns":[]}' >"$out"
fi
printf 200
`,
}

// runRemote runs remote.sh against the stubs, with the logs streams of streams, and returns its output, the recorded calls and its error
func runRemote(t *testing.T, streams string, env ...string) (string, []string, error) {
	t.Helper()
	for _, tool := range []string{"bash", "jq", "perl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range stubs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	streamsFile := filepath.Join(dir, "streams.json")
	if err := os.WriteFile(streamsFile, []byte(streams), 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "calls.log")

	cmd := exec.Command("bash", "./remote.sh")
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "STUB_LOG="+log, "STUB_STREAMS="+streamsFile,
		"O2_E2E_ENDPOINT=https://stub-endpoint.invalid", "O2_E2E_ORG=stub-org-name", "O2_E2E_USERNAME=stub-user-name", "O2_E2E_PASSWORD=stub-password-value")
	cmd.Env = append(cmd.Env, env...)
	out, err := cmd.CombinedOutput()
	calls, _ := os.ReadFile(log)
	return string(out), strings.Split(string(calls), "\n"), err
}

// deletes are the recorded calls that delete something
func deletes(calls []string) []string {
	var out []string
	for _, line := range calls {
		if strings.Contains(line, "delete") || strings.Contains(line, "DELETE") {
			out = append(out, line)
		}
	}
	return out
}

// TestRemoteCollisionDeletesNothing makes the preflight find an object with the run's prefix, which is not the run's to delete.
func TestRemoteCollisionDeletesNothing(t *testing.T) {
	// The prefix ends in four random hex digits, so every one of them collides.
	var names []string
	for i := 0; i < 65536; i++ {
		names = append(names, fmt.Sprintf(`{"name":"o2e2e_20261221000000_%04x_stream_cli"}`, i))
	}
	out, calls, err := runRemote(t, `{"list":[`+strings.Join(names, ",")+`]}`)
	if err == nil || !strings.Contains(out, "already exist; aborting before creating anything") {
		t.Fatalf("the preflight must abort on the collision: %v\n%s", err, out)
	}
	if d := deletes(calls); len(d) != 0 {
		t.Fatalf("an aborted run deleted an object it did not create: %q\n%s", d, out)
	}
}

// TestRemoteFailedInventoryDeletesNothing fails a listing the preflight needs, which could hide an object with the run's prefix.
func TestRemoteFailedInventoryDeletesNothing(t *testing.T) {
	for _, tc := range []struct{ url, status, want string }{
		{"/streams?type=logs", "503", "listing failed for: stream_logs <HTTP 503>"},
		{"/streams?type=logs", "403", "listing failed for: stream_logs <HTTP 403>"},
		{"/config", "503", "GET /config failed (HTTP 503)"},
	} {
		t.Run(tc.url+" "+tc.status, func(t *testing.T) {
			out, calls, err := runRemote(t, `{"list":[]}`, "STUB_FAIL_URL="+tc.url, "STUB_FAIL_STATUS="+tc.status)
			if err == nil || !strings.Contains(out, tc.want) || !strings.Contains(out, "teardown skipped") {
				t.Fatalf("the preflight must abort before owning anything: %v\n%s", err, out)
			}
			if d := deletes(calls); len(d) != 0 {
				t.Fatalf("a run whose inventory failed deleted %q\n%s", d, out)
			}
		})
	}
}

// TestRemoteUnsupportedKindDeletesNothing lets the preflight pass with an API the server does not offer, then fails the run,
// whose ledger is empty, so teardown deletes nothing.
func TestRemoteUnsupportedKindDeletesNothing(t *testing.T) {
	out, calls, _ := runRemote(t, `{"list":[]}`, "STUB_FAIL_URL=/synthetics", "STUB_FAIL_STATUS=404")
	if !strings.Contains(out, "not offered by this server: folder_synthetics synthetic") || !strings.Contains(out, "--- teardown") {
		t.Fatalf("the preflight must pass and name the kind it could not list:\n%s", out)
	}
	if d := deletes(calls); len(d) != 0 {
		t.Fatalf("teardown deleted what the run's ledger does not hold: %q\n%s", d, out)
	}
}

// TestRemotePartialPageInventoryDeletesNothing answers the preflight's page listing with less than all pages, or with no list.
func TestRemotePartialPageInventoryDeletesNothing(t *testing.T) {
	for name, body := range map[string]string{
		"partial":    `{"pages":[{"id":"x1","name":"someone_else"}],"total":2}`,
		"noList":     `{"total":0}`,
		"noName":     `{"pages":[{"id":"x1"}],"total":1}`,
		"notJSON":    `<html>busy</html>`,
		"notTotal":   `{"pages":[{"id":"x1","name":"someone_else"}],"total":"1"}`,
		"empty":      ``,
		"whitespace": "  \n\t",
		"twoDocs":    `{"pages":[],"total":0}{"pages":[],"total":0}`,
	} {
		t.Run(name, func(t *testing.T) {
			out, calls, err := runRemote(t, `{"list":[]}`, "STUB_FAIL_URL=/status_pages", "STUB_FAIL_STATUS=200", "STUB_FAIL_BODY="+body)
			if err == nil || !strings.Contains(out, "listing failed for: status_page <HTTP 200") || !strings.Contains(out, "teardown skipped") {
				t.Fatalf("the preflight must abort on an incomplete page inventory: %v\n%s", err, out)
			}
			if d := deletes(calls); len(d) != 0 {
				t.Fatalf("a run whose page inventory was incomplete deleted %q\n%s", d, out)
			}
		})
	}
}

// DP-17: a stream listing without its list is a failed inventory, never an empty one, so the run stops before it ingests or deletes.
func TestRemoteStreamListWithoutItsListDeletesNothing(t *testing.T) {
	for name, body := range map[string]string{"noList": `{"total":0}`, "notArray": `{"list":{}}`, "empty": `{}`} {
		t.Run(name, func(t *testing.T) {
			out, calls, err := runRemote(t, `{"list":[]}`, "STUB_FAIL_URL=/streams?type=logs", "STUB_FAIL_STATUS=200", "STUB_FAIL_BODY="+body)
			if err == nil || !strings.Contains(out, "listing failed for: stream_logs") || !strings.Contains(out, "teardown skipped") {
				t.Fatalf("the preflight accepted a stream reply without its list: %v\n%s", err, out)
			}
			if d := deletes(calls); len(d) != 0 {
				t.Fatalf("a run whose stream inventory had no list deleted %q\n%s", d, out)
			}
		})
	}
}
