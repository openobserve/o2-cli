# Organization and platform admin commands on Enterprise: password policy, alert calibration, cipher keys, fleet, on-call routing, rate limits.
# Sourced by enterprise.sh (see README.md). Writes go to a container of its own, with cipher keys on, which the hook removes.

echo "--- org admin: switched-off features on the shared Enterprise container (O2_CIPHER_KEYS_ENABLED off)"
rc=0; "$o2" cipher-key list >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 1 && $(wc -l <"${work}/err") -eq 1 ]] && grep -q "switched off on this OpenObserve server (O2_CIPHER_KEYS_ENABLED is false)" "${work}/err"; then
  ok "cipher-key list says the setting is off"
elif [[ $rc -eq 0 && "$(api /api/default/config | jq -r '.cipher_keys_enabled // "absent"')" == absent ]]; then
  ok "cipher-key list answers: this release has no O2_CIPHER_KEYS_ENABLED switch (no cipher_keys_enabled in /config), so there is no FeatureDisabled to show"
else
  bad "cipher-key list on the shared container: rc=${rc} $(head -n 2 "${work}/err")"
fi
# Rate limit routes have no switch: the server stores rules whatever O2_RATE_LIMIT_ENABLED says and enforces them only when it is on.
check "ratelimit modules answers with O2_RATE_LIMIT_ENABLED off" "$o2" ratelimit modules

echo "--- org admin: a container of its own with cipher keys on"
org_ct="o2-cli-e2e-org-$$"
org_prev_trap="$(trap -p EXIT)"
trap 'docker rm -f "$org_ct" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT
# O2_RATE_LIMIT_ENABLED=true needs ZO_QUEUE_STORE=nats, which a single container does not have, so it stays off.
docker run -d --name "$org_ct" -p 127.0.0.1:0:5080 -e ZO_ROOT_USER_EMAIL="$user" -e ZO_ROOT_USER_PASSWORD="$pass" \
  -e ZO_SKIP_SSRF_CHECKS=true -e O2_CIPHER_KEYS_ENABLED=true \
  "${O2_ENTERPRISE_IMAGE:-public.ecr.aws/zinclabs/openobserve-enterprise:latest}" >/dev/null
org_port=""
for _ in 1 2 3 4 5; do
  org_port="$(docker port "$org_ct" 5080/tcp 2>/dev/null | head -n1 | sed 's/.*://')" && [[ -n "$org_port" ]] && break
  sleep 1
done
for _ in $(seq 1 120); do
  [[ -n "$org_port" ]] && curl -fsS "http://127.0.0.1:${org_port}/healthz" >/dev/null 2>&1 && break
  sleep 1
done
o2e() { OPENOBSERVE_ENDPOINT="http://127.0.0.1:${org_port}/" "$o2" "$@"; }
eapi() { curl -fsS -u "${user}:${pass}" "http://127.0.0.1:${org_port}$1"; }
if eapi /api/default/config >/dev/null 2>&1; then ok "the cipher-key container is up"; else bad "the cipher-key container did not start: $(docker logs --tail 5 "$org_ct" 2>&1)"; fi

echo "--- org admin: password policy (instance-wide; this container only)"
o2e password-policy get -o json >"${work}/pp-orig.json" 2>"${work}/err" || true
if jq -e '.lockout.threshold' "${work}/pp-orig.json" >/dev/null; then ok "password-policy get"; else bad "password-policy get: $(cat "${work}/err")"; fi
cat >"${work}/pp.json" <<'EOF'
{"rotation_warning_days": 3, "history_count": 2, "apply_to_root": false, "lockout": {"threshold": 1000, "start_secs": 1, "max_secs": 2}}
EOF
fails "password-policy set without --yes" "pass --yes to confirm" o2e password-policy set -f "${work}/pp.json"
if o2e password-policy set -f "${work}/pp.json" --yes -o json >"${work}/out" 2>"${work}/err" && jq -e '.lockout.threshold == 1000 and .history_count == 2 and .apply_to_root == false' "${work}/out" >/dev/null; then
  ok "password-policy set shows the policy read back"
else
  bad "password-policy set: $(head -c 300 "${work}/out") $(tail -n 2 "${work}/err")"
