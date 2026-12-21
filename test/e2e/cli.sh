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

# Synthetics need their routes (ZO_SYNTHETICS_ENABLED) and a location; a fresh server has none, so root registers one.
synthetics=on
loc_code="$(curl -sS -o "${work}/locations" -w '%{http_code}' -u "${user}:${pass}" "http://127.0.0.1:${port}/api/default/synthetics/locations" || true)"
if [[ "$loc_code" != 200 ]]; then
  synthetics="switched off on this server (locations answered ${loc_code})"
elif ! jq -e '[.locations[]? | select(.id == "aws-us-east-1")] | length > 0' "${work}/locations" >/dev/null &&
  ! curl -fsS -u "${user}:${pass}" -H 'Content-Type: application/json' -X POST "http://127.0.0.1:${port}/api/default/synthetics/locations" \
    -d '{"kind":"public","id":"aws-us-east-1","region":"us-east-1","label":"o2 e2e (no probe runs)"}' >/dev/null; then
  synthetics="no location could be registered"
fi
echo "synthetics: ${synthetics}"

echo "--- templates (raw and CRD)"
check "template create (raw JSON)" "$o2" template create -f "${ex}/alerttemplates/raw/http-alert-template.json"
check "template create (CRD)" "$o2" create template -f "${ex}/alerttemplates/http-alert-template.yaml" --crd
expect "template list has both" '[.[].name] | index("http-alert-raw") and index("http-critical-alert")' "$o2" template list
json "template get" "$o2" get template http-critical-alert
check "template update (CRD)" "$o2" update template -f "${ex}/alerttemplates/http-alert-template.yaml" --crd

echo "--- destinations"
check "destination create (raw JSON)" "$o2" create destination -f "${ex}/destinations/raw/http-alert-destination.json"
check "destination create (CRD)" "$o2" destination create -f "${ex}/destinations/http-alert-destination.yaml" --crd
expect "destination list --type http" '[.[].name] | index("webhook-raw") and index("webhook-alert-dest")' "$o2" list destination --type http
json "destination get" "$o2" destination get webhook-alert-dest
check "destination update (CRD)" "$o2" update destination -f "${ex}/destinations/http-alert-destination.yaml" --crd

echo "--- functions"
check "function create (raw JSON)" "$o2" create function -f "${ex}/functions/raw/basic-function.json"
check "function create (CRD)" "$o2" function create -f "${ex}/functions/basic-function.yaml" --crd
expect "function list" '[.[].name] | index("add_environment_raw") and index("basic_transformation")' "$o2" list function
echo '[{"message":"hello"},{"message":"world"}]' >"${work}/events.json"
check "function test" "$o2" function test basic_transformation --test-file "${work}/events.json"
check "function update (CRD)" "$o2" update function -f "${ex}/functions/basic-function.yaml" --crd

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
check "alert update moves it to another folder" "$o2" update alert -f "${work}/alert.yaml" --crd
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
check "pipeline update (CRD)" "$o2" update pipeline -f "${ex}/pipelines/real-time-pipeline2.yaml" --crd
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
  check "dashboard update moves it" "$o2" update dashboard "$dash_id" -f "${work}/dash.yaml" --crd
  expect "moved dashboard kept its ID" "[.[].dashboard_id] | index(\"${dash_id}\")" "$o2" list dashboard --folder cli_e2e_moved
  check "dashboard delete" "$o2" delete dashboard "$dash_id"
  check "raw dashboard delete" "$o2" dashboard delete "$raw_id"
  fails "dashboard get after delete fails" "not found" "$o2" dashboard get "$dash_id"
else
  bad "dashboard list returned no IDs (got '${dash_id}' and '${raw_id}')"
fi

echo "--- raw updates"
jq '.body = "{\"alert\": \"{alert_name}\", \"version\": \"v2\"}"' "${ex}/alerttemplates/raw/http-alert-template.json" >"${work}/tpl2.json"
check "template update (raw, default)" "$o2" update template -f "${work}/tpl2.json"
if api /api/default/alerts/templates | jq -e '.[] | select(.name == "http-alert-raw") | .body | contains("v2")' >/dev/null; then ok "raw template update reached the server"; else bad "raw template update not on the server"; fi
fails "a CRD file without --crd is refused locally" "pass --crd" "$o2" update template -f "${ex}/alerttemplates/http-alert-template.yaml"
jq '.url = "https://example.com/alerts/v2"' "${ex}/destinations/raw/http-alert-destination.json" >"${work}/dst2.json"
check "destination update (raw)" "$o2" destination update -f "${work}/dst2.json"
if api /api/default/alerts/destinations | jq -e '.[] | select(.name == "webhook-raw") | .url | endswith("/v2")' >/dev/null; then ok "raw destination update reached the server"; else bad "raw destination update not on the server"; fi
jq '.function = ".environment = \"v2\"\n."' "${ex}/functions/raw/basic-function.json" >"${work}/fn2.json"
check "function update (raw)" "$o2" update function -f "${work}/fn2.json"
expect "raw function update reached the server" '.[] | select(.name == "add_environment_raw")' "$o2" function list
jq '.description = "raw v2"' "${ex}/alerts/raw/scheduled-sql-alert.json" >"${work}/alert2.json"
raw_alert_id="$("$o2" list alert --folder cli_e2e -o json | jq -r '.[] | select(.name == "error-count-raw") | .alert_id')"
check "alert update (raw) keeps the folder" "$o2" update alert -f "${work}/alert2.json"
expect "raw alert update: same ID, new description, still in cli_e2e" ".[] | select(.alert_id == \"${raw_alert_id}\") | .description == \"raw v2\"" "$o2" list alert --folder cli_e2e
jq '.description = "raw pipeline v2"' "${ex}/pipelines/raw/real-time-pipeline.json" >"${work}/pipe2.json"
check "pipeline update (raw)" "$o2" update pipeline -f "${work}/pipe2.json"
if api /api/default/pipelines | jq -e '.list[] | select(.name == "route-errors-raw") | .description == "raw pipeline v2"' >/dev/null; then ok "raw pipeline update reached the server"; else bad "raw pipeline update not on the server"; fi
check "dashboard create (raw) for the raw update" "$o2" dashboard create -f "${ex}/dashboards/raw/dashboard.json"
rdash="$("$o2" list dashboard -o json | jq -r '.[] | select(.title == "Error rate (raw API example)") | .dashboard_id')"
jq '.title = "Error rate v2"' "${ex}/dashboards/raw/dashboard.json" >"${work}/dash2.json"
check "dashboard update (raw) with --folder move" "$o2" update dashboard "$rdash" -f "${work}/dash2.json" --folder cli_e2e_moved
expect "raw dashboard update: same ID, new title, moved" ".[] | select(.dashboard_id == \"${rdash}\") | .title == \"Error rate v2\"" "$o2" list dashboard --folder cli_e2e_moved
check "raw dashboard delete" "$o2" delete dashboard "$rdash"

