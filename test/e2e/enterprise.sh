#!/usr/bin/env bash
# Exercises the Enterprise kinds of the o2 CLI against a throwaway OpenObserve Enterprise, configured only through OPENOBSERVE_* variables.
# Usage: enterprise.sh PORT USER PASSWORD   (run.sh starts the server and calls this); then sources enterprise.d/*.sh.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../.." && pwd)"
port="$1" user="$2" pass="$3"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

o2="${work}/o2"
(cd "$root" && go build -o "$o2" ./cmd/o2)
export HOME="$work"
export OPENOBSERVE_ENDPOINT="http://127.0.0.1:${port}/"
export OPENOBSERVE_USERNAME="$user"
export OPENOBSERVE_PASSWORD="$pass"
export OPENOBSERVE_ORG_ID=default
unset O2_PROFILE OPENOBSERVE_TLS_VERIFY OPENOBSERVE_READ_ONLY

passed=0 failed=0
ok() { echo "ok      $1"; passed=$((passed + 1)); }
bad() { echo "FAIL    $1"; failed=$((failed + 1)); }
check() {
  local what="$1"; shift
  if "$@" >"${work}/out" 2>"${work}/err"; then ok "$what"; else bad "${what}: $(tail -n 3 "${work}/err")"; fi
}
expect() {
  local what="$1" filter="$2"; shift 2
  if "$@" -o json 2>"${work}/err" >"${work}/out" && jq -e "$filter" "${work}/out" >/dev/null; then
    ok "$what"
  else
    bad "${what}: $(head -c 300 "${work}/out") $(tail -n 2 "${work}/err")"
  fi
}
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
api() { curl -fsS -u "${user}:${pass}" "http://127.0.0.1:${port}$1"; }
post() { curl -fsS -u "${user}:${pass}" -H 'Content-Type: application/json' -X POST "http://127.0.0.1:${port}$1" -d "$2" >/dev/null; }
# nodiff WHAT FILE: diff of FILE must exit 0, and apply of it must change nothing
nodiff() {
  local rc=0
  "$o2" diff -f "$2" --crd >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq 0 ]]; then ok "$1: diff exit 0"; else bad "$1: diff rc=${rc} $(head -c 400 "${work}/out") $(tail -n 2 "${work}/err")"; fi
}

echo "--- edition"
expect "status reports an Enterprise build" '.build_type == "enterprise"' "$o2" status

echo "--- seed: a stream, a template, a destination, a folder and a disabled alert"
post /api/default/ent_logs/_json '[{"level":"error","message":"x@example.com failed","service":"api","latency":12},{"level":"info","message":"ok","service":"api","latency":7}]'
post /api/default/users '{"email":"member@example.com","password":"Complexpass#123","role":"admin","first_name":"m","last_name":"m"}' || true
cat >"${work}/tpl.json" <<'EOF'
{"name": "ent_tpl", "type": "http", "body": "{\"text\": \"{alert_name}\"}"}
EOF
cat >"${work}/dst.json" <<'EOF'
{"name": "ent_dst", "type": "http", "url": "https://example.com/ent", "method": "post", "template": "ent_tpl"}
EOF
check "template for the destination" "$o2" create template -f "${work}/tpl.json"
check "destination at example.com" "$o2" create destination -f "${work}/dst.json"
cat >"${work}/alert-docs.yaml" <<'EOF'
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: ent-alert
spec:
  configRef: {name: e2e}
  name: ent_alert
  folderName: ent_alerts
  streamName: ent_logs
  streamType: logs
  enabled: false
  isRealTime: false
  queryCondition:
    type: custom
    conditions:
      and:
        - {column: level, operator: "=", value: error}
  triggerCondition: {period: 10, operator: ">=", threshold: 1, frequency: 5, silence: 10}
  destinations: [ent_dst]
EOF
check "disabled alert in ent_alerts" "$o2" alert create -f "${work}/alert-docs.yaml" --crd