fi
if [[ "$(grep -c "whole OpenObserve instance" "${work}/err")" == 1 ]]; then ok "set warned once that the policy is instance-wide"; else bad "no instance-wide warning: $(cat "${work}/err")"; fi
if jq -e --slurpfile o "${work}/pp-orig.json" '.min_length == $o[0].min_length and .lockout.backoff == $o[0].lockout.backoff' "${work}/out" >/dev/null; then
  ok "fields the file left out kept their values"
else
  bad "set dropped fields: $(cat "${work}/out")"
fi
expect "root can still log in" '.authenticated == true' o2e status
check "password-policy set restores the original" o2e password-policy set -f "${work}/pp-orig.json" --yes
if [[ "$(o2e password-policy get -o json | jq -S .)" == "$(jq -S . "${work}/pp-orig.json")" ]]; then ok "the policy is exactly the original"; else bad "policy not restored"; fi

echo "--- org admin: alert calibration"
o2e alert calibration get -o json >"${work}/cal-orig.json" 2>"${work}/err" || true
if jq -e '.frequency_minutes' "${work}/cal-orig.json" >/dev/null; then ok "alert calibration get"; else bad "alert calibration get: $(cat "${work}/err")"; fi
fails "alert calibration set without --yes" "pass --yes to confirm" o2e alert calibration set --frequency-minutes 720
fails "alert calibration set out of range" "must be 60 to 43200" o2e alert calibration set --frequency-minutes 5 --yes
check "alert calibration set" o2e alert calibration set --frequency-minutes 720 --window-minutes 1440 --yes
expect "the config took both values" '.frequency_minutes == 720 and .window_minutes == 1440' o2e alert calibration get
check "alert calibration restore" o2e alert calibration set --enabled="$(jq -r .enabled "${work}/cal-orig.json")" \
  --frequency-minutes "$(jq -r .frequency_minutes "${work}/cal-orig.json")" --window-minutes "$(jq -r .window_minutes "${work}/cal-orig.json")" --yes
if [[ "$(o2e alert calibration get -o json | jq -S .)" == "$(jq -S . "${work}/cal-orig.json")" ]]; then ok "calibration is as before"; else bad "calibration not restored"; fi

echo "--- org admin: cipher keys (material from files and stdin, never shown)"
head -c 64 /dev/urandom | base64 | tr -d '\n' >"${work}/ck1.b64"
head -c 64 /dev/urandom | base64 | tr -d '\n' >"${work}/ck2.b64"
chmod 600 "${work}/ck1.b64" "${work}/ck2.b64"
ck="ent_org_key_${RANDOM}"
: >"${work}/ck-all"
ckrun() { local rc=0; "$@" >"${work}/out" 2>"${work}/err" || rc=$?; cat "${work}/out" "${work}/err" >>"${work}/ck-all"; return $rc; }
if ! ckrun o2e cipher-key create "$ck" --key-file "${work}/ck1.b64" && grep -q "pass --yes to confirm" "${work}/err"; then ok "cipher-key create without --yes"; else bad "create without --yes"; fi
if ckrun o2e cipher-key create "$ck" --key-file "${work}/ck1.b64" --yes; then ok "cipher-key create --key-file"; else bad "create: $(cat "${work}/err")"; fi
if ckrun o2e cipher-key get "$ck" -o json && jq -e '.key.store.local == "[redacted]" and .key.mechanism.simple_algorithm == "aes-256-siv"' "${work}/out" >/dev/null; then
  ok "cipher-key get redacts the material"
else
  bad "get: $(cat "${work}/out")"
fi
if ckrun o2e cipher-key list && grep -q "^${ck} " "${work}/out"; then ok "cipher-key list"; else bad "list: $(cat "${work}/out")"; fi
ckrun o2e cipher-key list -o yaml || true
if ckrun o2e cipher-key update "$ck" --key-stdin --yes <"${work}/ck2.b64"; then ok "cipher-key update --key-stdin"; else bad "update: $(cat "${work}/err")"; fi
printf 'not-a-key' >"${work}/ck-bad"
if ! ckrun o2e cipher-key update "$ck" --key-file "${work}/ck-bad" --yes && grep -q "could not encrypt" "${work}/err"; then ok "bad material is refused"; else bad "bad material: $(cat "${work}/err")"; fi
if ckrun o2e cipher-key delete "$ck" --yes; then ok "cipher-key delete"; else bad "delete: $(cat "${work}/err")"; fi
if ! ckrun o2e cipher-key get "$ck" && grep -q "not found" "${work}/err"; then ok "the key is gone"; else bad "key left: $(cat "${work}/out")"; fi
leaks=0
for f in "${work}/ck1.b64" "${work}/ck2.b64"; do
  grep -qF -f "$f" "${work}/ck-all" && leaks=$((leaks + 1))
  grep -qF "$(cut -c1-9 "$f")" "${work}/ck-all" && leaks=$((leaks + 1))
