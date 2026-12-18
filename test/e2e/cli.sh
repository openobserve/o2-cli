#!/usr/bin/env bash
# Exercises the o2 CLI against a live server, configured only through OPENOBSERVE_* variables.
# Usage: cli.sh PORT USER PASSWORD   (run.sh starts the server and calls this)
set -euo pipefail

root="$(cd "$(dirname "$0")/../.." && pwd)"
port="$1" user="$2" pass="$3"
ex="${root}/examples"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

o2="${work}/o2"
(cd "$root" && go build -o "$o2" ./cmd/o2)
export HOME="$work"
export OPENOBSERVE_ENDPOINT="http://127.0.0.1:${port}/"
export OPENOBSERVE_USERNAME="$user"
export OPENOBSERVE_PASSWORD="$pass"
export OPENOBSERVE_ORG_ID=default
unset O2_PROFILE OPENOBSERVE_TLS_VERIFY

passed=0 failed=0
ok() { echo "ok      $1"; passed=$((passed + 1)); }
bad() { echo "FAIL    $1"; failed=$((failed + 1)); }

# check WHAT CMD...: the command must exit 0
check() {
  local what="$1"; shift
  if "$@" >"${work}/out" 2>"${work}/err"; then ok "$what"; else bad "${what}: $(tail -n 3 "${work}/err")"; fi
}
# json WHAT CMD...: the command must exit 0 and print valid JSON on stdout
json() {
  local what="$1"; shift
  if "$@" -o json 2>"${work}/err" >"${work}/out" && jq -e . "${work}/out" >/dev/null; then
    ok "${what} (stdout is JSON)"
  else
    bad "${what}: $(tail -n 3 "${work}/err")"
  fi
}
# expect WHAT JQ CMD...: the command's -o json output must satisfy the jq filter
expect() {
  local what="$1" filter="$2"; shift 2
  if "$@" -o json 2>"${work}/err" >"${work}/out" && jq -e "$filter" "${work}/out" >/dev/null; then
    ok "$what"
  else
    bad "${what}: $(head -c 300 "${work}/out") $(tail -n 2 "${work}/err")"
  fi
}
# fails WHAT PATTERN CMD...: the command must exit 1 with one stderr line matching PATTERN and nothing on stdout
fails() {
  local what="$1" pattern="$2"; shift 2
  local rc=0
  "$@" >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq 1 && ! -s "${work}/out" && $(wc -l <"${work}/err") -eq 1 ]] && grep -q -- "$pattern" "${work}/err"; then
    ok "$what"
  else
    bad "${what}: rc=${rc} $(head -c 300 "${work}/out") $(head -n 3 "${work}/err")"
  fi
}
# none WHAT CMD...: an empty list prints nothing on stdout, even with -o json, and a warning on stderr
none() {
  local what="$1"; shift
  if "$@" -o json 2>"${work}/err" >"${work}/out" && [[ ! -s "${work}/out" ]] && grep -q "No .* found" "${work}/err"; then
    ok "$what"
  else
    bad "${what}: $(head -c 300 "${work}/out") $(tail -n 2 "${work}/err")"
  fi
}
api() { curl -fsS -u "${user}:${pass}" "http://127.0.0.1:${port}$1"; }

echo "--- connection"
expect "status reports an authenticated server" '.authenticated == true and .build_type != ""' "$o2" status
check "list organizations" "$o2" list organizations
fails "wrong password is one error line, exit 1" "401" env OPENOBSERVE_PASSWORD=wrong "$o2" list template

echo "--- templates (raw and CRD)"
check "template create (raw JSON)" "$o2" template create -f "${ex}/alerttemplates/raw/http-alert-template.json"
check "template create (CRD)" "$o2" create template -f "${ex}/alerttemplates/http-alert-template.yaml" --crd
expect "template list has both" '[.[].name] | index("http-alert-raw") and index("http-critical-alert")' "$o2" template list
json "template get" "$o2" get template http-critical-alert
check "template update (CRD)" "$o2" update template -f "${ex}/alerttemplates/http-alert-template.yaml"

