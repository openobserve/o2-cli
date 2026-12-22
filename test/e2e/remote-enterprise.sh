# Sourced by remote.sh: the Enterprise kinds of the o2 CLI on a shared organization, under remote.sh's safety rules.
# On Cloud and Enterprise every object is the run's own (named ${P}*), disabled or a month ahead, and removed again;
# incident integrations are never listed, read by name, exported, applied or diffed, only handled by the IDs the run created.
# On open source each command group must fail with the EnterpriseRequired line and create nothing.
# Uses remote.sh's P, org, edition, o2, work, here, fixtures and its helpers ok, bad, check, fails, server, guard, render, api,
# ours_only, record and recorded; every object created here goes into the run's ledger, which teardown deletes from.

# incident_id_file NAME: where the create of integration NAME writes its ID (--id-file), apart from any message it prints
incident_id_file() { echo "${work}/incident-${1}.id"; }

# record_incident NAME: records the integration by the ID its create wrote to its ID file once OpenObserve confirmed the create,
# a create that failed in a later step (such as --disabled) included; never from message text. Sets incident_id.
record_incident() {
  local file
  file="$(incident_id_file "$1")"
  incident_id=""
  if [[ -s "$file" ]] && [[ $(grep -c . "$file") -eq 1 ]] && valid_id "$(cat "$file")"; then
    incident_id="$(cat "$file")"
    record incident_integration "$1" "" "$incident_id"
  fi
  rm -f "$file"
}

# member_team NAME: an OncallTeam CRD on stdout whose only member is the test account; it is piped, never written to a file
member_team() {
  jq -n --arg n "$1" --arg u "$O2_E2E_USERNAME" '{apiVersion: "openobserve.ai/v1alpha1", kind: "OncallTeam", metadata: {name: "o2e2e-team"},
    spec: {configRef: {name: "unused"}, name: $n, timezone: "UTC", description: "o2 e2e", members: [{email: $u}]}}'
}

if [[ "$edition" == opensource ]]; then
  echo "--- Enterprise kinds on open source: one command per group, each refused with the edition named"
  fails "anomaly-alert list" "requires OpenObserve Enterprise" "$o2" anomaly-alert list
  fails "downtime list" "requires OpenObserve Enterprise" "$o2" downtime list
  fails "regex-pattern list" "requires OpenObserve Enterprise" "$o2" regex-pattern list
  fails "oncall team list" "requires OpenObserve Enterprise" "$o2" oncall team list
  fails "oncall ownership list" "requires OpenObserve Enterprise" "$o2" oncall ownership list
  fails "incident-integration senders of a random ID" "requires OpenObserve Enterprise" "$o2" incident-integration senders "o2e2e$(printf '%08x' $((RANDOM * RANDOM)))"
  return 0
fi

echo "--- Enterprise kinds: setup (a template, an example.com destination and an alert folder of the run)"
render template.json ent-tpl.json v1 "" "s/${P}_tpl_raw/${P}_ent_tpl/"
render destination.json ent-dst.json v1 "" "s/${P}_dst_raw/${P}_ent_dst/; s/${P}_tpl_raw/${P}_ent_tpl/"
check "template ${P}_ent_tpl" "$o2" create template -f "${work}/ent-tpl.json"
recorded template "${P}_ent_tpl"
check "destination ${P}_ent_dst (example.com)" "$o2" create destination -f "${work}/ent-dst.json"
recorded destination "${P}_ent_dst"
check "alerts folder ${P}_ent" "$o2" folder create "${P}_ent" --type alerts
recorded folder_alerts "${P}_ent"
check "downtimes folder ${P}_downtimes" "$o2" folder create "${P}_downtimes" --type downtimes
recorded folder_downtimes "${P}_downtimes"
check "downtimes folder ${P}_downtimes_b" "$o2" folder create "${P}_downtimes_b" --type downtimes
recorded folder_downtimes "${P}_downtimes_b"