done
if [[ $leaks -eq 0 ]]; then ok "no output held the key material or its first characters"; else bad "${leaks} outputs held key material"; fi

echo "--- org admin: fleet (configurations, fleets, enrollment tokens, settings)"
cfg="ent-org-cfg-${RANDOM}"
cat >"${work}/collector.yaml" <<'EOF'
receivers:
  otlp:
    protocols:
      grpc: {}
exporters:
  debug: {}
service:
  pipelines:
    logs:
      receivers: [otlp]
      exporters: [debug]
EOF
sed -e 's/logs:/traces:/' "${work}/collector.yaml" >"${work}/collector2.yaml"
printf 'receivers: [unclosed\n' >"${work}/collector-bad.yaml"
check "fleet config validate of good yaml" o2e fleet config validate -f "${work}/collector.yaml"
rc=0; o2e fleet config validate -f "${work}/collector-bad.yaml" >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 1 ]] && grep -q "^error: " "${work}/out"; then ok "validate of bad yaml exits 1 and prints the error"; else bad "validate bad: rc=${rc} $(cat "${work}/out" "${work}/err")"; fi
fails "validate is a POST, refused under --read-only" "read-only: refusing POST" o2e fleet config validate -f "${work}/collector.yaml" --read-only
fails "fleet config create of bad yaml saves nothing" "refuses this configuration" o2e fleet config create "$cfg" -f "${work}/collector-bad.yaml" --yes
check "fleet config create" o2e fleet config create "$cfg" -f "${work}/collector.yaml" --description "o2 e2e" --yes
check "fleet config publish v1" o2e fleet config publish "$cfg" -f "${work}/collector.yaml" --message v1 --yes
check "fleet config publish v2" o2e fleet config publish "$cfg" -f "${work}/collector2.yaml" --message v2 --yes
expect "fleet config versions lists both" '[.[].version] == [2, 1] or [.[].version] == [1, 2]' o2e fleet config versions "$cfg"
if o2e fleet config get "$cfg" --yaml | grep -q "traces:"; then ok "config get --yaml prints the latest version"; else bad "config get --yaml"; fi
expect "fleet config list" "[.[] | select(.id == \"${cfg}\" and .latest_version == 2)] | length == 1" o2e fleet config list
fleet="ent_org_fleet_${RANDOM}"
check "fleet create running version 1" o2e fleet create "$fleet" --config-id "$cfg" --config-version 1 --yes
expect "the fleet runs version 1" ".state.desired.config == \"${cfg}\" and .state.desired.version == 1" o2e fleet get "$fleet"
printf '{"heartbeat_interval_secs": 45}\n' >"${work}/overrides.json"
check "fleet update: overrides and latest version" o2e fleet update "$fleet" --settings-file "${work}/overrides.json" --config-id "$cfg" --yes
expect "the fleet has the override and runs version 2" '.settings.heartbeat_interval_secs == 45 and .state.desired.version == 2' o2e fleet get "$fleet"
check "fleet update --name" o2e fleet update "$fleet" --name "${fleet}_2" --yes
expect "the fleet is renamed" ".name == \"${fleet}_2\"" o2e fleet get "${fleet}_2"
fleet="${fleet}_2"
tok="ent_org_tok_${RANDOM}"
fails "fleet token create without --yes" "pass --yes to confirm" o2e fleet token create "$tok" --fleet "$fleet" --token-file "${work}/fleet.token"
check "fleet token create --token-file" o2e fleet token create "$tok" --fleet "$fleet" --token-file "${work}/fleet.token" --yes
if [[ -s "${work}/fleet.token" && -n "$(find "${work}/fleet.token" -perm 600)" ]]; then ok "the token file is non-empty with mode 0600"; else bad "token file"; fi
if ! grep -qF -f "${work}/fleet.token" "${work}/out" "${work}/err"; then ok "create did not print the token"; else bad "create printed the token"; fi
o2e fleet token list -o json >"${work}/out" 2>"${work}/err" || true
tok_id="$(jq -r --arg n "$tok" '.[] | select(.name == $n) | .id' "${work}/out")"
if [[ -n "$tok_id" ]] && ! grep -qF -f "${work}/fleet.token" "${work}/out" && ! jq -e '.[] | has("token")' "${work}/out" >/dev/null; then
  ok "token list names it without its value"