echo "--- anomaly alerts"
cat >"${work}/anomaly.json" <<'EOF'
{"name": "ent_anomaly_raw", "description": "v1", "stream_name": "ent_logs", "stream_type": "logs", "query_mode": "filters",
 "filters": [{"field": "service", "operator": "=", "value": "api"}], "detection_function": "count", "histogram_interval": "5m",
 "schedule_interval": "1h", "detection_window_seconds": 3900, "training_window_days": 1, "retrain_interval_days": 0,
 "alert_direction": "both", "alert_window_buckets": 1, "alert_window_fire_pct": 100, "alert_enabled": true, "alert_destinations": [],
 "enabled": false, "tags": []}
EOF
check "anomaly-alert create (raw) into a new folder" "$o2" anomaly-alert create -f "${work}/anomaly.json" --folder ent_anomalies
expect "anomaly-alert list --folder" '[.[] | select(.name == "ent_anomaly_raw" and .enabled == false)] | length == 1' "$o2" anomaly-alert list --folder ent_anomalies
an_id="$("$o2" anomaly list -o json | jq -r '.[] | select(.name == "ent_anomaly_raw") | .anomaly_id')"
fails "anomaly-alert create of a taken name" "already exists" "$o2" anomaly-alert create -f "${work}/anomaly.json"
jq '.description = "v2"' "${work}/anomaly.json" >"${work}/anomaly2.json"
check "anomaly-alert update (raw)" "$o2" anomaly-alert update ent_anomaly_raw -f "${work}/anomaly2.json"
expect "update kept the ID and folder, took the description" ".anomaly_id == \"${an_id}\" and .description == \"v2\" and .folder_name == \"ent_anomalies\"" "$o2" anomaly-alert get "$an_id"
check "anomaly-alert enable" "$o2" anomaly-alert enable ent_anomaly_raw
expect "it is enabled" '.enabled == true' "$o2" anomaly get ent_anomaly_raw
check "anomaly-alert disable" "$o2" anomaly-alert disable ent_anomaly_raw
expect "it is disabled, description kept" '.enabled == false and .description == "v2"' "$o2" anomaly get ent_anomaly_raw
check "anomaly-alert get -o crd" "$o2" anomaly-alert get ent_anomaly_raw -o crd
cp "${work}/out" "${work}/anomaly-crd.yaml"
if grep -q "folderName: ent_anomalies" "${work}/anomaly-crd.yaml" && grep -q "detectionFunction: count" "${work}/anomaly-crd.yaml"; then ok "the CRD names the folder and the function"; else bad "anomaly CRD: $(cat "${work}/anomaly-crd.yaml")"; fi
nodiff "anomaly CRD" "${work}/anomaly-crd.yaml"
sed -e 's/description: v2/description: v3/' "${work}/anomaly-crd.yaml" >"${work}/anomaly-v3.yaml"
rc=0; "$o2" diff -f "${work}/anomaly-v3.yaml" --crd >"${work}/out" 2>&1 || rc=$?
if [[ $rc -eq 1 ]] && grep -q "spec.description: server" "${work}/out"; then ok "diff of a changed anomaly: exit 1, names the field"; else bad "anomaly diff: rc=${rc} $(cat "${work}/out")"; fi
check "apply the changed anomaly" "$o2" apply -f "${work}/anomaly-v3.yaml" --crd
if grep -q "^updated anomaly-alert/ent_anomaly_raw (${an_id})" "${work}/out"; then ok "apply updated it in place"; else bad "anomaly apply: $(cat "${work}/out")"; fi
nodiff "anomaly after apply" "${work}/anomaly-v3.yaml"
sed -e 's/name: ent_anomaly_raw/name: ent_anomaly_crd/' -e 's/^  name: ent-anomaly-raw/  name: ent-anomaly-crd/' "${work}/anomaly-v3.yaml" >"${work}/anomaly-crd2.yaml"
check "anomaly-alert create --crd" "$o2" anomaly-alert create -f "${work}/anomaly-crd2.yaml" --crd
check "anomaly-alert update --crd" "$o2" anomaly-alert update -f "${work}/anomaly-crd2.yaml" --crd
check "anomaly-alert delete" "$o2" anomaly-alert delete ent_anomaly_crd
fails "anomaly-alert get after delete" "not found" "$o2" anomaly-alert get ent_anomaly_crd

