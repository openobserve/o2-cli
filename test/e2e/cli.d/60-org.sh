# Organization and platform admin commands on the open source server: rename and org settings work, the Enterprise groups refuse.
# Sourced by cli.sh (see README.md). The second organization stays until the container goes: the API has no organization delete.

echo "--- org admin: rename a second organization and back"
org2="cli_org_${RANDOM}"
check "organization create ${org2}" "$o2" organization create "$org2"
org2_id="$(api /api/organizations | jq -r --arg n "$org2" '[.data[] | select(.name == $n) | .identifier] | first // empty')"
if [[ -n "$org2_id" ]]; then ok "the new organization has an identifier"; else bad "organization ${org2} not listed"; fi
fails "organization rename without --yes" "pass --yes to confirm" "$o2" organization rename "${org2}_renamed" --org "$org2_id"
fails "organization rename under --read-only" "read-only: refusing PUT" "$o2" organization rename "${org2}_renamed" --org "$org2_id" --yes --read-only
check "organization rename --yes" "$o2" organization rename "${org2}_renamed" --org "$org2_id" --yes
if [[ "$(api /api/organizations | jq -r --arg i "$org2_id" '.data[] | select(.identifier == $i) | .name')" == "${org2}_renamed" ]]; then
  ok "the organization has the new name and the same identifier"
else
  bad "rename: $(api /api/organizations | jq -c --arg i "$org2_id" '.data[] | select(.identifier == $i)')"
fi
check "organization rename back" "$o2" organization rename "$org2" --org "$org2_id" --yes
if [[ "$(api /api/organizations | jq -r --arg i "$org2_id" '.data[] | select(.identifier == $i) | .name')" == "$org2" ]]; then ok "the old name is back"; else bad "rename back"; fi

echo "--- org admin: org settings get, set one key, restore"
api /api/default/settings >"${work}/settings-before.json"
orig_scrape="$(jq -r '.data.scrape_interval' "${work}/settings-before.json")"
expect "org-settings get" ".scrape_interval == ${orig_scrape}" "$o2" org-settings get
fails "org-settings set without --yes" "pass --yes to confirm" "$o2" org-settings set --set scrape_interval=$((orig_scrape + 15))
fails "org-settings set of a read-only setting" "read-only" "$o2" org-settings set --set streaming_aggregation_enabled=false --yes
check "org-settings set scrape_interval" "$o2" org-settings set --set scrape_interval=$((orig_scrape + 15)) --yes
api /api/default/settings >"${work}/settings-after.json"
if [[ "$(jq '.data.scrape_interval' "${work}/settings-after.json")" == "$((orig_scrape + 15))" ]] &&
  [[ "$(jq -S '.data | del(.scrape_interval)' "${work}/settings-before.json")" == "$(jq -S '.data | del(.scrape_interval)' "${work}/settings-after.json")" ]]; then
  ok "only scrape_interval changed"
else
  bad "org-settings set: $(diff <(jq -S .data "${work}/settings-before.json") <(jq -S .data "${work}/settings-after.json") | head -5)"
fi
check "org-settings set restores it" "$o2" org-settings set --set "scrapeInterval=${orig_scrape}" --yes
if [[ "$(api /api/default/settings | jq -S .data)" == "$(jq -S .data "${work}/settings-before.json")" ]]; then ok "the settings are as before"; else bad "settings not restored"; fi