else
  bad "token list: $(jq -c 'map(del(.token))' "${work}/out")"
fi
o2e fleet token list --fleet "$fleet" >"${work}/out" 2>&1 || true
if grep -q "$tok" "${work}/out" && ! grep -qF -f "${work}/fleet.token" "${work}/out"; then ok "token list --fleet (table) hides the value"; else bad "token list table"; fi
fails "fleet delete with a live token is refused" "unrevoked tokens" o2e fleet delete "$fleet" --yes
check "fleet token revoke" o2e fleet token revoke "$tok_id" --yes
if ! grep -qF -f "${work}/fleet.token" "${work}/out" "${work}/err"; then ok "revoke did not print the token"; else bad "revoke printed the token"; fi
expect "the token is listed as revoked" "[.[] | select(.id == \"${tok_id}\" and .revoked == true)] | length == 1" o2e fleet token list
rm -f "${work}/fleet.token"
o2e fleet settings get -o json >"${work}/fs-orig.json" 2>"${work}/err" || true
if jq -e '.fleet_defaults' "${work}/fs-orig.json" >/dev/null; then ok "fleet settings get"; else bad "fleet settings get: $(cat "${work}/err")"; fi
printf '{"fleet_defaults": {"heartbeat_interval_secs": 50}, "restricted_components": ["kafka"]}\n' >"${work}/fs.json"
check "fleet settings set" o2e fleet settings set -f "${work}/fs.json" --yes
expect "fleet settings took the change and kept the rest" "$(printf '.fleet_defaults.heartbeat_interval_secs == 50 and .restricted_components == ["kafka"] and .fleet_defaults.offline_heartbeats == %s' "$(jq '.fleet_defaults.offline_heartbeats' "${work}/fs-orig.json")")" o2e fleet settings get

echo "--- org admin: credentials in collector YAML are withheld from get and export, and kept on apply"
sec_cfg="ent-org-sec-${RANDOM}"
sec_val="$(head -c 24 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 24)"
cat >"${work}/sec.yaml" <<EOF
receivers:
  otlp:
    protocols:
      grpc: {}
exporters:
  otlphttp:
    endpoint: https://example.com/a
    headers:
      Authorization: Bearer ${sec_val}
      X-Scope-Key: \${env:SCOPE_KEY}
  datadog:
    api:
      key: dd${sec_val}
      site: datadoghq.com
processors:
  attributes:
    actions:
      - key: http.method
        action: delete
service:
  pipelines:
    logs:
      receivers: [otlp]
      processors: [attributes]
      exporters: [otlphttp, datadog]
EOF
: >"${work}/sec-all"
secrun() { local rc=0; "$@" >"${work}/out" 2>"${work}/err" || rc=$?; cat "${work}/out" "${work}/err" >>"${work}/sec-all"; return $rc; }
if secrun o2e fleet config create "$sec_cfg" -f "${work}/sec.yaml" --yes && secrun o2e fleet config publish "$sec_cfg" -f "${work}/sec.yaml" --message v1 --yes; then
  ok "fleet config with a credential created and published"
else
  bad "credential config: $(cat "${work}/err")"
fi
secrun o2e fleet config get "$sec_cfg" --yaml || true
cp "${work}/out" "${work}/sec-redacted.yaml"
if grep -q "Authorization: REDACTED_BY_O2_EXPORT # credential not exported" "${work}/out" && grep -qF 'X-Scope-Key: ${env:SCOPE_KEY}' "${work}/out"; then
  ok "config get --yaml withholds the header and keeps the env reference"