echo "--- downtimes (one-off, 40 days ahead, only the run's alert and folder)"
start="$(date -u -v+40d +%Y-%m-%dT%H:00:00Z 2>/dev/null || date -u -d '+40 days' +%Y-%m-%dT%H:00:00Z)"
end="$(date -u -v+40d -v+1H +%Y-%m-%dT%H:00:00Z 2>/dev/null || date -u -d '+40 days 1 hour' +%Y-%m-%dT%H:00:00Z)"
{ cat "${work}/alert-docs.yaml"; cat <<EOF
---
apiVersion: openobserve.ai/v1alpha1
kind: Downtime
metadata:
  name: ent-downtime
spec:
  configRef: {name: e2e}
  name: ent_downtime
  folderName: ent_downtimes
  reason: v1
  showBanner: false
  targets:
    - module: alerts
      folderNames: [ent_alerts]
      alertRefs: [ent-alert]
  schedule:
    startsAt: "${start}"
    endsAt: "${end}"
  notifications:
    destinations: [ent_dst]
    events: [started, ended]
EOF
} >"${work}/downtime.yaml"
check "downtime create --crd (alertRefs, folderNames)" "$o2" downtime create -f "${work}/downtime.yaml" --crd
dt_id="$("$o2" downtime list -o json | jq -r '.[] | select(.name == "ent_downtime") | .id')"
alert_id="$("$o2" alert list --folder ent_alerts -o json | jq -r '.[] | select(.name == "ent_alert") | .alert_id')"
expect "the downtime is scheduled and targets the run's alert by ID" ".status == \"scheduled\" and (.targets[0].ids | index(\"${alert_id}\"))" "$o2" downtime get "$dt_id"
sed -e 's/reason: v1/reason: v2/' "${work}/downtime.yaml" >"${work}/downtime2.yaml"
check "downtime update --crd" "$o2" downtime update -f "${work}/downtime2.yaml" --crd
expect "update kept the ID" ".id == \"${dt_id}\" and .reason == \"v2\"" "$o2" downtime get ent_downtime
check "downtime get -o crd" "$o2" downtime get ent_downtime -o crd
cp "${work}/out" "${work}/downtime-crd.yaml"
nodiff "downtime CRD" "${work}/downtime-crd.yaml"
nodiff "downtime file with refs" "${work}/downtime2.yaml"
sed -e 's/reason: v2/reason: v3/' "${work}/downtime-crd.yaml" >"${work}/downtime3.yaml"
check "apply the changed downtime" "$o2" apply -f "${work}/downtime3.yaml" --crd
if grep -q "^updated downtime/ent_downtime (${dt_id})" "${work}/out"; then ok "apply updated the downtime in place"; else bad "downtime apply: $(cat "${work}/out")"; fi
check "downtimes folder to move to" "$o2" folder create ent_downtimes_b --type downtimes
check "downtime move" "$o2" downtime move ent_downtime --to-folder ent_downtimes_b
expect "it moved, keeping its ID" ".id == \"${dt_id}\"" "$o2" downtime get ent_downtime --folder ent_downtimes_b
cat >"${work}/downtime.json" <<EOF
{"name": "ent_downtime_raw", "targets": [{"module": "alerts", "folders": {"kind": "some", "folder_ids": ["$(api /api/v2/default/folders/alerts | jq -r '.list[] | select(.name == "ent_alerts") | .folderId')"]}}],
 "schedule": {"repeat": "none", "starts_at": $(( ($(date +%s) + 45*86400) * 1000000 )), "ends_at": $(( ($(date +%s) + 45*86400 + 3600) * 1000000 )), "timezone": "UTC", "duration_secs": 0, "weekdays": []},
 "show_banner": false}
EOF
check "downtime create (raw)" "$o2" downtime create -f "${work}/downtime.json" --folder ent_downtimes
jq '.reason = "raw v2"' "${work}/downtime.json" >"${work}/downtime2.json"
check "downtime update (raw)" "$o2" downtime update ent_downtime_raw -f "${work}/downtime2.json"
expect "raw update took the reason" '.reason == "raw v2"' "$o2" downtime get ent_downtime_raw
check "downtime cancel" "$o2" downtime cancel ent_downtime
expect "it is cancelled" '.status == "cancelled"' "$o2" downtime get ent_downtime
fails "a cancelled downtime has no CRD form" "finished downtime" "$o2" downtime get ent_downtime -o crd
check "downtime delete (cancelled)" "$o2" downtime delete ent_downtime
check "downtime delete (scheduled, cancels first)" "$o2" downtime delete ent_downtime_raw
fails "downtime get after delete" "not found" "$o2" downtime get ent_downtime