echo "--- alert move, composites, RUM token, request rate"
check "alert move --to-folder keeps the ID" "$o2" alert move error-count-raw --to-folder cli_e2e_moved
expect "moved alert is in cli_e2e_moved with ID ${raw_alert_id}" "[.[].alert_id] | index(\"${raw_alert_id}\")" "$o2" list alert --folder cli_e2e_moved
fails "alert move to a missing folder" "not found" "$o2" alert move error-count-raw --to-folder no_such_folder
printf '{"expression":"{%s} && !{%s}"}' "$raw_alert_id" "$alert_id" >"${work}/composite.json"
expect "validate-composite: valid, both children resolved" '.valid == true and (.children | length) == 2' "$o2" alert validate-composite -f "${work}/composite.json"
printf '{"composite_condition":{"expression":"{%s} && {nothing}"}}' "$raw_alert_id" >"${work}/bad-composite.json"
fails "validate-composite: a bad expression fails" "composite_invalid_expression" "$o2" alert validate-composite -f "${work}/bad-composite.json"
expect "alert references: none" '.references | length == 0' "$o2" alert references error-count-raw
expect "rum-token get returns the signed-in user's token" '.user != "" and (.rum_token | length) > 0' "$o2" rum-token get
check "--max-rps 2 still lists" "$o2" list template --max-rps 2
fails "--max-rps out of range" "from 0 to 10000" "$o2" list template --max-rps 20000
fails "OPENOBSERVE_MAX_REQUESTS_PER_SECOND must be a number" "whole number" env OPENOBSERVE_MAX_REQUESTS_PER_SECOND=fast "$o2" list template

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

echo "--- saved views"
printf '{"view_name":"cli_e2e_view","view_type":"logs","data":{"query":"SELECT * FROM \\"default\\"","version":"v1"}}' >"${work}/view.json"
check "saved-view create (raw)" "$o2" saved-view create -f "${work}/view.json"
fails "saved-view create of a taken name (ignoring case)" "already exists" "$o2" saved-view create -f <(jq '.view_name = "CLI_E2E_VIEW"' "${work}/view.json")
view_id="$(api /api/default/savedviews | jq -r '.views[] | select(.view_name == "cli_e2e_view") | .view_id')"
expect "saved-view list --type logs" '[.[].view_id] | index("'"${view_id}"'")' "$o2" saved-view list --type logs
expect "saved-view get by name returns the data" '.data.version == "v1"' "$o2" saved-view get CLI_E2E_VIEW
jq '.data.version = "v2"' "${work}/view.json" >"${work}/view2.json"
check "saved-view update keeps the ID" "$o2" saved-view update cli_e2e_view -f "${work}/view2.json"
if api "/api/default/savedviews/${view_id}" | jq -e '.data.version == "v2"' >/dev/null; then ok "the view ${view_id} took the new data"; else bad "saved-view update not on the server"; fi
check "saved-view get -o crd" "$o2" saved-view get cli_e2e_view -o crd
sed -e 's/name: cli_e2e_view/name: cli_e2e_view_crd/' -e 's/viewType: logs/viewType: traces/' "${work}/out" >"${work}/view-crd.yaml"
check "saved-view create (CRD, traces)" "$o2" saved-view create -f "${work}/view-crd.yaml" --crd
check "diff of the view CRD: exit 0" "$o2" diff -f "${work}/view-crd.yaml" --crd
sed -e 's/version: v2/version: v3/' "${work}/view-crd.yaml" >"${work}/view-crd3.yaml"
rc=0; "$o2" diff -f "${work}/view-crd3.yaml" --crd >"${work}/out" 2>&1 || rc=$?
if [[ $rc -eq 1 ]] && grep -q 'spec.data.version: server "v2", file "v3"' "${work}/out"; then ok "diff of a changed view: exit 1, names the field"; else bad "view diff: rc=${rc} $(cat "${work}/out")"; fi
check "apply of the changed view" "$o2" apply -f "${work}/view-crd3.yaml" --crd
if grep -q "^updated saved-view/cli_e2e_view_crd" "${work}/out"; then ok "apply updated the view in place"; else bad "view apply: $(cat "${work}/out")"; fi
fails "saved-view update cannot change the type" "keeps a view's type" "$o2" saved-view update cli_e2e_view_crd -f "${work}/view2.json"
check "saved-view delete (CRD view)" "$o2" saved-view delete cli_e2e_view_crd
fails "saved-view get after delete" "not found" "$o2" saved-view get cli_e2e_view_crd