echo "--- org admin: OrgSettings export, apply --yes and diff"
check "export --kind org-settings" "$o2" export --kind org-settings --dir "${work}/org-crds"
os_file="${work}/org-crds/org-settings/org-settings-default.yaml"
if grep -q "managementPolicy: Observe # " "$os_file"; then ok "the export is in Observe mode, with a note"; else bad "export: $(cat "$os_file")"; fi
check "diff of the export: exit 0" "$o2" diff -f "$os_file" --crd
check "apply --yes of the unchanged export" "$o2" apply -f "$os_file" --crd --yes
if grep -q "^unchanged org-settings/default" "${work}/out"; then ok "apply left it unchanged"; else bad "apply: $(cat "${work}/out")"; fi
sed -e "s/scrapeInterval: ${orig_scrape}\$/scrapeInterval: $((orig_scrape + 5))/" "$os_file" >"${work}/os-observe.yaml"
fails "apply of a changed export without --yes" "changes the whole organization; pass --yes" "$o2" apply -f "${work}/os-observe.yaml" --crd
rc=0; "$o2" apply -f "${work}/os-observe.yaml" --crd --yes >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -ne 0 ]] && grep -q "managementPolicy is Observe" "${work}/err"; then ok "apply of a changed Observe export writes nothing"; else bad "observe apply: rc=${rc} $(cat "${work}/err")"; fi
sed -e 's/managementPolicy: Observe.*/managementPolicy: Enforce/' "${work}/os-observe.yaml" >"${work}/os-enforce.yaml"
check "apply --yes of an Enforce edit" "$o2" apply -f "${work}/os-enforce.yaml" --crd --yes
if [[ "$(api /api/default/settings | jq .data.scrape_interval)" == "$((orig_scrape + 5))" ]]; then ok "apply wrote scrapeInterval"; else bad "apply did not write"; fi
check "diff after apply: exit 0" "$o2" diff -f "${work}/os-enforce.yaml" --crd
check "org-settings set restores scrape_interval" "$o2" org-settings set --set "scrape_interval=${orig_scrape}" --yes
if [[ "$(api /api/default/settings | jq -S .data)" == "$(jq -S .data "${work}/settings-before.json")" ]]; then ok "the settings are as before"; else bad "settings not restored after apply"; fi

echo "--- org admin: every Enterprise group refuses on open source"
printf '{"min_length": 12}\n' >"${work}/pp.json"
printf '{"Alerts": {"list": 100}}\n' >"${work}/rl.json"
printf 'receivers: {}\n' >"${work}/collector.yaml"
head -c 64 /dev/urandom | base64 | tr -d '\n' >"${work}/ck.b64"
for args in "password-policy get" "alert calibration get" "oncall routing get" "cipher-key list" "fleet list" "fleet settings get" \
  "fleet config list" "fleet token list" "ratelimit modules" "ratelimit list"; do
  # shellcheck disable=SC2086
  fails "${args} on open source" "requires OpenObserve Enterprise" "$o2" $args
done
fails "password-policy set on open source" "requires OpenObserve Enterprise" "$o2" password-policy set -f "${work}/pp.json" --yes
fails "alert calibration set on open source" "requires OpenObserve Enterprise" "$o2" alert calibration set --frequency-minutes 720 --yes
fails "cipher-key create on open source" "requires OpenObserve Enterprise" "$o2" cipher-key create cli_org_key --key-file "${work}/ck.b64" --yes
fails "fleet create on open source" "requires OpenObserve Enterprise" "$o2" fleet create cli_org_fleet --yes
fails "fleet config create on open source" "requires OpenObserve Enterprise" "$o2" fleet config create cli-org-cfg -f "${work}/collector.yaml" --yes
fails "ratelimit update on open source" "requires OpenObserve Enterprise" "$o2" ratelimit update -f "${work}/rl.json" --yes
if ! grep -qF -f "${work}/ck.b64" "${work}/out" "${work}/err"; then ok "the refused cipher key create did not print the key"; else bad "key material printed"; fi
check "export --kind org-settings works on open source" "$o2" export --kind org-settings --dir "${work}/org-crds2"
rc=0; "$o2" export --kind fleet >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -ne 0 ]] && grep -q "requires OpenObserve Enterprise\|are off" "${work}/err"; then ok "export --kind fleet names the edition"; else bad "export fleet on OSS: rc=${rc} $(cat "${work}/err")"; fi