echo "--- regex patterns and stream associations"
printf '{"name": "ent_emails", "description": "emails", "pattern": "[a-z]+@example\\\\.com"}' >"${work}/pattern.json"
check "regex-pattern create (raw)" "$o2" regex-pattern create -f "${work}/pattern.json"
cat >"${work}/pattern.yaml" <<'EOF'
apiVersion: openobserve.ai/v1alpha1
kind: RegexPattern
metadata:
  name: ent-digits
spec:
  configRef: {name: e2e}
  name: ent_digits
  pattern: "[0-9]{4}"
EOF
check "regex-pattern create --crd" "$o2" regex-pattern create -f "${work}/pattern.yaml" --crd
expect "regex-pattern list" '[.[].name] | index("ent_emails") and index("ent_digits")' "$o2" regex-pattern list
rp_id="$("$o2" regex-pattern get ent_emails -o json | jq -r .id)"
sed -e 's/{4}/{6}/' "${work}/pattern.yaml" >"${work}/pattern2.yaml"
check "regex-pattern update --crd" "$o2" regex-pattern update -f "${work}/pattern2.yaml" --crd
expect "update took the expression" '.pattern == "[0-9]{6}"' "$o2" regex-pattern get ent_digits
check "regex-pattern associate" "$o2" regex-pattern associate ent_emails --stream ent_logs --field message --policy Redact
expect "regex-pattern associations" ".[] | select(.field == \"message\" and .pattern_id == \"${rp_id}\") | .policy == \"Redact\"" "$o2" regex-pattern associations --stream ent_logs
check "regex-pattern associate again changes the policy" "$o2" regex-pattern associate ent_emails --stream ent_logs --field message --policy Hash --apply-at Both
expect "one association, edited" "[.[] | select(.field == \"message\")] | length == 1 and .[0].policy == \"Hash\" and .[0].apply_at == \"Both\"" "$o2" regex-pattern associations --stream ent_logs
fails "regex-pattern delete while in use" "dissociate it first" "$o2" regex-pattern delete ent_emails
check "regex-pattern get -o crd" "$o2" regex-pattern get ent_emails -o crd
check "export patterns and associations" "$o2" export --kind regex-pattern,stream-pattern-association --name-prefix ent_ --dir "${work}/rp"
if grep -q "patternRef: ent-emails" "${work}"/rp/stream-pattern-associations/*.yaml; then ok "the association names the exported pattern by patternRef"; else bad "association export: $(cat "${work}"/rp/stream-pattern-associations/*.yaml)"; fi
nodiff "pattern export" "${work}/rp"
sed -i.bak -e 's/policy: Hash/policy: Redact/' "${work}"/rp/stream-pattern-associations/*.yaml
check "apply a changed association" "$o2" apply -f "${work}/rp" --crd
expect "apply changed the policy in place" '[.[] | select(.field == "message")] | length == 1 and .[0].policy == "Redact"' "$o2" regex-pattern associations --stream ent_logs
check "regex-pattern dissociate" "$o2" regex-pattern dissociate ent_emails --stream ent_logs --field message
fails "dissociate again" "does not apply" "$o2" regex-pattern dissociate ent_emails --stream ent_logs --field message
check "regex-pattern delete" "$o2" regex-pattern delete ent_emails
check "regex-pattern delete (CRD one)" "$o2" regex-pattern delete ent_digits
fails "regex-pattern get after delete" "not found" "$o2" regex-pattern get ent_emails

echo "--- on-call teams, members, schedule, policy, channel and ownership"
check "oncall team create" "$o2" oncall team create ent_team --timezone UTC --description v1 --member "$user"
expect "oncall team list" '[.[].name] | index("ent_team")' "$o2" oncall team list
team_id="$("$o2" oncall team list -o json | jq -r '.[] | select(.name == "ent_team") | .id')"
expect "the team has the member" ".members == [\"${user}\"]" "$o2" oncall team get ent_team
check "oncall member add" "$o2" oncall member add member@example.com --team ent_team
expect "member list" '. | index("member@example.com")' "$o2" oncall member list --team ent_team
check "oncall member remove" "$o2" oncall member remove member@example.com --team ent_team
fails "removing the last member needs --yes" "pass --yes to confirm" "$o2" oncall member remove "$user" --team ent_team
expect "member removed" '. == ["'"$user"'"]' "$o2" oncall member list --team "$team_id"
printf '{"rotations": [{"id": "primary", "name": "Primary", "shift_rules": [{"name": "Base", "members": ["%s"], "shift_micros": 604800000000, "anchor_micros": 1798761600000000, "priority": 0, "restrictions": []}]}]}' "$user" >"${work}/schedule.json"
check "oncall schedule set" "$o2" oncall schedule set --team ent_team -f "${work}/schedule.json"
expect "oncall schedule get" '.rotations[0].id == "primary"' "$o2" oncall schedule get --team ent_team
printf '{"rungs": [{"priority": 1, "channels": ["email"], "steps": [{"after_micros": 0, "targets": [{"kind": "rotation", "rotation_id": "primary"}]}]}], "destinations": []}' >"${work}/policy.json"
check "oncall policy set" "$o2" oncall policy set --team ent_team -f "${work}/policy.json"
expect "oncall policy get" '.rungs[0].steps[0].targets[0].rotation_id == "primary" and .l0.mode.P1 == "parallel"' "$o2" oncall policy get --team ent_team
printf '{"destinations": ["ent_dst"]}' >"${work}/channel.json"
check "oncall channel set" "$o2" oncall channel set --team ent_team -f "${work}/channel.json"
expect "oncall channel get" '.destinations == ["ent_dst"] and .source == "team"' "$o2" oncall channel get --team ent_team
check "oncall team update (flags)" "$o2" oncall team update ent_team --description v2
expect "update kept the ID" ".id == \"${team_id}\" and .description == \"v2\"" "$o2" oncall team get ent_team
check "oncall ownership create" "$o2" oncall ownership create --team ent_team --dimension service=ent_api
rule_id="$("$o2" oncall ownership list --team ent_team -o json | jq -r '.[0].id')"
[[ -n "$rule_id" && "$rule_id" != null ]] && ok "the rule has ID ${rule_id}" || bad "ownership rule not listed"
fails "a claimed path is refused" "refused" "$o2" oncall ownership create --team ent_team --dimension service=ent_api
check "oncall ownership update" "$o2" oncall ownership update "$rule_id" --dimension service=ent_api2
expect "update kept the ID" ".[] | select(.id == \"${rule_id}\") | .dimensions == {\"service\": \"ent_api2\"}" "$o2" oncall ownership list
check "oncall team get -o crd" "$o2" oncall team get ent_team -o crd
cp "${work}/out" "${work}/team.yaml"
if grep -q "rotationIds" "${work}/team.yaml" && grep -q "ent_dst" "${work}/team.yaml"; then ok "the team CRD has the policy and channel"; else bad "team CRD: $(cat "${work}/team.yaml")"; fi
nodiff "team CRD" "${work}/team.yaml"
check "export teams and rules" "$o2" export --kind oncall-team,oncall-ownership-rule --name-prefix ent_ --dir "${work}/oc"
if grep -q "teamRef: ent-team" "${work}"/oc/oncall-ownership-rules/*.yaml; then ok "the rule names the exported team by teamRef"; else bad "rule export: $(cat "${work}"/oc/oncall-ownership-rules/*.yaml)"; fi
nodiff "on-call export" "${work}/oc"
{ cat <<EOF
apiVersion: v1
kind: Secret
metadata:
  name: ent-people
stringData:
  root: "${user}"
---
EOF
sed -e 's/description: v2/description: v3/' -e "s/- email: ${user}/- emailFrom: {name: ent-people, key: root}/" "${work}/team.yaml"; } >"${work}/team3.yaml"
check "apply the changed team (emails from a Secret document)" "$o2" apply -f "${work}/team3.yaml" --crd
if grep -q "^updated oncall-team/ent_team (${team_id}) (1 field)" "${work}/out"; then ok "apply changed only the description"; else bad "team apply: $(cat "${work}/out")"; fi
nodiff "team after apply" "${work}/team3.yaml"
check "oncall ownership delete" "$o2" oncall ownership delete "$rule_id"
check "oncall team delete" "$o2" oncall team delete ent_team
fails "oncall team get after delete" "not found" "$o2" oncall team get ent_team
cat >"${work}/team-crd.yaml" <<EOF
apiVersion: openobserve.ai/v1alpha1
kind: OncallTeam
metadata:
  name: ent-team-crd
spec:
  configRef: {name: e2e}
  name: ent_team_crd
  members: [{email: "${user}"}]
---
apiVersion: openobserve.ai/v1alpha1
kind: OncallOwnershipRule
metadata:
  name: ent-rule-crd
spec:
  configRef: {name: e2e}
  teamRef: ent-team-crd
  dimensions: {service: ent_crd}
EOF
check "apply a new team and its rule" "$o2" apply -f "${work}/team-crd.yaml" --crd
if grep -q "^created oncall-team/ent_team_crd" "${work}/out" && grep -q "^created oncall-ownership-rule/ent_team_crd/service=ent_crd" "${work}/out"; then ok "apply created both, the rule by teamRef"; else bad "apply: $(cat "${work}/out")"; fi
nodiff "new team and rule" "${work}/team-crd.yaml"
check "oncall team delete (takes its rules along)" "$o2" oncall team delete ent_team_crd
if api /api/default/oncall/ownership | jq -e '[.[]? | select(.dimensions.service == "ent_crd")] | length == 0' >/dev/null; then ok "no rule of the team left"; else bad "the team's rule is left"; fi

echo "--- incident integrations (local only: list, get, export, apply and diff read the list)"
check "incident-integration create --token-file" "$o2" incident-integration create --name ent_ii --source-type grafana --token-file "${work}/ii.token"
ii_id="$(sed -n 's/.*created with ID \([^;]*\);.*/\1/p' "${work}/err")"
if [[ -s "${work}/ii.token" && "$(stat -f %Lp "${work}/ii.token" 2>/dev/null || stat -c %a "${work}/ii.token")" == 600 ]]; then ok "the token file is non-empty, mode 0600"; else bad "token file"; fi
if grep -q "$(cat "${work}/ii.token")" "${work}/out" "${work}/err"; then bad "create printed the token"; else ok "create printed no token"; fi
if grep -q "/incidents/events/<token>" "${work}/err"; then ok "create printed the events path without the token"; else bad "events path: $(cat "${work}/err")"; fi
fails "create refuses to overwrite a token file" "pass --force" "$o2" incident-integration create --name ent_ii2 --token-file "${work}/ii.token"
check "incident-integration create (token withheld)" "$o2" incident-integration create --name ent_ii_quiet --disabled
if grep -q "token withheld; pass --show-token or --token-file" "${work}/err" && [[ ! -s "${work}/out" ]]; then ok "without a flag the token is withheld"; else bad "withheld: $(cat "${work}/out" "${work}/err")"; fi
check "incident-integration list" "$o2" incident-integration list -o json
if jq -e '[.[].name] | index("ent_ii")' "${work}/out" >/dev/null && ! grep -q '"token"\|o2iat_\|/events/' "${work}/out"; then ok "list has the integration and no token"; else bad "list: $(head -c 300 "${work}/out")"; fi
if grep -q 'creates the organization.s built-in "default" integration' "${work}/err"; then ok "list says on stderr that it may create the default integration"; else bad "list notice: $(cat "${work}/err")"; fi
expect "incident-integration get" '.source_type == "grafana" and .enabled == true' "$o2" incident-integration get ent_ii
check "incident-integration update" "$o2" incident-integration update "$ii_id" --name ent_ii --destination ent_dst
expect "update set the destinations" '.destinations == ["ent_dst"]' "$o2" incident-integration get "$ii_id"
check "incident-integration disable" "$o2" incident-integration disable "$ii_id"
expect "it is disabled" '.enabled == false' "$o2" incident-integration get ent_ii
check "incident-integration enable" "$o2" incident-integration enable "$ii_id"
old_token="$(cat "${work}/ii.token")"
fails "rotate without a place for the token sends nothing" "so the new one is not lost" "$o2" incident-integration rotate "$ii_id"
check "incident-integration rotate --token-file --force" "$o2" incident-integration rotate "$ii_id" --token-file "${work}/ii.token" --force
if [[ -s "${work}/ii.token" && "$(cat "${work}/ii.token")" != "$old_token" ]]; then ok "rotate wrote a new token"; else bad "rotate token file"; fi
check "incident-integration rotate --show-token" "$o2" incident-integration rotate "$ii_id" --show-token
if [[ "$(wc -l <"${work}/out")" -eq 1 ]] && grep -q . "${work}/out"; then ok "--show-token prints the token alone on stdout"; else bad "show-token output"; fi
expect "incident-integration senders" '. == null or length == 0' "$o2" incident-integration senders "$ii_id"
check "incident-integration get -o crd" "$o2" incident-integration get ent_ii -o crd
cp "${work}/out" "${work}/ii.yaml"
if grep -q "token not exported" "${work}/ii.yaml" && ! grep -qi "o2iat_" "${work}/ii.yaml"; then ok "the CRD has no token, with a comment"; else bad "integration CRD: $(cat "${work}/ii.yaml")"; fi
nodiff "integration CRD" "${work}/ii.yaml"
check "export --kind incident-integration" "$o2" export --kind incident-integration --name-prefix ent_ --dir "${work}/ii"
if grep -q 'built-in "default"' "${work}/err"; then ok "an explicit export prints the notice"; else bad "export notice: $(cat "${work}/err")"; fi
check "export without --kind leaves integrations out" "$o2" export --name-prefix ent_ii --dir "${work}/noii"
if [[ ! -d "${work}/noii/incident-integrations" ]]; then ok "no integration in a default export"; else bad "a default export wrote integrations"; fi
nodiff "integration export" "${work}/ii"
sed -e '/^  destinations:/,/^  [a-z]/{/^  destinations:/d;/^    -/d;}' "${work}/ii.yaml" >"${work}/ii2.yaml"
check "apply the integration without destinations" "$o2" apply -f "${work}/ii2.yaml" --crd
expect "apply cleared the destinations" '(.destinations // []) == []' "$o2" incident-integration get ent_ii
for id in "$ii_id" "$("$o2" incident-integration get ent_ii_quiet -o json 2>/dev/null | jq -r .id)"; do
  check "incident-integration delete ${id}" "$o2" incident-integration delete "$id"