echo "--- export as CRDs, apply, diff"
crds="${work}/crds"
check "export every kind to a directory" "$o2" export --dir "$crds" --config-ref e2e-config
for kind in alerts templates destinations functions pipelines folders streams saved-views; do
  if compgen -G "${crds}/${kind}/*.yaml" >/dev/null; then ok "export wrote ${kind}"; else bad "export wrote no ${kind}"; fi
done
if grep -rq "Bearer TOKEN" "$crds"; then bad "a destination header was exported in clear"; else ok "no header value in the export"; fi
if grep -q "Authorization: REDACTED_BY_O2_EXPORT # secret not exported" "${crds}/destinations/webhook-alert-dest.yaml"; then
  ok "the header is a placeholder with a comment"
else
  bad "no placeholder in $(cat "${crds}/destinations/webhook-alert-dest.yaml")"
fi
check "diff of a fresh export: no differences, exit 0" "$o2" diff -f "$crds" --crd
check "apply of a fresh export changes nothing" "$o2" apply -f "$crds" --crd
if grep -qE '^(created|updated)' "${work}/out"; then bad "apply of the export wrote: $(grep -E '^(created|updated)' "${work}/out")"; else ok "every object unchanged"; fi

# Round trip: export one object, delete it, recreate it from the export, and compare.
roundtrip() {
  local what="$1" getcmd="$2" delcmd="$3" createcmd="$4" file="${work}/rt-$1.yaml"
  if $getcmd -o crd >"$file" 2>"${work}/err" && $delcmd >/dev/null 2>&1 && $createcmd -f "$file" --crd >/dev/null 2>"${work}/err" &&
    "$o2" diff -f "$file" --crd >"${work}/out" 2>>"${work}/err"; then
    ok "${what}: get -o crd, delete, create --crd, diff: no differences"
  else
    bad "${what} round trip: $(tail -n 3 "${work}/out") $(tail -n 2 "${work}/err")"
  fi
}
roundtrip raw-alert "$o2 alert get error-count-raw" "$o2 delete alert error-count-raw" "$o2 create alert"
roundtrip realtime-pipeline "$o2 get pipeline real-time-pipeline2" "$o2 delete pipeline real-time-pipeline2" "$o2 create pipeline"
roundtrip scheduled-pipeline "$o2 pipeline get sql-query-pipeline1" "$o2 delete pipeline sql-query-pipeline1" "$o2 create pipeline"
check "dashboard for the round trip" "$o2" create dashboard -f "${ex}/dashboards/dashboard2.yaml" --crd --folder cli_e2e_rt
rt_dash="$("$o2" list dashboard --folder cli_e2e_rt -o json | jq -r '.[0].dashboard_id')"
roundtrip dashboard "$o2 get dashboard ${rt_dash}" "$o2 delete dashboard ${rt_dash}" "$o2 create dashboard"
check "folder for the round trip" "$o2" folder create cli_e2e_rt_folder --type alerts --description "round trip"
rt_fid="$("$o2" folder list --type alerts -o json | jq -r '.[] | select(.name == "cli_e2e_rt_folder") | .folder_id')"
roundtrip folder "$o2 get folder cli_e2e_rt_folder --type alerts" "$o2 delete folder ${rt_fid} --type alerts" "$o2 create folder"

sed -e 's/threshold: [0-9]*/threshold: 77/' "${work}/rt-raw-alert.yaml" >"${work}/alert-77.yaml"
rc=0; "$o2" diff -f "${work}/alert-77.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 1 ]] && grep -q "spec.triggerCondition.threshold: server .*, file 77" "${work}/out"; then ok "diff of a change: exit 1, names the field"; else bad "diff of a change: rc=${rc} $(cat "${work}/out")"; fi
check "apply --dry-run" "$o2" apply -f "${work}/alert-77.yaml" --crd --dry-run
if grep -q "^would update alert/error-count-raw" "${work}/out" && ! "$o2" diff -f "${work}/alert-77.yaml" --crd >/dev/null 2>&1; then
  ok "apply --dry-run lists the update and changes nothing"
else
  bad "apply --dry-run: $(cat "${work}/out")"
fi
check "apply updates the alert" "$o2" apply -f "${work}/alert-77.yaml" --crd
if grep -q "^updated alert/error-count-raw (1 field)" "${work}/out"; then ok "apply reports one changed field"; else bad "apply: $(cat "${work}/out")"; fi
check "diff after apply: exit 0" "$o2" diff -f "${work}/alert-77.yaml" --crd
rc=0; "$o2" diff -f "${work}/no-such-dir" --crd >/dev/null 2>&1 || rc=$?
if [[ $rc -eq 2 ]]; then ok "diff of a missing file exits 2"; else bad "diff of a missing file exited ${rc}"; fi
cp "${ex}/alerttemplates/raw/http-alert-template.json" "${ex}/functions/raw/basic-function.json" "${work}/"
check "raw apply of existing objects" "$o2" apply -f "${work}/http-alert-template.json" -f "${work}/basic-function.json"

