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
if [[ "$method" != GET ]]; then
  echo "curl $method $url" >>"$STUB_LOG"; echo '{}' >"$out"
elif [[ "$url" == *"/streams?type=logs"* ]]; then
  cat "$STUB_STREAMS" >"$out"
else
  echo '{}' >"$out"
fi
printf 200
`,
}

// TestRemoteCollisionDeletesNothing makes the preflight find an object with the run's prefix, which is not the run's to delete.
func TestRemoteCollisionDeletesNothing(t *testing.T) {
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
	// The prefix ends in four random hex digits, so every one of them collides.
	var names []string
	for i := 0; i < 65536; i++ {
		names = append(names, fmt.Sprintf(`{"name":"o2e2e_20261221000000_%04x_stream_cli"}`, i))
	}
	streams := filepath.Join(dir, "streams.json")
	if err := os.WriteFile(streams, []byte(`{"list":[`+strings.Join(names, ",")+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(dir, "calls.log")

	cmd := exec.Command("bash", "./remote.sh")
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "STUB_LOG="+log, "STUB_STREAMS="+streams,
		"O2_E2E_ENDPOINT=https://stub-endpoint.invalid", "O2_E2E_ORG=stub-org-name", "O2_E2E_USERNAME=stub-user-name", "O2_E2E_PASSWORD=stub-password-value")
	out, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(out), "already exist; aborting before creating anything") {
		t.Fatalf("the preflight must abort on the collision: %v\n%s", err, out)
	}
	calls, _ := os.ReadFile(log)
	for _, line := range strings.Split(string(calls), "\n") {
		if strings.Contains(line, "delete") || strings.Contains(line, "DELETE") {
			t.Fatalf("an aborted run deleted an object it did not create: %q\n%s", line, out)
		}
	}
}