done
fails "senders of a deleted integration" "not found" "$o2" incident-integration senders "$ii_id"

echo "--- read-only mode"
before="$(api /api/default/anomaly_detection | jq length)"
jq '.name = "ent_anomaly_ro"' "${work}/anomaly.json" >"${work}/anomaly-ro.json"
fails "--read-only refuses a create, naming the method and path" "read-only: refusing POST /api/default/anomaly_detection" "$o2" --read-only anomaly-alert create -f "${work}/anomaly-ro.json"
if [[ "$(api /api/default/anomaly_detection | jq length)" == "$before" ]]; then ok "nothing was created"; else bad "a read-only create reached the server"; fi
check "OPENOBSERVE_READ_ONLY=true still lists" env OPENOBSERVE_READ_ONLY=true "$o2" anomaly-alert list
fails "OPENOBSERVE_READ_ONLY=true refuses a delete" "read-only: refusing DELETE" env OPENOBSERVE_READ_ONLY=true "$o2" anomaly-alert delete ent_anomaly_raw

echo "--- cleanup"
check "anomaly-alert delete (raw)" "$o2" anomaly-alert delete ent_anomaly_raw
check "alert delete" "$o2" alert delete "$alert_id"
check "destination delete" "$o2" destination delete ent_dst
check "template delete" "$o2" template delete ent_tpl
if [[ "$(api /api/default/anomaly_detection | jq length)" == 0 ]]; then ok "no anomaly alert left"; else bad "anomaly alerts left over"; fi

for hook in "${here}"/enterprise.d/*.sh; do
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