# Another organization: the export recreates everything once the secrets are filled in.
check "organization for the copy" "$o2" create organization cli_e2e_copy
copy_org="$("$o2" list organizations -o json | jq -r '.[] | select(.name == "cli_e2e_copy") | .identifier')"
curl -fsS -u "${user}:${pass}" -H 'Content-Type: application/json' -X POST "http://127.0.0.1:${port}/api/${copy_org}/default/_json" \
  -d '[{"level":"error","message":"seed","host":"h","service":"s","response_time":1}]' >/dev/null
rc=0; "$o2" apply -f "$crds" --crd --org cli_e2e_copy >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 1 ]] && grep -q "still holds REDACTED_BY_O2_EXPORT" "${work}/err"; then ok "apply refuses to create a destination from a placeholder"; else bad "placeholder create: rc=${rc} $(tail -n 3 "${work}/err")"; fi
grep -rl REDACTED_BY_O2_EXPORT "$crds" | while read -r f; do sed -i.bak -e 's/REDACTED_BY_O2_EXPORT/filled-in/' "$f" && rm -f "${f}.bak"; done
check "apply into the other organization" "$o2" apply -f "$crds" --crd --org cli_e2e_copy
check "diff against the other organization: no differences" "$o2" diff -f "$crds" --crd --org cli_e2e_copy
# Default templates are shared by every organization, so the copies' destinations would block their deletion.
for a in scheduled-sql-logs-alert error-count-raw; do check "copy cleanup: alert ${a}" "$o2" delete alert "$a" --org cli_e2e_copy; done
for d in webhook-raw webhook-alert-dest; do check "copy cleanup: destination ${d}" "$o2" delete destination "$d" --org cli_e2e_copy; done
check "dashboard delete (round trip copy)" "$o2" delete dashboard "$("$o2" list dashboard --folder cli_e2e_rt -o json | jq -r '.[0].dashboard_id')"
check "folder delete (round trip copy)" "$o2" delete folder "$("$o2" folder list --type alerts -o json | jq -r '.[] | select(.name == "cli_e2e_rt_folder") | .folder_id')" --type alerts

echo "--- streams"
expect "stream list has the seeded stream" '[.[].name] | index("default")' "$o2" stream list --type logs
check "stream create" "$o2" stream create cli_e2e_stream
fails "stream create of an existing stream" "already exists" "$o2" stream create cli_e2e_stream
fails "stream create of a name the server would rewrite" "letters, digits" "$o2" stream create cli-e2e-stream
printf '{"data_retention": 3, "full_text_search_keys": ["message", "log"], "partition_keys": [{"field": "level"}]}' >"${work}/settings.json"
check "stream update-settings" "$o2" stream update-settings cli_e2e_stream -f "${work}/settings.json"
if api "/api/default/streams/cli_e2e_stream/schema?type=logs" | jq -e '.settings.data_retention == 3 and (.settings.full_text_search_keys | sort) == ["log", "message"] and (.settings.partition_keys | tostring | contains("level"))' >/dev/null; then
  ok "settings reached the server"
else
  bad "stream settings: $(api "/api/default/streams/cli_e2e_stream/schema?type=logs" | jq -c .settings)"
fi
printf '{"full_text_search_keys": ["log"]}' >"${work}/settings2.json"
check "stream update-settings removes a key" "$o2" stream update-settings cli_e2e_stream -f "${work}/settings2.json"
if api "/api/default/streams/cli_e2e_stream/schema?type=logs" | jq -e '.settings.full_text_search_keys == ["log"] and .settings.data_retention == 3' >/dev/null; then ok "only the delta was applied"; else bad "after removing a key: $(api "/api/default/streams/cli_e2e_stream/schema?type=logs" | jq -c .settings)"; fi
check "stream update-settings again" "$o2" stream update-settings cli_e2e_stream -f "${work}/settings2.json"
if grep -q "already has these settings" "${work}/err"; then ok "an unchanged update sends nothing"; else bad "second update: $(cat "${work}/err")"; fi
fails "a misspelt setting is refused" "data_retension" "$o2" stream update-settings cli_e2e_stream -f <(echo '{"data_retension": 1}')
expect "stream get -o json" '.name == "cli_e2e_stream" and .settings.data_retention == 3' "$o2" stream get cli_e2e_stream
"$o2" stream get cli_e2e_stream -o crd >"${work}/stream.yaml" 2>"${work}/err" && ok "stream get -o crd" || bad "stream get -o crd: $(cat "${work}/err")"
check "diff of the stream CRD: exit 0" "$o2" diff -f "${work}/stream.yaml" --crd
sed -e 's/dataRetentionDays: 3/dataRetentionDays: 5/' "${work}/stream.yaml" >"${work}/stream5.yaml"
rc=0; "$o2" diff -f "${work}/stream5.yaml" --crd >"${work}/out" 2>&1 || rc=$?
if [[ $rc -eq 1 ]] && grep -q "spec.dataRetentionDays: server 3, file 5" "${work}/out"; then ok "diff of a stream change: exit 1, names the field"; else bad "stream diff: rc=${rc} $(cat "${work}/out")"; fi
check "apply the stream change" "$o2" apply -f "${work}/stream5.yaml" --crd
if grep -q "^updated stream/cli_e2e_stream (logs) (1 field)" "${work}/out"; then ok "apply updated one stream setting"; else bad "stream apply: $(cat "${work}/out")"; fi
sed -e 's/cli_e2e_stream/cli_e2e_stream_crd/' "${work}/stream5.yaml" >"${work}/stream-crd.yaml"
check "stream create from a Stream CRD" "$o2" stream create -f "${work}/stream-crd.yaml" --crd
check "diff of the created CRD stream: exit 0" "$o2" diff -f "${work}/stream-crd.yaml" --crd
fails "stream delete without --yes" "pass --yes" "$o2" stream delete cli_e2e_stream
if api "/api/default/streams/cli_e2e_stream/schema?type=logs" | jq -e '.name == "cli_e2e_stream"' >/dev/null; then ok "the stream is still there"; else bad "the stream is gone"; fi
check "stream delete --yes" "$o2" stream delete cli_e2e_stream --yes
check "stream delete --yes (CRD stream)" "$o2" stream delete cli_e2e_stream_crd --yes
fails "stream get of a missing stream" "not found" "$o2" stream get no_such_stream