else
  bad "config get --yaml: $(grep -i -e authorization -e scope "${work}/out")"
fi
if grep -q "key: REDACTED_BY_O2_EXPORT # credential not exported" "${work}/out" && grep -q "site: datadoghq.com" "${work}/out" && grep -q -- "- key: http.method" "${work}/out"; then
  ok "config get --yaml withholds the Datadog api.key and keeps a processor's key"
else
  bad "api.key: $(grep -e 'key:' -e site "${work}/out")"
fi
if o2e fleet config get "$sec_cfg" --yaml --show-secrets | grep -qF "Bearer ${sec_val}"; then ok "--show-secrets prints the stored credential"; else bad "--show-secrets"; fi
fails "publish of YAML with the placeholder is refused" "still holds REDACTED_BY_O2_EXPORT" o2e fleet config publish "$sec_cfg" -f "${work}/sec-redacted.yaml" --yes
secrun o2e export --kind fleet-config --name-prefix "$sec_cfg" --dir "${work}/sec-crds" || true
sec_crd="${work}/sec-crds/fleet-configs/${sec_cfg}.yaml"
if grep -q "REDACTED_BY_O2_EXPORT" "$sec_crd" && ! grep -qF "$sec_val" "$sec_crd"; then ok "the export withholds the credential"; else bad "export: $(grep -i authorization "$sec_crd")"; fi
check "diff of the redacted export: exit 0" o2e diff -f "$sec_crd" --crd
sed -e 's#https://example.com/a#https://example.com/b#' "$sec_crd" >"${work}/sec-edit.yaml"
if secrun o2e apply -f "${work}/sec-edit.yaml" --crd --yes && grep -q "^updated fleet-config/${sec_cfg}" "${work}/out"; then ok "apply of an edited export publishes"; else bad "apply: $(cat "${work}/out" "${work}/err")"; fi
if o2e fleet config get "$sec_cfg" --yaml --show-secrets | grep -qF "Bearer ${sec_val}" && o2e fleet config get "$sec_cfg" --yaml --show-secrets | grep -qF "key: dd${sec_val}" &&
  o2e fleet config get "$sec_cfg" --yaml | grep -q "example.com/b"; then
  ok "the new version kept the server's credential and took the edit"
else
  bad "the credential was not kept"
fi
check "diff after apply: exit 0" o2e diff -f "${work}/sec-edit.yaml" --crd
cat "${work}/out" "${work}/err" >>"${work}/sec-all"
check "fleet config delete (credential config)" o2e fleet config delete "$sec_cfg" --yes
if ! grep -qF "$sec_val" "${work}/sec-all"; then ok "no output but --show-secrets held the credential"; else bad "the credential was printed"; fi

echo "--- org admin: on-call routing to a team with root as the only member"
team="ent_org_team_${RANDOM}"
check "oncall team create" o2e oncall team create "$team" --member "$user"
fails "oncall routing set without --yes" "pass --yes to confirm" o2e oncall routing set --team "$team"
check "oncall routing set --team" o2e oncall routing set --team "$team" --yes
expect "routing names the team" ".default_team_name == \"${team}\"" o2e oncall routing get

echo "--- org admin: rate limit rules (stored; not enforced with O2_RATE_LIMIT_ENABLED off)"
check "ratelimit modules" o2e ratelimit modules
expect "ratelimit list has Alerts" '.Alerts | type == "object"' o2e ratelimit list
orig_rl="$(o2e ratelimit list -o json | jq '.Alerts.list')"
printf '{"Alerts": {"list": 4321}}\n' >"${work}/rl.json"
fails "ratelimit update without --yes" "pass --yes to confirm" o2e ratelimit update -f "${work}/rl.json"
check "ratelimit update one rule" o2e ratelimit update -f "${work}/rl.json" --yes
expect "the rule changed" '.Alerts.list == 4321' o2e ratelimit list
printf '{"Alerts": {"list": %s}}\n' "$orig_rl" >"${work}/rl-orig.json"
check "ratelimit update restores it" o2e ratelimit update -f "${work}/rl-orig.json" --yes
expect "the rule is as before" ".Alerts.list == ${orig_rl}" o2e ratelimit list
check "ratelimit roles" o2e ratelimit roles --role admin