echo "--- destinations"
check "destination create (raw JSON)" "$o2" create destination -f "${ex}/destinations/raw/http-alert-destination.json"
check "destination create (CRD)" "$o2" destination create -f "${ex}/destinations/http-alert-destination.yaml" --crd
expect "destination list --type http" '[.[].name] | index("webhook-raw") and index("webhook-alert-dest")' "$o2" list destination --type http
json "destination get" "$o2" destination get webhook-alert-dest
check "destination update (CRD)" "$o2" update destination -f "${ex}/destinations/http-alert-destination.yaml"

echo "--- functions"
check "function create (raw JSON)" "$o2" create function -f "${ex}/functions/raw/basic-function.json"
check "function create (CRD)" "$o2" function create -f "${ex}/functions/basic-function.yaml" --crd
expect "function list" '[.[].name] | index("add_environment_raw") and index("basic_transformation")' "$o2" list function
echo '[{"message":"hello"},{"message":"world"}]' >"${work}/events.json"
check "function test" "$o2" function test basic_transformation --test-file "${work}/events.json"
check "function update (CRD)" "$o2" update function -f "${ex}/functions/basic-function.yaml"

echo "--- alerts"
check "alert create (raw JSON) into a new folder" "$o2" create alert -f "${ex}/alerts/raw/scheduled-sql-alert.json" --folder cli_e2e
check "alert create (CRD)" "$o2" alert create -f "${ex}/alerts/scheduled-sql-logs-alert.yaml" --crd
expect "alert list --folder finds the raw alert" '[.[].name] | index("error-count-raw")' "$o2" list alert --folder cli_e2e
json "alert get by name" "$o2" alert get scheduled-sql-logs-alert
check "alert disable" "$o2" alert disable scheduled-sql-logs-alert
expect "alert is disabled" '.[] | select(.name == "scheduled-sql-logs-alert") | .enabled == false' "$o2" list alert --folder test_alerts
check "alert enable" "$o2" alert enable scheduled-sql-logs-alert
expect "alert is enabled" '.[] | select(.name == "scheduled-sql-logs-alert") | .enabled == true' "$o2" list alert --folder test_alerts
alert_id="$("$o2" list alert --folder test_alerts -o json | jq -r '.[] | select(.name == "scheduled-sql-logs-alert") | .alert_id')"
check "alert folder create (move target)" "$o2" folder create cli_e2e_moved --type alerts
sed -e 's/folderName: "test_alerts"/folderName: "cli_e2e_moved"/' "${ex}/alerts/scheduled-sql-logs-alert.yaml" >"${work}/alert.yaml"
check "alert update moves it to another folder" "$o2" update alert -f "${work}/alert.yaml"
if "$o2" list alert --folder cli_e2e_moved -o json | jq -e --arg id "$alert_id" '[.[].alert_id] | index($id)' >/dev/null; then
  ok "moved alert kept its ID ${alert_id}"
else
  bad "alert ${alert_id} is not in cli_e2e_moved"
fi
check "alert disable by ID" "$o2" alert disable "$alert_id"

echo "--- pipelines"
check "pipeline create (raw JSON)" "$o2" create pipeline -f "${ex}/pipelines/raw/real-time-pipeline.json"
check "pipeline create (CRD, real-time)" "$o2" pipeline create -f "${ex}/pipelines/real-time-pipeline2.yaml" --crd
check "pipeline create (CRD, scheduled SQL)" "$o2" pipeline create -f "${ex}/pipelines/sql-query-pipeline1.yaml" --crd
if api /api/default/pipelines | jq -e '.list[] | select(.name == "sql-query-pipeline1") | .source.source_type == "scheduled"' >/dev/null; then
  ok "scheduled CRD pipeline kept sourceType: scheduled"
else
  bad "sql-query-pipeline1 was not created as a scheduled pipeline"
fi
expect "pipeline list" '[.[].name] | index("route-errors-raw") and index("real-time-pipeline2")' "$o2" list pipeline
check "pipeline pause (upper-case name)" "$o2" pipeline pause REAL-TIME-PIPELINE2
expect "pipeline is paused" '.[] | select(.name == "real-time-pipeline2") | .enabled == false' "$o2" pipeline list
check "pipeline resume" "$o2" pipeline resume real-time-pipeline2
expect "pipeline is running" '.[] | select(.name == "real-time-pipeline2") | .enabled == true' "$o2" pipeline list
check "pipeline update (CRD)" "$o2" update pipeline -f "${ex}/pipelines/real-time-pipeline2.yaml"
fails "deleting a function in use names the pipeline" "real-time-pipeline2" "$o2" delete function basic_transformation