echo "--- reports (saved without a report server)"
check "dashboard for the report" "$o2" create dashboard -f "${ex}/dashboards/raw/dashboard.json" --folder cli_e2e_rep
rep_dash="$("$o2" list dashboard --folder cli_e2e_rep -o json | jq -r '.[0].dashboard_id')"
rep_dfolder="$("$o2" folder list --type dashboards -o json | jq -r '.[] | select(.name == "cli_e2e_rep") | .folder_id')"
rep_tab="$(api "/api/default/dashboards/${rep_dash}?folder=${rep_dfolder}" | jq -r '[.. | objects | .tabId? // empty][0]')"
jq -n --arg d "$rep_dash" --arg f "$rep_dfolder" --arg t "$rep_tab" --argjson s "$(($(date +%s) * 1000000 + 86400000000))" '{
  name: "cli_e2e_report", title: "e2e", description: "v1", enabled: false, start: $s,
  frequency: {interval: 1, type: "weeks", cron: "", align_time: false},
  dashboards: [{dashboard: $d, folder: $f, tabs: [$t], variables: [], report_type: "pdf", email_attachment_type: "standard",
    timerange: {type: "relative", period: "15m", from: 0, to: 0}}],
  destinations: [], message: "", imagePreview: false, timezone: "UTC", timezoneOffset: 0}' >"${work}/report.json"
check "report create into a new reports folder" "$o2" report create -f "${work}/report.json" --folder cli_e2e_reports
expect "report list --folder" '.[0].name == "cli_e2e_report" and .[0].enabled == false and .[0].folder_name == "cli_e2e_reports"' "$o2" report list --folder cli_e2e_reports
rep_id="$("$o2" report list -o json | jq -r '.[] | select(.name == "cli_e2e_report") | .report_id')"
fails "report create of a taken name" "already exists" "$o2" report create -f "${work}/report.json" --folder cli_e2e_reports
"$o2" report get cli_e2e_report -o json | jq '.description = "v2"' >"${work}/report2.json"
check "reports folder (move target)" "$o2" folder create cli_e2e_reports2 --type reports
check "report update keeps the ID and moves it" "$o2" report update cli_e2e_report -f "${work}/report2.json" --to-folder cli_e2e_reports2
expect "report get by ID" '.name == "cli_e2e_report"' "$o2" report get "$rep_id"
expect "report has the new description and folder" "[.[] | select(.report_id == \"${rep_id}\")][0] | .description == \"v2\" and .folder_name == \"cli_e2e_reports2\"" "$o2" report list
check "report delete" "$o2" report delete "$rep_id"
fails "report get after delete" "not found" "$o2" report get cli_e2e_report
check "dashboard delete (report)" "$o2" delete dashboard "$rep_dash"

echo "--- composite alerts, SLOs, synthetic checks"
# SLO alert indicators need a source alert that runs at least once per slice and never silences.
cat >"${work}/objectives.yaml" <<'EOF'
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: obj-kid-a
spec:
  configRef: {name: e2e}
  name: cli_obj_kid_a
  folderName: cli_obj
  streamName: default
  streamType: logs
  enabled: false
  destinations: []
  queryCondition:
    type: sql
    sql: SELECT COUNT(*) AS n FROM "default"
  triggerCondition: {period: 5, operator: ">=", threshold: 1000000, frequency: 5, silence: 0}
---
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: obj-kid-b
spec:
  configRef: {name: e2e}
  name: cli_obj_kid_b
  folderName: cli_obj
  streamName: default
  streamType: logs
  enabled: false
  destinations: []
  queryCondition:
    type: sql
    sql: SELECT COUNT(*) AS n FROM "default"
  triggerCondition: {period: 60, operator: ">=", threshold: 1000000, frequency: 60, silence: 10}
---
apiVersion: openobserve.ai/v1alpha1
kind: CompositeAlert
metadata:
  name: obj-combo
spec:
  configRef: {name: e2e}
  name: cli_obj_combo
  folderName: cli_obj
  expression: "{a} && !{b}"
  enabled: false
  silence: 10
  children:
    - {name: a, alertRef: obj-kid-a}
    - {name: b, alertRef: obj-kid-b}
---
apiVersion: openobserve.ai/v1alpha1
kind: SLO
metadata:
  name: obj-slo-count