echo "--- org admin: export, apply and diff of every org kind"
kinds="org-settings,alert-calibration-config,oncall-team,oncall-routing-config,fleet-settings,fleet-config,fleet"
check "export --kind (every org kind)" o2e export --kind "$kinds" --dir "${work}/orgk"
n_docs="$(find "${work}/orgk" -name '*.yaml' | wc -l | tr -d ' ')"
for d in org-settings alert-calibration-configs oncall-routing-configs fleet-settings fleet-configs fleets; do
  if [[ -n "$(ls "${work}/orgk/${d}" 2>/dev/null)" ]]; then ok "export wrote ${d}"; else bad "export wrote no ${d}"; fi
done
if grep -q "defaultTeamRef: " "${work}/orgk/oncall-routing-configs/"*.yaml && grep -q "fleetConfigRef: ${cfg}" "${work}/orgk/fleets/"*.yaml; then
  ok "routing and fleet refer to the exported team and configuration"
else
  bad "references: $(cat "${work}/orgk/oncall-routing-configs/"*.yaml "${work}/orgk/fleets/"*.yaml | grep -i ref)"
fi
check "diff of the whole export (${n_docs} objects): exit 0" o2e diff -f "${work}/orgk" --crd
check "apply of the unchanged export needs no --yes" o2e apply -f "${work}/orgk" --crd
if ! grep -qv "^unchanged " "${work}/out"; then ok "apply left every object unchanged"; else bad "apply: $(grep -v '^unchanged ' "${work}/out")"; fi
cal_file="$(ls "${work}/orgk/alert-calibration-configs/"*.yaml)"
sed -e 's/managementPolicy: Observe.*/managementPolicy: Enforce/' -e 's/frequencyMinutes: .*/frequencyMinutes: 360/' "$cal_file" >"${work}/cal-enforce.yaml"
fails "apply of a changed org kind without --yes" "changes the whole organization; pass --yes" o2e apply -f "${work}/cal-enforce.yaml" --crd
check "apply --yes of an Enforce edit" o2e apply -f "${work}/cal-enforce.yaml" --crd --yes
expect "apply wrote the calibration" '.frequency_minutes == 360' o2e alert calibration get
sed -e 's/managementPolicy: Observe.*/managementPolicy: Enforce/' "$cal_file" >"${work}/cal-restore.yaml"
check "apply --yes of the export, in Enforce mode, restores it" o2e apply -f "${work}/cal-restore.yaml" --crd --yes
check "diff of the whole export after the round trip: exit 0" o2e diff -f "${work}/orgk" --crd
fc_file="$(ls "${work}/orgk/fleet-configs/"*.yaml)"
sed -e 's/exporters: \[debug\]/exporters: [debug] # a comment only/' "$fc_file" >"${work}/fc-comment.yaml"
check "apply of a comment-only YAML edit" o2e apply -f "${work}/fc-comment.yaml" --crd --yes
if grep -q "^unchanged fleet-config/${cfg}" "${work}/out"; then ok "YAML is compared by content, so a comment publishes nothing"; else bad "comment edit: $(cat "${work}/out")"; fi
sed -e 's/debug: {}/debug: {verbosity: basic}/' "$fc_file" >"${work}/fc-v3.yaml"
check "apply --yes of an edited FleetConfig publishes a version" o2e apply -f "${work}/fc-v3.yaml" --crd --yes
expect "the configuration has version 3" '.latest_version == 3' o2e fleet config get "$cfg"

echo "--- org admin: cleanup"
check "oncall routing set --clear" o2e oncall routing set --clear --yes
expect "routing has no team" '.default_team_id == null' o2e oncall routing get
check "oncall team delete" o2e oncall team delete "$team"
check "fleet delete" o2e fleet delete "$fleet" --yes
check "fleet config delete" o2e fleet config delete "$cfg" --yes
check "fleet settings restore" o2e fleet settings set -f "${work}/fs-orig.json" --yes
if [[ "$(o2e fleet settings get -o json | jq -S .)" == "$(jq -S . "${work}/fs-orig.json")" ]]; then ok "fleet settings are as before"; else bad "fleet settings not restored"; fi
docker rm -f "$org_ct" >/dev/null 2>&1 || true
eval "${org_prev_trap:-trap - EXIT}"