# probe KIND LEDGER-KIND NAME CREATE... -- GET... -- DELETE...: a throwaway create, get and delete of NAME; a kind whose probe
# fails is skipped, and the throwaway goes into the ledger once created, so a failed delete leaves it to teardown
probe() {
  local kind="$1" lkind="$2" name="$3" step=create part=() rc=0
  shift 3
  for arg in "$@" --; do
    if [[ "$arg" == -- ]]; then
      if ! "${part[@]}" >"${work}/out" 2>"${work}/err"; then rc=1; break; fi
      [[ "$step" == create ]] && record "$lkind" "$name"
      part=()
      [[ "$step" == create ]] && step=get || step=delete
      continue
    fi
    part+=("$arg")
  done
  if [[ $rc -eq 0 ]]; then
    ok "${kind}: throwaway create, get and delete"
    return 0
  fi
  echo "SKIP    ${kind}: the throwaway ${step} failed, so the kind is skipped: $(tail -n 1 "${work}/err" | cut -c1-200)"
  return 1
}

echo "--- regex patterns and stream associations (only on the run's stream)"
render pattern.json pattern-probe.json v1 "" "s/${P}_pattern/${P}_probe_pattern/"
if probe regex-pattern regex_pattern "${P}_probe_pattern" "$o2" regex-pattern create -f "${work}/pattern-probe.json" -- "$o2" regex-pattern get "${P}_probe_pattern" -- "$o2" regex-pattern delete "${P}_probe_pattern"; then
  render pattern.json pattern.json
  check "regex-pattern create" "$o2" regex-pattern create -f "${work}/pattern.json"
  recorded regex_pattern "${P}_pattern"
  rp_id="$("$o2" regex-pattern get "${P}_pattern" -o json 2>/dev/null | jq -r '.id // empty')"
  [[ -n "$rp_id" ]] && ok "regex-pattern get: ID ${rp_id}" || bad "regex-pattern get"
  jq '.pattern = "o2e2e[0-9]{8}"' "${work}/pattern.json" >"${work}/pattern2.json"
  check "regex-pattern update" "$o2" regex-pattern update "${P}_pattern" -f "${work}/pattern2.json"
  server "the update kept the ID and took the expression" ".patterns[] | select(.id == \"${rp_id}\") | .pattern == \"o2e2e[0-9]{8}\"" "/api/${org}/re_patterns"
  guard "${P}_logs" || exit 1
  check "regex-pattern associate (the run's stream)" "$o2" regex-pattern associate "${P}_pattern" --stream "${P}_logs" --field message --policy Redact --apply-at AtSearch
  check "regex-pattern associations" "$o2" regex-pattern associations --stream "${P}_logs" -o json
  if jq -e --arg id "$rp_id" '[.[] | select(.pattern_id == $id and .field == "message" and .policy == "Redact")] | length == 1' "${work}/out" >/dev/null; then ok "the association is on the run's stream"; else bad "associations: $(head -c 200 "${work}/out")"; fi
  check "regex-pattern associate again changes the policy in place" "$o2" regex-pattern associate "${P}_pattern" --stream "${P}_logs" --field message --policy Hash --apply-at AtSearch
  fails "regex-pattern delete while associated" "dissociate it first" "$o2" regex-pattern delete "${P}_pattern"
  check "regex-pattern get -o crd" "$o2" regex-pattern get "${P}_pattern" -o crd
  check "export the run's patterns and associations (--name-prefix)" "$o2" export --kind regex-pattern,stream-pattern-association --name-prefix "$P" --dir "${work}/ent-rp"
  if grep -q "patternRef:" "${work}"/ent-rp/stream-pattern-associations/*.yaml 2>/dev/null; then ok "the association names the exported pattern by patternRef"; else bad "association export"; fi
  rc=0; "$o2" diff -f "${work}/ent-rp" --crd >"${work}/out" 2>"${work}/err" || rc=$?
  ours_only "${work}/out"
  [[ $rc -eq 0 ]] && ok "diff of the pattern export: no differences" || bad "pattern diff rc=${rc}: $(head -c 300 "${work}/out") $(tail -n 1 "${work}/err")"
  sed -i.bak -e 's/policy: Hash/policy: Redact/' "${work}"/ent-rp/stream-pattern-associations/*.yaml
  check "apply of the edited association export" "$o2" apply -f "${work}/ent-rp" --crd
  ours_only "${work}/out"
  if grep -q "^updated stream-pattern-association/${P}_logs/message/${P}_pattern" "${work}/out"; then ok "apply changed the policy in place"; else bad "association apply: $(cat "${work}/out")"; fi
  rc=0; "$o2" diff -f "${work}/ent-rp" --crd >"${work}/out" 2>&1 || rc=$?
  [[ $rc -eq 0 ]] && ok "diff after apply: no differences" || bad "diff after apply rc=${rc}"
  check "regex-pattern dissociate" "$o2" regex-pattern dissociate "${P}_pattern" --stream "${P}_logs" --field message
  check "regex-pattern delete" "$o2" regex-pattern delete "${P}_pattern"
  fails "regex-pattern get after delete" "not found" "$o2" regex-pattern get "${P}_pattern"
fi

echo "--- anomaly alerts (disabled, one training day, no retraining, the run's stream and folder)"
render anomaly.json anomaly-probe.json v1 "" "s/${P}_anomaly/${P}_probe_anomaly/"
if probe anomaly-alert anomaly "${P}_probe_anomaly" "$o2" anomaly-alert create -f "${work}/anomaly-probe.json" --folder "${P}_ent" -- "$o2" anomaly-alert get "${P}_probe_anomaly" -- "$o2" anomaly-alert delete "${P}_probe_anomaly"; then
  render anomaly.json anomaly.json v1; render anomaly.json anomaly2.json v2
  check "anomaly-alert create into ${P}_ent" "$o2" anomaly-alert create -f "${work}/anomaly.json" --folder "${P}_ent"
  recorded anomaly "${P}_anomaly"
  an="$(api GET "/api/${org}/anomaly_detection" | jq -c --arg n "${P}_anomaly" '[.[]? | select(.name == $n)] | first // empty')"
  an_id="$(jq -r '.anomaly_id // empty' <<<"${an:-null}")"
  if jq -e --arg f "${P}_ent" '.enabled == false and .training_window_days == 1 and .retrain_interval_days == 0 and (.folder_name == $f or .folder_id != "default")' <<<"${an:-null}" >/dev/null; then
    ok "the anomaly alert is disabled, trains one day, never retrains, in ${P}_ent"
  else
    bad "anomaly on the server: $(jq -c '{enabled, training_window_days, retrain_interval_days, folder_id}' <<<"${an:-null}")"
  fi
  check "anomaly-alert get" "$o2" anomaly-alert get "${P}_anomaly" -o json
  check "anomaly-alert update (raw)" "$o2" anomaly-alert update "${P}_anomaly" -f "${work}/anomaly2.json"
  server "the update kept the ID, the folder and disabled" ".[] | select(.anomaly_id == \"${an_id}\") | .enabled == false and (.description | contains(\"v2\")) and .folder_id != \"default\"" "/api/${org}/anomaly_detection"
  check "anomaly-alert disable (already disabled)" "$o2" anomaly-alert disable "$an_id"
  server "it stays disabled" ".[] | select(.anomaly_id == \"${an_id}\") | .enabled == false" "/api/${org}/anomaly_detection"
  check "anomaly-alert get -o crd" "$o2" anomaly-alert get "${P}_anomaly" -o crd
  cp "${work}/out" "${work}/anomaly-crd.yaml"
  if grep -q "enabled: false" "${work}/anomaly-crd.yaml" && grep -q "folderName: ${P}_ent" "${work}/anomaly-crd.yaml"; then ok "the CRD is disabled, in ${P}_ent"; else bad "anomaly CRD"; fi
  sed -e 's/o2 e2e v2,/o2 e2e v3,/' "${work}/anomaly-crd.yaml" >"${work}/anomaly-v3.yaml"
  check "apply of the edited anomaly export" "$o2" apply -f "${work}/anomaly-v3.yaml" --crd
  ours_only "${work}/out"
  if grep -q "^updated anomaly-alert/${P}_anomaly (${an_id})" "${work}/out"; then ok "apply updated the anomaly alert in place"; else bad "anomaly apply: $(cat "${work}/out")"; fi
  rc=0; "$o2" diff -f "${work}/anomaly-v3.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
  ours_only "${work}/out"
  [[ $rc -eq 0 ]] && ok "diff after apply: no differences" || bad "anomaly diff rc=${rc}: $(head -c 300 "${work}/out") $(head -c 500 "${work}/err")"
  server "still disabled after apply" ".[] | select(.anomaly_id == \"${an_id}\") | .enabled == false" "/api/${org}/anomaly_detection"
  check "anomaly-alert delete" "$o2" anomaly-alert delete "${P}_anomaly"
  fails "anomaly-alert get after delete" "not found" "$o2" anomaly-alert get "${P}_anomaly"
fi

echo "--- downtimes (one-off, 40 days ahead, only the run's alert and folder)"
dt_start="$(date -u -v+40d +%Y-%m-%dT%H:00:00Z 2>/dev/null || date -u -d '+40 days' +%Y-%m-%dT%H:00:00Z)"
dt_end="$(date -u -v+40d -v+1H +%Y-%m-%dT%H:00:00Z 2>/dev/null || date -u -d '+40 days 1 hour' +%Y-%m-%dT%H:00:00Z)"
render downtime.yaml downtime.yaml v1 "${P}_ent" "s/__START__/${dt_start}/; s/__END__/${dt_end}/"
render downtime.yaml downtime-probe.yaml v1 "${P}_ent" "s/__START__/${dt_start}/; s/__END__/${dt_end}/; s/${P}_downtime\"/${P}_probe_downtime\"/"
awk '/^---$/ { exit } { print }' "${work}/downtime.yaml" >"${work}/downtime-alert.yaml"
check "the run's disabled alert for the downtime" "$o2" alert create -f "${work}/downtime-alert.yaml" --crd
recorded alert "${P}_ent_alert"
if probe downtime downtime "${P}_probe_downtime" "$o2" downtime create -f "${work}/downtime-probe.yaml" --crd -- "$o2" downtime get "${P}_probe_downtime" -- "$o2" downtime delete "${P}_probe_downtime"; then
  check "downtime create --crd (alertRefs, folderNames)" "$o2" downtime create -f "${work}/downtime.yaml" --crd
  recorded downtime "${P}_downtime"
  ent_alert_id="$("$o2" alert list --folder "${P}_ent" -o json 2>/dev/null | jq -r --arg n "${P}_ent_alert" '.[]? | select(.name == $n) | .alert_id')"
  dt="$(api GET "/api/v2/${org}/downtimes" | jq -c --arg n "${P}_downtime" '[.items[]? | select(.name == $n)] | first // empty')"
  dt_id="$(jq -r '.id // empty' <<<"${dt:-null}")"
  if jq -e --arg a "$ent_alert_id" --argjson min "$(( ($(date +%s) + 30*86400) * 1000000 ))" \
    '.status == "scheduled" and .schedule.repeat == "none" and .schedule.starts_at >= $min and (.targets | length) == 1 and .targets[0].ids == [$a] and (.targets[0].folders.folder_ids | length) == 1' <<<"${dt:-null}" >/dev/null; then
    ok "the downtime is one-off, scheduled 30+ days ahead, targets only the run's alert and folder"
  else
    bad "downtime on the server: $(jq -c '{status, schedule, targets}' <<<"${dt:-null}" | cut -c1-300)"
  fi
  check "downtime get" "$o2" downtime get "$dt_id" -o json
  render downtime.yaml downtime2.yaml v2 "${P}_ent" "s/__START__/${dt_start}/; s/__END__/${dt_end}/"
  check "downtime update --crd" "$o2" downtime update -f "${work}/downtime2.yaml" --crd
  server "the update kept the ID" ".items[] | select(.id == \"${dt_id}\") | .reason | contains(\"v2\")" "/api/v2/${org}/downtimes"
  check "downtime get -o crd" "$o2" downtime get "${P}_downtime" -o crd
  sed -e 's/o2 e2e v2:/o2 e2e v3:/' "${work}/out" >"${work}/downtime-v3.yaml"
  check "apply of the edited downtime export" "$o2" apply -f "${work}/downtime-v3.yaml" --crd
  ours_only "${work}/out"
  if grep -q "^updated downtime/${P}_downtime (${dt_id})" "${work}/out"; then ok "apply updated the downtime in place"; else bad "downtime apply: $(cat "${work}/out")"; fi
  rc=0; "$o2" diff -f "${work}/downtime-v3.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
  ours_only "${work}/out"
  [[ $rc -eq 0 ]] && ok "diff after apply: no differences" || bad "downtime diff rc=${rc}: $(head -c 300 "${work}/out") $(head -c 500 "${work}/err")"
  check "downtime move --to-folder ${P}_downtimes_b" "$o2" downtime move "${P}_downtime" --to-folder "${P}_downtimes_b"
  server "it moved, keeping its ID" ".items[] | select(.id == \"${dt_id}\") | .folder_id == \"$(api GET "/api/v2/${org}/folders/downtimes" | jq -r --arg n "${P}_downtimes_b" '.list[]? | select(.name == $n) | .folderId')\"" "/api/v2/${org}/downtimes"
  check "downtime cancel" "$o2" downtime cancel "${P}_downtime"
  server "it is cancelled" ".items[] | select(.id == \"${dt_id}\") | .status == \"cancelled\"" "/api/v2/${org}/downtimes"
  check "downtime delete" "$o2" downtime delete "${P}_downtime"
  fails "downtime get after delete" "not found" "$o2" downtime get "${P}_downtime"
fi
check "delete the downtime's alert" "$o2" alert delete "${P}_ent_alert"

echo "--- on-call (the test account is the only member; the only channel destination is the run's)"
if member_team "${P}_probe_team" | "$o2" oncall team create -f - --crd >"${work}/out" 2>"${work}/err" && record oncall_team "${P}_probe_team" &&
  "$o2" oncall team get "${P}_probe_team" >"${work}/out" 2>>"${work}/err" && "$o2" oncall team delete "${P}_probe_team" >"${work}/out" 2>>"${work}/err"; then
  ok "oncall-team: throwaway create, get and delete"
  oncall=on
else
  echo "SKIP    oncall-team: the throwaway create, get or delete failed, so on-call is skipped: $(tail -n 1 "${work}/err" | cut -c1-200)"
  oncall=off
fi
if [[ "$oncall" == on ]]; then
  if member_team "${P}_team" | "$o2" oncall team create -f - --crd >"${work}/out" 2>"${work}/err"; then
    ok "oncall team create (CRD on stdin, the test account as member)"
    record oncall_team "${P}_team"
  else
    bad "team create: $(tail -n 1 "${work}/err")"
  fi
  team_id="$(api GET "/api/${org}/oncall/teams" | jq -r --arg n "${P}_team" '.[]? | select(.name == $n) | .id')"
  [[ -n "$team_id" ]] && ok "oncall team list: ${P}_team has ID ${team_id}" || bad "team not listed"
  if "$o2" oncall team get "${P}_team" -o json 2>"${work}/err" | jq -e --arg u "$O2_E2E_USERNAME" '.members == [$u]' >/dev/null; then ok "the team's only member is the test account"; else bad "team members: $(tail -n 1 "${work}/err")"; fi
  check "oncall team update --description" "$o2" oncall team update "${P}_team" --description "o2 e2e v2"
  server "the update kept the ID" ".[] | select(.id == \"${team_id}\") | .description == \"o2 e2e v2\"" "/api/${org}/oncall/teams"
  # Enterprise deletes a team whose last member leaves, so removing the only member is refused without --yes and nothing is sent.
  fails "oncall member remove of the last member needs --yes" "pass --yes to confirm" "$o2" oncall member remove "$O2_E2E_USERNAME" --team "${P}_team"
  server "the team and its member are still there" "[.[] | select(.id == \"${team_id}\")] | length == 1" "/api/${org}/oncall/teams"
  check "oncall member add (the test account, already a member: no change)" "$o2" oncall member add "$O2_E2E_USERNAME" --team "${P}_team"
  if "$o2" oncall member list --team "$team_id" -o json 2>/dev/null | jq -e --arg u "$O2_E2E_USERNAME" '. == [$u]' >/dev/null; then ok "member list: only the test account"; else bad "member list"; fi
  if jq -n --arg u "$O2_E2E_USERNAME" '{rotations: [{id: "primary", name: "Primary", shift_rules: [{name: "Base", members: [$u], shift_micros: 604800000000, anchor_micros: 1798761600000000, priority: 0, restrictions: []}]}]}' |
    "$o2" oncall schedule set --team "${P}_team" -f - >"${work}/out" 2>"${work}/err"; then ok "oncall schedule set (stdin)"; else bad "schedule set: $(tail -n 1 "${work}/err")"; fi
  if "$o2" oncall schedule get --team "${P}_team" -o json 2>/dev/null | jq -e '.rotations[0].id == "primary"' >/dev/null; then ok "oncall schedule get"; else bad "schedule get"; fi
  if jq -n '{rungs: [{priority: 1, channels: ["email"], steps: [{after_micros: 0, targets: [{kind: "rotation", rotation_id: "primary"}]}, {after_micros: 600000000, targets: [{kind: "whole_team"}]}]}], destinations: []}' |
    "$o2" oncall policy set --team "${P}_team" -f - >"${work}/out" 2>"${work}/err"; then ok "oncall policy set"; else bad "policy set: $(tail -n 1 "${work}/err")"; fi
  if "$o2" oncall policy get --team "${P}_team" -o json 2>/dev/null | jq -e '.rungs[0].steps[0].targets[0].rotation_id == "primary"' >/dev/null; then ok "oncall policy get"; else bad "policy get"; fi
  if jq -n --arg d "${P}_ent_dst" '{destinations: [$d]}' | "$o2" oncall channel set --team "${P}_team" -f - >"${work}/out" 2>"${work}/err"; then ok "oncall channel set (the run's destination)"; else bad "channel set: $(tail -n 1 "${work}/err")"; fi
  if "$o2" oncall channel get --team "${P}_team" -o json 2>/dev/null | jq -e --arg d "${P}_ent_dst" '.destinations == [$d]' >/dev/null; then ok "oncall channel get"; else bad "channel get"; fi
  check "oncall ownership create (service=${P}_svc)" "$o2" oncall ownership create --team "${P}_team" --dimension "service=${P}_svc"
  recorded ownership_rule "${P}_svc"
  rule_id="$(api GET "/api/${org}/oncall/ownership" | jq -r --arg t "$team_id" '[.[]? | select(.team_id == $t)][0].id // empty')"
  [[ -n "$rule_id" ]] && ok "oncall ownership list: rule ${rule_id}" || bad "rule not listed"
  check "oncall ownership list --team" "$o2" oncall ownership list --team "${P}_team" -o json
  check "oncall ownership update" "$o2" oncall ownership update "$rule_id" --dimension "service=${P}_svc2"
  recorded ownership_rule "${P}_svc2"
  server "the update kept the ID" ".[] | select(.id == \"${rule_id}\") | .dimensions == {\"service\": \"${P}_svc2\"}" "/api/${org}/oncall/ownership"
  check "oncall team get -o crd (written to the work dir, never printed)" "$o2" oncall team get "${P}_team" -o crd
  sed -e 's/description: o2 e2e v2/description: o2 e2e v3/' "${work}/out" >"${work}/team-v3.yaml"
  : >"${work}/out"
  check "apply of the edited team export" "$o2" apply -f "${work}/team-v3.yaml" --crd
  ours_only "${work}/out"
  if grep -q "^updated oncall-team/${P}_team (${team_id}) (1 field)" "${work}/out"; then ok "apply changed only the description"; else bad "team apply: $(cat "${work}/out")"; fi
  check "export the run's team and rule (--name-prefix)" "$o2" export --kind oncall-team,oncall-ownership-rule --name-prefix "$P" --dir "${work}/ent-oc"
  if grep -q "teamRef:" "${work}"/ent-oc/oncall-ownership-rules/*.yaml 2>/dev/null; then ok "the rule names the exported team by teamRef"; else bad "rule export"; fi
  rc=0; "$o2" diff -f "${work}/ent-oc" --crd >"${work}/out" 2>"${work}/err" || rc=$?
  ours_only "${work}/out"
  [[ $rc -eq 0 ]] && ok "diff of the on-call export: no differences" || bad "on-call diff rc=${rc}: $(grep -v 'no differences' "${work}/out" | head -c 300)"
  rm -rf "${work}/ent-oc" "${work}/team-v3.yaml"
  check "oncall ownership delete" "$o2" oncall ownership delete "$rule_id"
  check "oncall team delete" "$o2" oncall team delete "${P}_team"
  fails "oncall team get after delete" "not found" "$o2" oncall team get "${P}_team"
fi

echo "--- incident integrations (created disabled, recorded by ID; never listed, read by name, exported, applied or diffed)"
rc=0; "$o2" incident-integration create --name "${P}_probe_ii" --disabled --token-file "${work}/probe.token" --id-file "$(incident_id_file "${P}_probe_ii")" >"${work}/out" 2>"${work}/err" || rc=$?
# A live token stays on disk no longer than the command that wrote it.
rm -f "${work}/probe.token"
record_incident "${P}_probe_ii"; probe_id="$incident_id"
if [[ $rc -eq 0 && -n "$probe_id" ]] && "$o2" incident-integration senders "$probe_id" >/dev/null 2>"${work}/err" && "$o2" incident-integration delete "$probe_id" >/dev/null 2>>"${work}/err"; then
  ok "incident-integration: throwaway create, senders and delete"
  incidents=on
else
  echo "SKIP    incident-integration: the throwaway create, senders or delete failed, so the kind is skipped: $(tail -n 1 "${work}/err" | cut -c1-200)"
  incidents=off
fi
if [[ "$incidents" == on ]]; then
  check "incident-integration create --disabled --token-file" "$o2" incident-integration create --name "${P}_ii" --source-type grafana --disabled --token-file "${work}/ii.token" --id-file "$(incident_id_file "${P}_ii")"
  ii_ok="$last_ok"
  # The token is checked for its mode, read into memory and its file removed at once; every later check is in the shell.
  ii_mode=bad ii_token=""
  [[ -s "${work}/ii.token" && -n "$(find "${work}/ii.token" -perm 600)" ]] && ii_mode=ok
  [[ -f "${work}/ii.token" ]] && ii_token="$(<"${work}/ii.token")"
  rm -f "${work}/ii.token"
  record_incident "${P}_ii"; ii_id="$incident_id"
  # A create that failed stops every later change to the integration; teardown deletes it when its ID was recorded.
  [[ "$ii_ok" == 1 ]] || ii_id=""
fi
if [[ "$incidents" == on && -n "${ii_id:-}" ]]; then
  if [[ "$ii_mode" == ok && -n "$ii_token" ]]; then ok "the token file is non-empty, mode 0600 (not printed)"; else bad "token file"; fi
  if [[ -n "$ii_token" && ( "$(<"${work}/out")" == *"$ii_token"* || "$(<"${work}/err")" == *"$ii_token"* ) ]]; then
    bad "create printed the token"
  else
    ok "create printed no token, and the events path without it"
  fi
  check "incident-integration update" "$o2" incident-integration update "$ii_id" --name "${P}_ii" --destination "${P}_ent_dst"
  check "incident-integration enable" "$o2" incident-integration enable "$ii_id"
  check "incident-integration disable" "$o2" incident-integration disable "$ii_id"
  check "incident-integration rotate --token-file --force" "$o2" incident-integration rotate "$ii_id" --token-file "${work}/ii.token" --force
  ii_new=""
  [[ -f "${work}/ii.token" ]] && ii_new="$(<"${work}/ii.token")"
  rm -f "${work}/ii.token"
  if [[ -n "$ii_new" && "$ii_new" != "$ii_token" ]]; then ok "rotate wrote a different token (not printed)"; else bad "rotated token"; fi
  unset ii_token ii_new
  check "incident-integration senders" "$o2" incident-integration senders "$ii_id" -o json
  check "incident-integration delete" "$o2" incident-integration delete "$ii_id"
  fails "senders after delete: not found" "not found" "$o2" incident-integration senders "$ii_id"
fi

echo "--- read-only export of the Enterprise kinds of the whole organization (parsed and counted, never printed)"
ro="${work}/ro-export"
rc=0; "$o2" --read-only export --kind anomaly-alert,downtime,regex-pattern,stream-pattern-association,oncall-team,oncall-ownership-rule --dir "$ro" >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 0 ]]; then
  counts=""
  bad_files=0
  for k in anomaly-alerts downtimes regex-patterns stream-pattern-associations oncall-teams oncall-ownership-rules; do
    n=0
    for f in "${ro}/${k}"/*.yaml; do
      [[ -e "$f" ]] || continue
      n=$((n + 1))
      { grep -q '^apiVersion: openobserve.ai/' "$f" && grep -q '^kind: ' "$f" && grep -q '^spec:' "$f"; } || bad_files=$((bad_files + 1))
    done
    counts+="${k}=${n} "
  done
  if [[ $bad_files -eq 0 ]]; then ok "read-only export: every file is a CRD document (${counts})"; else bad "read-only export: ${bad_files} files are not CRD documents"; fi
else
  bad "read-only export rc=${rc}: $(grep -c . "${work}/err") stderr lines (not shown: they may name other users' objects)"
fi
rm -rf "$ro"