spec:
  configRef: {name: e2e}
  name: cli_obj_slo_count
  folderName: cli_obj
  target: 99.5
  windowSecs: 604800
  enabled: false
  sli:
    count:
      singleQuery: {stream: default, streamType: logs, goodExpr: "status < 500"}
---
apiVersion: openobserve.ai/v1alpha1
kind: SLO
metadata:
  name: obj-slo-alert
spec:
  configRef: {name: e2e}
  name: cli_obj_slo_alert
  folderName: cli_obj
  target: 99
  windowSecs: 604800
  enabled: false
  sli:
    alert: {alertRef: obj-kid-a}
EOF
syn_pass="e2e-${RANDOM}-$$"
if [[ "$synthetics" == on ]]; then
  cat >>"${work}/objectives.yaml" <<EOF
---
apiVersion: v1
kind: Secret
metadata:
  name: obj-creds
stringData:
  username: e2e-user
  password: ${syn_pass}
---
apiVersion: openobserve.ai/v1alpha1
kind: Synthetic
metadata:
  name: obj-check
spec:
  configRef: {name: e2e}
  name: cli_obj_check
  folderName: cli_obj_syn
  type: http
  target: https://example.com/cli-e2e
  locations: [aws-us-east-1]
  enabled: false
  config: {method: GET}
  auth:
    type: basic
    secretRef: {name: obj-creds}
EOF
fi
check "apply composite, SLOs and synthetic with their children and Secret" "$o2" apply -f "${work}/objectives.yaml" --crd
if grep -q "^created composite-alert/cli_obj_combo" "${work}/out" && grep -q "^created slo/cli_obj_slo_alert" "${work}/out"; then ok "apply created them in order"; else bad "apply: $(cat "${work}/out")"; fi
check "diff after apply: exit 0" "$o2" diff -f "${work}/objectives.yaml" --crd
check "apply again" "$o2" apply -f "${work}/objectives.yaml" --crd
if grep -qE '^(created|updated)' "${work}/out"; then bad "second apply wrote: $(grep -E '^(created|updated)' "${work}/out")"; else ok "a second apply changes nothing"; fi
kid_a="$("$o2" list alert --folder cli_obj -o json | jq -r '.[] | select(.name == "cli_obj_kid_a") | .alert_id')"
kid_b="$("$o2" list alert --folder cli_obj -o json | jq -r '.[] | select(.name == "cli_obj_kid_b") | .alert_id')"
expect "composite get: expression over the children's IDs, disabled" ".alert_type == \"composite\" and .enabled == false and .composite_condition.expression == \"({${kid_a}} && (!{${kid_b}}))\"" "$o2" alert composite get cli_obj_combo
fails "deleting a child a composite uses is refused" "composite" "$o2" delete alert cli_obj_kid_b
fails "composite get of a plain alert" "not a composite alert" "$o2" alert composite get cli_obj_kid_b
"$o2" alert composite get cli_obj_combo -o crd >"${work}/combo.yaml" 2>"${work}/err" && ok "composite get -o crd" || bad "composite get -o crd: $(cat "${work}/err")"
check "diff of the exported composite: exit 0" "$o2" diff -f "${work}/combo.yaml" --crd
"$o2" alert composite get cli_obj_combo -o json | jq 'del(.id, .children, .evaluation, .scheduler_job_present) | .description = "raw v2"' >"${work}/combo.json"
check "composite update (raw)" "$o2" alert composite update cli_obj_combo -f "${work}/combo.json"
expect "the composite kept its ID and took the description" '.description == "raw v2"' "$o2" alert composite get cli_obj_combo
check "composite delete" "$o2" alert composite delete cli_obj_combo
check "composite create from the export" "$o2" alert composite create -f "${work}/combo.yaml" --crd
fails "composite create of a taken name" "already exists" "$o2" alert composite create -f "${work}/combo.yaml" --crd
check "diff of the recreated composite: exit 0" "$o2" diff -f "${work}/combo.yaml" --crd

expect "slo list has both" '[.[].name] | index("cli_obj_slo_count") and index("cli_obj_slo_alert")' "$o2" slo list
expect "slo alert indicator names the child by ID" ".sli_type == \"alert\" and .config.alert_id == \"${kid_a}\"" "$o2" slo get cli_obj_slo_alert
check "slo enable" "$o2" slo enable cli_obj_slo_count
expect "slo is enabled" '.enabled == true' "$o2" slo get cli_obj_slo_count
check "slo disable" "$o2" slo disable cli_obj_slo_count
expect "slo is disabled" '.enabled == false' "$o2" slo get cli_obj_slo_count
check "alerts folder (move target)" "$o2" folder create cli_obj2 --type alerts
slo_id="$("$o2" slo get cli_obj_slo_count -o json | jq -r .id)"
check "slo move" "$o2" slo move cli_obj_slo_count --to-folder cli_obj2
expect "slo moved and kept its ID" ".[] | select(.name == \"cli_obj_slo_count\") | .id == \"${slo_id}\"" "$o2" slo list --folder cli_obj2
check "slo groups" "$o2" slo groups cli_obj_slo_count
"$o2" slo get cli_obj_slo_count -o json | jq '.target = 99.9' >"${work}/slo.json"
check "slo update (raw)" "$o2" slo update cli_obj_slo_count -f "${work}/slo.json"
expect "slo update kept the ID and folder" ".id == \"${slo_id}\" and .target == 99.9" "$o2" slo get cli_obj_slo_count --folder cli_obj2
rc=0; "$o2" diff -f "${work}/objectives.yaml" --crd >"${work}/out" 2>&1 || rc=$?
if [[ $rc -eq 1 ]] && grep -q "spec.folderName: server \"cli_obj2\", file \"cli_obj\"" "${work}/out" && grep -q "spec.target: server 99.9, file 99.5" "${work}/out"; then
  ok "diff names the moved folder and the target"
