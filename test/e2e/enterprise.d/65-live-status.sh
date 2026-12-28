# Live state columns of alert and stream list, and query validation in apply and diff, against the live server.
# Sourced by enterprise.sh (see README.md). run.sh sets ZO_MAX_FILE_RETENTION_TIME and ZO_CALCULATE_STATS_INTERVAL to 10, so
# a stream's statistics reach the stream list in about 90 s (the stats cache reloads every 60 s at the least).

echo "--- live status: STATE, LAST_DATA and query validation"
ls_p="ent_live_${RANDOM}"
ls_stream="${ls_p}_logs"
ls_url="http://127.0.0.1:${port}"

if curl -fsS -u "${user}:${pass}" -H 'Content-Type: application/json' -X POST "${ls_url}/api/default/${ls_stream}/_json" \
  -d '[{"level":"error","message":"x"},{"level":"info","message":"y"}]' >/dev/null; then
  ok "live status: ingested into ${ls_stream}"
else
  bad "live status: ingest into ${ls_stream}"
fi
printf '{"name": "%s_tpl", "type": "http", "title": "", "body": "{}"}\n' "$ls_p" >"${work}/ls-tpl.json"
printf '{"name": "%s_dst", "type": "http", "url": "https://example.com/hook", "method": "post", "template": "%s_tpl"}\n' "$ls_p" "$ls_p" >"${work}/ls-dst.json"
check "live status: template create" "$o2" template create -f "${work}/ls-tpl.json"
check "live status: destination create" "$o2" destination create -f "${work}/ls-dst.json"

# ls_alert NAME SQL: a disabled Alert over the hook's stream that never fires
ls_alert() {
  cat <<EOF
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: ${1//_/-}
spec:
  configRef:
    name: unused
  name: $1
  streamName: ${ls_stream}
  streamType: logs
  enabled: false
  queryCondition:
    type: sql
    sql: $2
  triggerCondition:
    period: 60
    operator: ">="
    threshold: 1000000000
    frequency: 60
    frequencyType: minutes
    silence: 60
  destinations:
    - ${ls_p}_dst
EOF
}

ls_alert "${ls_p}_bad" "SELECT no_such_column_xyz FROM \"${ls_stream}\"" >"${work}/ls-bad.yaml"
ls_rc=0
"$o2" apply -f "${work}/ls-bad.yaml" --crd >"${work}/out" 2>"${work}/err" || ls_rc=$?
if [[ $ls_rc -eq 1 ]] && grep -q "spec.queryCondition.sql: " "${work}/err" && grep -q "nothing was written" "${work}/err"; then
  ok "live status: apply refuses an alert whose SQL names an unknown column"
else
  bad "live status: apply of the bad alert: rc=${ls_rc} $(head -n 3 "${work}/err")"
fi
ls_rc=0
"$o2" diff -f "${work}/ls-bad.yaml" --crd >"${work}/out" 2>"${work}/err" || ls_rc=$?
[[ $ls_rc -eq 2 ]] && grep -q "spec.queryCondition.sql: " "${work}/err" && ok "live status: diff exits 2 on the invalid query" ||
  bad "live status: diff of the bad alert: rc=${ls_rc} $(head -n 3 "${work}/err")"

ls_alert "${ls_p}_ok" "SELECT count(*) AS n FROM \"${ls_stream}\"" >"${work}/ls-ok.yaml"
check "live status: apply of a valid alert" "$o2" apply -f "${work}/ls-ok.yaml" --crd
# Checked once the valid alert exists, so a failed or empty list fails instead of passing for a missing alert.
if "$o2" alert list -o json >"${work}/out" 2>"${work}/err" &&
  jq -e --arg ok "${ls_p}_ok" --arg bad "${ls_p}_bad" '[.[].name] | index($ok) != null and index($bad) == null' "${work}/out" >/dev/null; then
  ok "live status: the refused alert was not created"
else
  bad "live status: the refused alert exists, or alert list failed: $(head -c 300 "${work}/out") $(tail -n 2 "${work}/err")"
fi
if "$o2" alert list >"${work}/out" 2>"${work}/err" && head -n 1 "${work}/out" | grep -q "STATE" && head -n 1 "${work}/out" | grep -q "LAST_TRIGGERED"; then
  ok "live status: alert list shows STATE and LAST_TRIGGERED"
else
  bad "live status: alert list header: $(head -n 1 "${work}/out") $(tail -n 2 "${work}/err")"
fi
expect "live status: a disabled alert's state is disabled" ".[] | select(.name == \"${ls_p}_ok\") | .state == \"disabled\"" "$o2" alert get "${ls_p}_ok"

ls_seen=""
for _ in $(seq 1 48); do
  if "$o2" stream list --type logs --name-prefix "$ls_stream" -o json 2>/dev/null | jq -e '.[0].last_data | type == "string"' >/dev/null; then
    ls_seen=1
    break
  fi
  sleep 5
done
if [[ -n "$ls_seen" ]] && "$o2" stream list --type logs --name-prefix "$ls_stream" >"${work}/out" 2>"${work}/err" &&
  head -n 1 "${work}/out" | grep -q "LAST_DATA" && ! tail -n 1 "${work}/out" | grep -q -- '-$'; then
  ok "live status: stream list shows LAST_DATA after ingest"
else
  bad "live status: stream list LAST_DATA: $(cat "${work}/out") $(tail -n 2 "${work}/err")"
fi

check "live status: alert cleanup" "$o2" delete alert "${ls_p}_ok"
check "live status: destination cleanup" "$o2" delete destination "${ls_p}_dst"
check "live status: template cleanup" "$o2" delete template "${ls_p}_tpl"
check "live status: stream cleanup" "$o2" stream delete "$ls_stream" --yes