echo "--- dashboards"
check "dashboard create (CRD) into a new folder" "$o2" create dashboard -f "${ex}/dashboards/dashboard2.yaml" --crd --folder cli_e2e
check "dashboard create (raw JSON)" "$o2" dashboard create -f "${ex}/dashboards/raw/dashboard.json"
dash_id="$("$o2" list dashboard --folder cli_e2e -o json | jq -r '.[] | select(.title == "Dashboard2") | .dashboard_id')"
raw_id="$("$o2" list dashboard -o json | jq -r '.[] | select(.title == "Error rate (raw API example)") | .dashboard_id')"
if [[ -n "$dash_id" && -n "$raw_id" ]]; then
  ok "dashboard IDs ${dash_id} and ${raw_id}"
  json "dashboard get" "$o2" dashboard get "$dash_id"
  check "dashboard folder create (move target)" "$o2" folder create cli_e2e_moved --type dashboards
  sed -e 's/folderName: "default"/folderName: "cli_e2e_moved"/' "${ex}/dashboards/dashboard2.yaml" >"${work}/dash.yaml"
  check "dashboard update moves it" "$o2" update dashboard "$dash_id" -f "${work}/dash.yaml"
  expect "moved dashboard kept its ID" "[.[].dashboard_id] | index(\"${dash_id}\")" "$o2" list dashboard --folder cli_e2e_moved
  check "dashboard delete" "$o2" delete dashboard "$dash_id"
  check "raw dashboard delete" "$o2" dashboard delete "$raw_id"
  fails "dashboard get after delete fails" "not found" "$o2" dashboard get "$dash_id"
else
  bad "dashboard list returned no IDs (got '${dash_id}' and '${raw_id}')"
fi

echo "--- folders"
check "folder create" "$o2" create folder cli_e2e_folder --type dashboards --description e2e
folder_id="$("$o2" folder list --type dashboards -o json | jq -r '.[] | select(.name == "cli_e2e_folder") | .folder_id')"
json "folder get by name" "$o2" get folder cli_e2e_folder --type dashboards
check "folder update renames it" "$o2" folder update "$folder_id" --type dashboards --name cli_e2e_renamed
expect "folder renamed, description kept" '[.. | objects | select(.name? == "cli_e2e_renamed") | .description] | index("e2e")' "$o2" folder get "$folder_id" --type dashboards --by-id
check "folder delete" "$o2" delete folder "$folder_id" --type dashboards

echo "--- errors"
fails "missing function is one error line, exit 1" "not found" "$o2" function get does_not_exist
fails "missing alert" "not found" "$o2" alert get does-not-exist
fails "get never creates a folder" "not found" "$o2" alert get x --folder no_such_folder
fails "raw create of a YAML file is refused by the server" "JSON" "$o2" create template -f "${ex}/alerttemplates/http-alert-template.yaml"
fails "unknown organization" "not found" "$o2" list alert --org no_such_org

echo "--- cleanup"
check "delete pipeline (raw)" "$o2" delete pipeline route-errors-raw
check "delete pipeline (by file)" "$o2" delete pipeline -f "${ex}/pipelines/real-time-pipeline2.yaml"
check "delete pipeline (scheduled)" "$o2" pipeline delete sql-query-pipeline1
check "delete alert (raw)" "$o2" delete alert error-count-raw
check "delete alert (by ID)" "$o2" alert delete "$alert_id"
check "delete function (raw)" "$o2" delete function add_environment_raw
check "delete function (CRD)" "$o2" function delete basic_transformation
check "delete destination (raw)" "$o2" delete destination webhook-raw
check "delete destination (by file)" "$o2" delete destination -f "${ex}/destinations/http-alert-destination.yaml"
check "delete template (raw)" "$o2" delete template http-alert-raw
check "delete template (CRD)" "$o2" template delete http-critical-alert
none "no alerts left" "$o2" list alert
none "no pipelines left" "$o2" list pipeline
none "no functions left" "$o2" list function
none "no destinations left" "$o2" list destination

echo
if [[ $failed -eq 0 ]]; then
  echo "PASSED: ${passed} checks"
else
  echo "FAILED: ${failed} of $((passed + failed)) checks"
  exit 1
fi