else
  bad "slo diff: rc=${rc} $(cat "${work}/out")"
fi
check "apply moves the SLO back and restores the target" "$o2" apply -f "${work}/objectives.yaml" --crd
expect "apply kept the SLO ID" ".id == \"${slo_id}\" and .target == 99.5" "$o2" slo get cli_obj_slo_count --folder cli_obj
jq '.name = "cli_obj_slo_raw" | del(.id)' "${work}/slo.json" >"${work}/slo-raw.json"
check "slo create (raw)" "$o2" slo create -f "${work}/slo-raw.json" --folder cli_obj
fails "slo create of a taken name" "already exists" "$o2" slo create -f "${work}/slo-raw.json" --folder cli_obj
check "slo delete (raw)" "$o2" slo delete cli_obj_slo_raw
fails "slo get after delete" "not found" "$o2" slo get cli_obj_slo_raw

if [[ "$synthetics" == on ]]; then
  expect "synthetic locations" '[.[].id] | index("aws-us-east-1")' "$o2" synthetic locations
  expect "synthetic list" '.[] | select(.name == "cli_obj_check") | .enabled == false and .target == "https://example.com/cli-e2e"' "$o2" synthetic list
  syn_id="$("$o2" synthetic list -o json | jq -r '.[] | select(.name == "cli_obj_check") | .id')"
  if api "/api/default/synthetics/${syn_id}" | jq -e --arg p "$syn_pass" '.auth.username == "e2e-user" and .auth.password == $p' >/dev/null; then
    ok "the Secret's credentials reached the server"
  else
    bad "synthetic auth on the server is not the Secret's"
  fi
  "$o2" synthetic get cli_obj_check -o json >"${work}/check.json" 2>"${work}/err"
  if grep -q "$syn_pass" "${work}/check.json"; then bad "synthetic get printed the password"; elif grep -q REDACTED_BY_O2_EXPORT "${work}/check.json"; then ok "synthetic get shows a placeholder, never the password"; else bad "synthetic get: $(head -c 300 "${work}/check.json")"; fi
  jq '.description = "raw v2"' "${work}/check.json" >"${work}/check2.json"
  check "synthetic update (raw, placeholder kept)" "$o2" synthetic update cli_obj_check -f "${work}/check2.json"
  if api "/api/default/synthetics/${syn_id}" | jq -e --arg p "$syn_pass" '.description == "raw v2" and .auth.password == $p and .enabled == false' >/dev/null; then
    ok "the update kept the server's password and ID"
  else
    bad "synthetic after update: $(api "/api/default/synthetics/${syn_id}" | jq -c '{description, enabled}')"
  fi
  jq '.name = "cli_obj_check_raw" | del(.id)' "${work}/check.json" >"${work}/check-raw.json"
  fails "synthetic create with a placeholder is refused" "REDACTED_BY_O2_EXPORT" "$o2" synthetic create -f "${work}/check-raw.json"
  check "synthetic disable" "$o2" synthetic disable cli_obj_check
  check "synthetics folder (move target)" "$o2" folder create cli_obj_syn2 --type synthetics
  check "synthetic move" "$o2" synthetic move cli_obj_check --to-folder cli_obj_syn2
  expect "synthetic moved and kept its ID" ".[] | select(.name == \"cli_obj_check\") | .id == \"${syn_id}\"" "$o2" synthetic list --folder cli_obj_syn2
  "$o2" synthetic get cli_obj_check -o crd >"${work}/check.yaml" 2>"${work}/err" && ok "synthetic get -o crd" || bad "synthetic get -o crd: $(cat "${work}/err")"
  if grep -q "$syn_pass" "${work}/check.yaml" || ! grep -q "name: REDACTED_BY_O2_EXPORT" "${work}/check.yaml"; then bad "the synthetic export: $(cat "${work}/check.yaml")"; else ok "the synthetic export names its Secret as a placeholder"; fi
  check "diff of the exported synthetic: exit 0" "$o2" diff -f "${work}/check.yaml" --crd
  sed -e 's/  name: cli_obj_check$/  name: cli_obj_check\n  description: crd v3/' -e '/^  description: raw v2$/d' "${work}/check.yaml" >"${work}/check3.yaml"
  check "apply of a changed export keeps the server's password" "$o2" apply -f "${work}/check3.yaml" --crd
  if api "/api/default/synthetics/${syn_id}" | jq -e --arg p "$syn_pass" '.description == "crd v3" and .auth.password == $p' >/dev/null; then ok "credentials kept through the export"; else bad "synthetic after apply"; fi
else
  echo "skip    synthetics: ${synthetics}"
fi

check "export composites, SLOs and synthetics" "$o2" export --kind composite-alert,slo,synthetic --name-prefix cli_obj --dir "${work}/obj-crds"
for want in composite-alerts:1 slos:2; do
  n="$(find "${work}/obj-crds/${want%%:*}" -name '*.yaml' 2>/dev/null | wc -l | tr -d ' ')"
  if [[ "$n" -eq "${want##*:}" ]]; then ok "export wrote ${n} ${want%%:*}"; else bad "export wrote ${n} ${want%%:*}, want ${want##*:}"; fi
