#!/usr/bin/env bash
# Smoke test of the o2 CLI against a live server, configured only through OPENOBSERVE_* variables.
# Usage: cli.sh PORT USER PASSWORD   (run after run.sh has applied the examples)
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
port="$1" user="$2" pass="$3"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

o2="${work}/o2"
(cd "$root" && go build -o "$o2" ./cmd/cli)
export HOME="$work"
export OPENOBSERVE_ENDPOINT="http://127.0.0.1:${port}/"
export OPENOBSERVE_USERNAME="$user"
export OPENOBSERVE_PASSWORD="$pass"
export OPENOBSERVE_ORG_ID=default

rc=0
check() {
  local what="$1"; shift
  if out=$("$@" 2>"${work}/err"); then
    echo "ok      ${what}"
  else
    echo "FAIL    ${what}: $(cat "${work}/err")"; rc=1
  fi
}
json() {
  local what="$1"; shift
  if "$@" -o json 2>"${work}/err" | jq -e . >/dev/null; then
    echo "ok      ${what} (stdout is JSON)"
  else
    echo "FAIL    ${what}: $(cat "${work}/err")"; rc=1
  fi
}

json "status" "$o2" status
check "list organizations" "$o2" list organizations
for kind in alert dashboard function destination template pipeline; do
  json "${kind} list" "$o2" "$kind" list
done
check "folder list dashboards" "$o2" folder list --type dashboards

sed -e 's/name: basic-transformation/name: cli-function/' -e 's/name: "basic_transformation"/name: "cli_function"/' \
  "${root}/examples/functions/basic-function.yaml" > "${work}/fn.yaml"
check "function create (CRD file)" "$o2" function create -f "${work}/fn.yaml" --crd
check "function get" "$o2" function get cli_function
check "function delete" "$o2" function delete cli_function

check "dashboard create" "$o2" dashboard create -f "${root}/examples/dashboards/dashboard2.yaml" --crd --folder cli_e2e
id=$("$o2" dashboard list --folder cli_e2e -o json 2>/dev/null | jq -r '[.. | objects | (.dashboardId? // .dashboard_id? // .id?) | select(. != null)][0] // empty')
if [[ -n "$id" ]]; then
  check "dashboard get ${id}" "$o2" dashboard get "$id"
  sed -e 's/folderName: .*/folderName: "cli_e2e_moved"/' "${root}/examples/dashboards/dashboard2.yaml" > "${work}/dash.yaml"
  check "folder create cli_e2e_moved" "$o2" folder create cli_e2e_moved --type dashboards
  check "dashboard update (folder move)" "$o2" dashboard update "$id" -f "${work}/dash.yaml"
  moved=$("$o2" dashboard list --folder cli_e2e_moved -o json 2>/dev/null | jq -r --arg id "$id" '[.. | strings | select(. == $id)][0] // empty')
  if [[ "$moved" == "$id" ]]; then echo "ok      dashboard update kept id ${id}"; else echo "FAIL    dashboard update: id ${id} not in cli_e2e_moved"; rc=1; fi
  check "dashboard delete" "$o2" dashboard delete "$id"
else
  echo "FAIL    dashboard list --folder cli_e2e returned no id"; rc=1
fi

check "alert disable" "$o2" alert disable scheduled-sql-logs-alert
check "alert enable" "$o2" alert enable scheduled-sql-logs-alert
check "pipeline pause (upper case)" "$o2" pipeline pause SQL-QUERY-PIPELINE1
check "pipeline resume" "$o2" pipeline resume sql-query-pipeline1

if "$o2" function get does_not_exist >"${work}/out" 2>"${work}/err"; then
  echo "FAIL    missing function reported success"; rc=1
elif [[ $(wc -l <"${work}/err") -eq 1 && ! -s "${work}/out" ]]; then
  echo "ok      errors are one stderr line with exit 1"
else
  echo "FAIL    error output: $(cat "${work}/out" "${work}/err" | head -5)"; rc=1
fi
exit "$rc"