done
if grep -rq "$syn_pass" "${work}/obj-crds"; then bad "the export holds a credential"; else ok "no credential in the export"; fi
check "diff of the export: exit 0" "$o2" diff -f "${work}/obj-crds" --crd
check "delete the composite" "$o2" alert composite delete cli_obj_combo
check "delete the alert SLO" "$o2" slo delete cli_obj_slo_alert
check "delete the count SLO" "$o2" slo delete cli_obj_slo_count
if [[ "$synthetics" == on ]]; then check "delete the synthetic" "$o2" synthetic delete cli_obj_check; fi
check "delete composite child a" "$o2" delete alert cli_obj_kid_a
check "delete composite child b" "$o2" delete alert cli_obj_kid_b

echo "--- rate-limit retries"
check "--max-retries 3 still lists" "$o2" list template --max-retries 3
fails "--max-retries out of range" "from 0 to 100" "$o2" list template --max-retries 101
fails "OPENOBSERVE_MAX_RETRIES must be a number" "whole number" env OPENOBSERVE_MAX_RETRIES=often "$o2" list template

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
check "delete saved view" "$o2" saved-view delete "$view_id"
none "no alerts left" "$o2" list alert
none "no pipelines left" "$o2" list pipeline
none "no functions left" "$o2" list function
none "no destinations left" "$o2" list destination

echo "--- Enterprise kinds on open source: each fails with one line naming the edition, and creates nothing"
printf '{"name": "cli_anomaly", "stream_name": "default", "detection_function": "count", "histogram_interval": "5m", "schedule_interval": "1h", "detection_window_seconds": 3900, "enabled": false}' >"${work}/oss-anomaly.json"
printf '{"name": "cli_downtime", "targets": [{"module": "alerts", "folders": {"kind": "some", "folder_ids": ["cli_oss_dt"]}}], "schedule": {"repeat": "none", "starts_at": 1900000000000000, "ends_at": 1900003600000000}}' >"${work}/oss-downtime.json"
printf '{"name": "cli_pattern", "pattern": "[0-9]+"}' >"${work}/oss-pattern.json"
folders_before="$(api /api/v2/default/folders/alerts | jq -c '[.list[].name] | sort')"
fails "anomaly-alert list" "requires OpenObserve Enterprise" "$o2" anomaly-alert list
fails "anomaly-alert create" "requires OpenObserve Enterprise" "$o2" anomaly-alert create -f "${work}/oss-anomaly.json" --folder cli_oss_anomaly
fails "downtime list" "requires OpenObserve Enterprise" "$o2" downtime list
fails "downtime create" "requires OpenObserve Enterprise" "$o2" downtime create -f "${work}/oss-downtime.json" --folder cli_oss_dt
fails "regex-pattern list" "requires OpenObserve Enterprise" "$o2" regex-pattern list
fails "regex-pattern create" "requires OpenObserve Enterprise" "$o2" regex-pattern create -f "${work}/oss-pattern.json"
fails "regex-pattern associations" "requires OpenObserve Enterprise" "$o2" regex-pattern associations --stream default
fails "regex-pattern associate" "requires OpenObserve Enterprise" "$o2" regex-pattern associate cli_pattern --stream default --field message --policy Redact
fails "oncall team list" "requires OpenObserve Enterprise" "$o2" oncall team list
fails "oncall team create" "requires OpenObserve Enterprise" "$o2" oncall team create cli_team --member "$user"
fails "oncall ownership list" "requires OpenObserve Enterprise" "$o2" oncall ownership list
fails "oncall schedule get" "requires OpenObserve Enterprise" "$o2" oncall schedule get --team cli_team
fails "incident-integration senders" "requires OpenObserve Enterprise" "$o2" incident-integration senders 3NjP7ba46dp6qjYfICGO2ZOLAGv
fails "incident-integration create" "requires OpenObserve Enterprise" "$o2" incident-integration create --name cli_ii --token-file "${work}/oss.token"
if [[ ! -e "${work}/oss.token" ]]; then ok "no token file was written"; else bad "a token file was written on open source"; fi
if [[ "$(api /api/v2/default/folders/alerts | jq -c '[.list[].name] | sort')" == "$folders_before" ]] && ! api /api/v2/default/folders/downtimes 2>/dev/null | grep -q cli_oss_dt; then
  ok "no folder was created for the refused anomaly alert or downtime"
else
  bad "a refused Enterprise create left a folder behind"
fi
check "a plain export skips the Enterprise kinds" "$o2" export --dir "${work}/oss-crds"
if grep -q "skipping anomaly-alerts" "${work}/err" && [[ ! -d "${work}/oss-crds/anomaly-alerts" ]]; then ok "the export says it skipped them"; else bad "export on open source: $(grep -i anomal "${work}/err")"; fi

for hook in "$(dirname "$0")"/cli.d/*.sh; do
  [[ -e "$hook" ]] || continue
  echo "--- hook $(basename "$hook")"
  # shellcheck source=/dev/null
  source "$hook"
done

echo
if [[ $failed -eq 0 ]]; then
  echo "PASSED: ${passed} checks"
else
  echo "FAILED: ${failed} of $((passed + failed)) checks"
  exit 1
fi
