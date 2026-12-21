#!/usr/bin/env bash
# Runs the o2 CLI against a shared OpenObserve Enterprise or Cloud organization without touching anything it did not create.
# Environment: O2_E2E_ENDPOINT, O2_E2E_ORG, O2_E2E_USERNAME, O2_E2E_PASSWORD (required);
#   O2_E2E_ALLOW_OSS=1 also accepts an open-source server (to try the harness locally).
# Safety, enforced below: every object is named with a per-run prefix and created disabled, a preflight
# aborts on a prefix collision or a listing that fails, teardown deletes only prefixed objects of the types the
# preflight listed and only once it has passed, and the non-prefixed objects must be identical before and after the run.
set -euo pipefail
set +x

for v in O2_E2E_ENDPOINT O2_E2E_ORG O2_E2E_USERNAME O2_E2E_PASSWORD; do
  [[ -n "${!v:-}" ]] || { echo "remote.sh: $v is required" >&2; exit 2; }
done
for tool in curl jq go perl; do
  command -v "$tool" >/dev/null || { echo "remote.sh: $tool is required" >&2; exit 2; }
done

# Everything printed passes through this filter, so a credential or private host never reaches a log.
if [[ -z "${O2_E2E_INNER:-}" ]]; then
  export O2_E2E_HOST="${O2_E2E_ENDPOINT#*://}"
  O2_E2E_HOST="${O2_E2E_HOST%%/*}"
  set +e
  O2_E2E_INNER=1 "$0" "$@" 2>&1 | perl -pe '
    BEGIN {
      $| = 1;
      @s = grep { length } @ENV{qw(O2_E2E_PASSWORD O2_E2E_USERNAME O2_E2E_ENDPOINT O2_E2E_HOST)};
      push @s, $ENV{O2_E2E_ORG} if length($ENV{O2_E2E_ORG}) >= 12;
      @s = sort { length($b) <=> length($a) } @s;
    }
    for my $x (@s) { s/\Q$x\E/<redacted>/g }'
  exit "${PIPESTATUS[0]}"
fi

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "${here}/../.." && pwd)"
fixtures="${here}/remote"
org="$O2_E2E_ORG"
base="${O2_E2E_ENDPOINT%/}"
work="$(mktemp -d)"

P="o2e2e_$(date -u +%Y%m%d%H%M%S)_$(printf '%04x' $((RANDOM % 65536)))"
[[ "$P" =~ ^o2e2e_[0-9]{14}_[a-z0-9]{4}$ ]] || { echo "bad prefix '$P'" >&2; exit 2; }
echo "run prefix: ${P}"

passed=0 failed=0
ok() { echo "ok      $1"; passed=$((passed + 1)); }
bad() { echo "FAIL    $1"; failed=$((failed + 1)); }

# --- HTTP helpers: credentials go to curl on stdin, never on the command line.
curl_cfg() {
  local u="${O2_E2E_USERNAME//\\/\\\\}" p="${O2_E2E_PASSWORD//\\/\\\\}"
  u="${u//\"/\\\"}"; p="${p//\"/\\\"}"
  printf 'user = "%s:%s"\n' "$u" "$p"
}
# api METHOD PATH [BODYFILE]: prints the body; returns 1 unless HTTP 2xx or 3xx (status in $api_status, 000 when no reply). Retries 429 every 2s.
# The status is also written to ${work}/api.status, since api inside $(...) cannot set the caller's $api_status.
api_status=0
api() {
  local method="$1" path="$2" body="${3:-}" out="${work}/api.out" tries=0
  local args=(-sS -X "$method" -o "$out" -w '%{http_code}' -K - "${base}${path}")
  [[ -n "$body" ]] && args+=(-H 'Content-Type: application/json' --data-binary "@${body}")
  local rc
  while :; do
    rc=0
    # A failed attempt may not write the file, which must then not hand on an earlier request's body.
    rm -f "$out"
    api_status="$(curl_cfg | curl "${args[@]}")" || rc=$?
    # Cloud keeps a per-endpoint limit for minutes, so back off instead of retrying at a fixed pace.
    if [[ "$api_status" == 429 && $tries -lt 6 ]]; then
      local wait=$(( 2 ** (tries + 1) )); (( wait > 30 )) && wait=30
      tries=$((tries + 1)); echo "        (HTTP 429 on ${method} ${path%%\?*}, retrying in ${wait}s)" >&2; sleep "$wait"; continue
    fi
    # A read cut off by the network (connection reset, empty reply) is safe to repeat; a write is not.
    if [[ $rc -ne 0 && "$method" == GET && $tries -lt 3 ]]; then
      tries=$((tries + 1)); echo "        (curl error ${rc} on GET ${path%%\?*}, retrying in 2s)" >&2; sleep 2; continue
    fi
    break
  done
  if [[ $rc -ne 0 ]]; then
    api_status=000
  fi
  printf '%s' "$api_status" >"${work}/api.status"
  [[ $rc -eq 0 ]] || return 1
  [[ -f "$out" ]] && cat "$out"
  [[ "$api_status" =~ ^[23][0-9][0-9]$ ]]
}

# --- Prefix guard: the only way the harness deletes anything on the server.
guard() {
  [[ -n "$1" && "$1" == "${P}"* ]] || { echo "SAFETY: refusing to delete '$1', which does not start with ${P}" >&2; return 1; }
}
del() {
  local name="$1" path="$2"
  guard "$name" || return 1
  if api DELETE "$path" >/dev/null; then echo "        swept ${name}"; else echo "        could not delete ${name} (HTTP ${api_status})"; fi
}

# --- Snapshot: one "type<TAB>name" line per object, sorted, for every type the run touches.
# A server without the API (404, or 403 saying it is not supported or blocked) is <unsupported>; any other failure is <HTTP>.
list_names() {
  local type="$1" path="$2" filter="$3"
  local body
  if body="$(api GET "$path")"; then
    jq -r "$filter" <<<"$body" | sed "s/^/${type}\t/"
    return
  fi
  api_status="$(cat "${work}/api.status")"
  if [[ "$api_status" == 404 ]] || { [[ "$api_status" == 403 ]] && grep -qiE 'not supported|endpoint is blocked' <<<"$body"; }; then
    printf '%s\t<unsupported HTTP %s>\n' "$type" "$api_status"
  else
    printf '%s\t<HTTP %s>\n' "$type" "$api_status"
  fi
}
# listed TYPE...: every TYPE was inventoried by the preflight, so a ${P}* object of it can only be the run's
listed() {
  local t
  for t in "$@"; do
    grep -q "^${t}"$'\t''<' "${work}/before.all.tsv" 2>/dev/null && return 1
  done
  [[ -s "${work}/before.all.tsv" ]]
}
snapshot() {
  {
    list_names alert "/api/v2/${org}/alerts" '.list[]?.name'
    list_names folder_alerts "/api/v2/${org}/folders/alerts" '.list[]?.name'
    list_names folder_dashboards "/api/v2/${org}/folders/dashboards" '.list[]?.name'
    list_names folder_reports "/api/v2/${org}/folders/reports" '.list[]?.name'
    local fid
    for fid in $(api GET "/api/v2/${org}/folders/dashboards" | jq -r '.list[]?.folderId'); do
      list_names dashboard "/api/${org}/dashboards?folder=${fid}" '.dashboards[]?.title'
    done
    list_names function "/api/${org}/functions" '.list[]?.name'
    list_names template "/api/${org}/alerts/templates" 'if type == "array" then .[].name else .list[]?.name end'
    list_names destination "/api/${org}/alerts/destinations" 'if type == "array" then .[].name else .list[]?.name end'
    list_names destination_pipeline "/api/${org}/alerts/destinations?module=pipeline" 'if type == "array" then .[].name else .list[]?.name end'
    list_names pipeline "/api/${org}/pipelines" '.list[]?.name'
    list_names saved_view "/api/${org}/savedviews" '.views[]?.view_name'
    list_names report "/api/v2/${org}/reports" '.[]?.name'
    list_names slo "/api/${org}/slos" '.list[]?.name'
    list_names folder_synthetics "/api/v2/${org}/folders/synthetics" '.list[]?.name'
    list_names synthetic "/api/${org}/synthetics?page=0&page_size=1000" '.checks[]?.name'
    # Enterprise kinds count as empty on open source, which has no such routes; incident integrations are never listed.
    if [[ "${has_ent:-}" == 1 ]]; then
      list_names anomaly "/api/${org}/anomaly_detection" '.[]?.name'
      list_names downtime "/api/v2/${org}/downtimes" '.items[]?.name'
      # The server creates the default downtimes folder on first use; it is nobody's to delete.
      list_names folder_downtimes "/api/v2/${org}/folders/downtimes" '.list[]? | select(.folderId != "default") | .name'
      list_names regex_pattern "/api/${org}/re_patterns" '.patterns[]?.name'
      list_names oncall_team "/api/${org}/oncall/teams" '.[]?.name'
      # A rule has no name; its sorted dimension values stand in for one, and this run's rules claim service=<P>_...
      list_names ownership_rule "/api/${org}/oncall/ownership" '.[]? | .dimensions | [.[]] | sort | join(",")'
    fi
    local t
    # file_list and metadata hold the server's per-stream bookkeeping; trace_time_index_<name> is listed under <name> so it counts as that stream's.
    for t in logs metrics traces metadata file_list; do
      list_names "stream_${t}" "/api/${org}/streams?type=${t}&fetchSchema=false" \
        '.list[]?.name | if startswith("trace_time_index_") then ltrimstr("trace_time_index_") + " (trace_time_index)" else . end'
    done
  } | LC_ALL=C sort
}
ours() { awk -F'\t' -v p="$P" 'index($2, p) == 1'; }
# Objects of other o2e2e runs (concurrent jobs on the same org) are reported but left out of the equality check.
others() { awk -F'\t' 'index($2, "o2e2e_") != 1'; }
concurrent() { awk -F'\t' -v p="$P" 'index($2, "o2e2e_") == 1 && index($2, p) != 1'; }
counts() { cut -f1 "$1" | uniq -c | awk '{printf "%s=%s ", $2, $1}'; echo; }

# --- Teardown: CLI deletes first, then a server-side sweep of prefixed objects only, then the snapshot assertion.
teardown() {
  local rc=$?
  set +e
  # Before the preflight passes, a ${P}* object on the server may be someone else's, so nothing is deleted.
  if [[ "${owned:-0}" != 1 ]]; then
    echo "--- teardown skipped: the run stopped before its preflight passed, so it deleted nothing"
    rm -rf "$work"
    echo; echo "FAILED: stopped before the preflight passed (exit ${rc})"; exit 1
  fi
  echo "--- teardown"
  if [[ -x "${o2:-}" ]]; then
    listed alert && "$o2" alert composite delete "${P}_composite" >/dev/null 2>&1
    listed slo && for s in "${P}_slo" "${P}_slo_raw"; do "$o2" slo delete "$s" >/dev/null 2>&1; done
    listed synthetic && "$o2" synthetic delete "${P}_synthetic" >/dev/null 2>&1
    listed pipeline && for p in "${P}_pipe_raw" "${P}_pipe_crd"; do "$o2" delete pipeline "$p" >/dev/null 2>&1; done
    listed alert && for a in "${P}_alert_raw" "${P}_alert_crd" "${P}_prom"; do "$o2" delete alert "$a" >/dev/null 2>&1; done
    listed function && for f in "${P}_fn_raw" "${P}_fn_crd"; do "$o2" delete function "$f" >/dev/null 2>&1; done
    listed destination destination_pipeline && for d in "${P}_dst_raw" "${P}_dst_crd"; do "$o2" delete destination "$d" >/dev/null 2>&1; done
    listed template && for t in "${P}_tpl_raw" "${P}_tpl_crd"; do "$o2" delete template "$t" >/dev/null 2>&1; done
    listed saved_view && for v in "${P}_view_raw" "${P}_view_crd"; do "$o2" saved-view delete "$v" >/dev/null 2>&1; done
    listed report && "$o2" report delete "${P}_report" >/dev/null 2>&1
    listed stream_logs && for s in "${P}_stream_cli" "${P}_stream_crd"; do "$o2" stream delete "$s" --yes >/dev/null 2>&1; done
    if [[ "${has_ent:-}" == 1 ]] && declare -F ent_cli_cleanup >/dev/null; then ent_cli_cleanup; fi
  fi
  sweep
  local after="${work}/after.tsv" leftovers
  for _ in 1 2 3 4 5; do
    snapshot >"$after"
    leftovers="$(ours <"$after")"
    [[ -z "$leftovers" ]] && break
    sleep 5
  done
  if [[ -n "$leftovers" ]]; then
    echo "FAIL    objects of this run are still on the server:"; sed 's/^/          /' <<<"$leftovers"; failed=$((failed + 1))
  else
    ok "teardown left no ${P}* object"
  fi
  if [[ -s "${work}/before.tsv" ]]; then
    others <"$after" >"${work}/after.other.tsv"
    # An organization's first SLO makes the server create its internal stream slo_slices; it is not the run's to delete.
    if [[ -n "${slo_created:-}" ]] && grep -qx $'stream_logs\tslo_slices' "${work}/after.other.tsv" && ! grep -qx $'stream_logs\tslo_slices' "${work}/before.tsv"; then
      echo "DIFF    the server created its internal stream slo_slices for this run's SLO; left in place (o2e2e never deletes what is not named ${P}*)"
      grep -vx $'stream_logs\tslo_slices' "${work}/after.other.tsv" >"${work}/after.other.tmp" && mv "${work}/after.other.tmp" "${work}/after.other.tsv"
    fi
    if [[ -n "$(concurrent <"$after")" ]]; then
      echo "        objects of other o2e2e runs on the server (not touched, not compared):"
      concurrent <"$after" | sed 's/^/          /'
    fi
    echo "        after:  $(counts "${work}/after.other.tsv")"
    if diff -u "${work}/before.tsv" "${work}/after.other.tsv" >"${work}/snapshot.diff"; then
      ok "snapshot of objects outside the run is identical before and after (names and counts per type)"
    else
      echo "FAIL    SNAPSHOT MISMATCH: objects outside this run changed during it (another user, or a bug):"
      grep '^[-+][^-+]' "${work}/snapshot.diff" | head -40 | sed 's/^/          /'
      failed=$((failed + 1))
    fi
  fi
  rm -rf "$work"
  echo
  if [[ $failed -eq 0 && $rc -eq 0 ]]; then
    echo "PASSED: ${passed} checks"; exit 0
  fi
  echo "FAILED: ${failed} of $((passed + failed)) checks (exit ${rc})"; exit 1
}

sweep() {
  local body id name folder t
  listed pipeline && body="$(api GET "/api/${org}/pipelines")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/pipelines/${id}"
  done < <(jq -r '.list[]? | [.pipeline_id, .name] | @tsv' <<<"$body")
  # Composites, then SLOs, go before alerts: the server refuses to delete an alert a composite or an SLO uses.
  listed synthetic && body="$(api GET "/api/${org}/synthetics?page=0&page_size=1000")" && while IFS=$'\t' read -r id name folder; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/synthetics/${id}?folder=${folder}"
  done < <(jq -r '.checks[]? | [.id, .name, .folder_id] | @tsv' <<<"$body")
  listed slo && body="$(api GET "/api/${org}/slos")" && while IFS=$'\t' read -r id name folder; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/slos/${id}?folder=${folder}"
  done < <(jq -r '.list[]? | [.id, .name, .folder_id] | @tsv' <<<"$body")
  listed alert && body="$(api GET "/api/v2/${org}/alerts")" && while IFS=$'\t' read -r _ id name folder; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/v2/${org}/alerts/${id}?folder=${folder}"
  done < <(jq -r '.list[]? | [(if .alert_type == "composite" then 0 else 1 end), .alert_id, .name, .folder_id] | @tsv' <<<"$body" | sort -n)
  listed report && body="$(api GET "/api/v2/${org}/reports")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/v2/${org}/reports/${id}"
  done < <(jq -r '.[]? | [.report_id, .name] | @tsv' <<<"$body")
  listed saved_view && body="$(api GET "/api/${org}/savedviews")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/savedviews/${id}"
  done < <(jq -r '.views[]? | [.view_id, .view_name] | @tsv' <<<"$body")
  listed folder_dashboards dashboard && body="$(api GET "/api/v2/${org}/folders/dashboards")" && for folder in $(jq -r '.list[]?.folderId' <<<"$body"); do
    local dash
    dash="$(api GET "/api/${org}/dashboards?folder=${folder}")" || continue
    while IFS=$'\t' read -r id name; do
      [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/dashboards/${id}?folder=${folder}"
    done < <(jq -r '.dashboards[]? | [.dashboard_id, .title] | @tsv' <<<"$dash")
  done
  listed function && body="$(api GET "/api/${org}/functions")" && for name in $(jq -r '.list[]?.name' <<<"$body"); do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/functions/${name}"
  done
  listed destination destination_pipeline && body="$(api GET "/api/${org}/alerts/destinations")" && for name in $(jq -r 'if type == "array" then .[].name else .list[]?.name end' <<<"$body"); do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/alerts/destinations/${name}"
  done
  listed template && body="$(api GET "/api/${org}/alerts/templates")" && for name in $(jq -r 'if type == "array" then .[].name else .list[]?.name end' <<<"$body"); do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/alerts/templates/${name}"
  done
  sweep_enterprise
  for t in alerts dashboards reports synthetics downtimes; do
    listed "folder_${t}" && body="$(api GET "/api/v2/${org}/folders/${t}")" && while IFS=$'\t' read -r id name; do
      [[ "$name" == "${P}"* ]] && del "$name" "/api/v2/${org}/folders/${t}/${id}"
    done < <(jq -r '.list[]? | [.folderId, .name] | @tsv' <<<"$body")
  done
  for t in logs metrics traces metadata file_list; do
    listed "stream_${t}" && body="$(api GET "/api/${org}/streams?type=${t}&fetchSchema=false")" && for name in $(jq -r '.list[]?.name' <<<"$body"); do
      # The guard checks the traced stream's name for a trace_time_index_ entry, which must start with the run prefix.
      [[ "$name" == "${P}"* || "$name" == "trace_time_index_${P}"* ]] && del "${name#trace_time_index_}" "/api/${org}/streams/${name}?type=${t}"
    done
  done
  return 0
}

# sweep_enterprise deletes this run's Enterprise objects, prefix-guarded; integrations only by the IDs the run recorded.
sweep_enterprise() {
  local body id name status t assoc
  [[ "${has_ent:-}" == 1 ]] || return 0
  # Associations live only on the run's streams; removing them lets the run's patterns be deleted.
  for t in logs metrics traces; do
    listed "stream_${t}" || continue
    body="$(api GET "/api/${org}/streams?type=${t}&fetchSchema=false")" || continue
    while IFS=$'\t' read -r name assoc; do
      guard "$name" || continue
      printf '{"pattern_associations":{"add":[],"remove":%s}}' "$assoc" >"${work}/sweep-assoc.json"
      if api PUT "/api/${org}/streams/${name}/settings?type=${t}" "${work}/sweep-assoc.json" >/dev/null; then echo "        swept the pattern associations of ${name}"; fi
    done < <(jq -r --arg p "$P" '.list[]? | select((.name | startswith($p)) and ((.pattern_associations // []) | length > 0)) | [.name, (.pattern_associations | tojson)] | @tsv' <<<"$body")
  done
  listed regex_pattern && body="$(api GET "/api/${org}/re_patterns")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/re_patterns/${id}"
  done < <(jq -r '.patterns[]? | [.id, .name] | @tsv' <<<"$body")
  # Rules go before teams; a rule of the run claims a value that starts with the prefix.
  listed ownership_rule && body="$(api GET "/api/${org}/oncall/ownership")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/oncall/ownership/${id}"
  done < <(jq -r '.[]? | [.id, (.dimensions | [.[]] | sort | join(","))] | @tsv' <<<"$body")
  listed oncall_team && body="$(api GET "/api/${org}/oncall/teams")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/oncall/teams/${id}"
  done < <(jq -r '.[]? | [.id, .name] | @tsv' <<<"$body")
  listed downtime && body="$(api GET "/api/v2/${org}/downtimes")" && while IFS=$'\t' read -r id name status; do
    [[ "$name" == "${P}"* ]] || continue
    guard "$name" || continue
    if [[ "$status" == active || "$status" == scheduled ]]; then api POST "/api/v2/${org}/downtimes/${id}/cancel" >/dev/null; fi
    del "$name" "/api/v2/${org}/downtimes/${id}"
  done < <(jq -r '.items[]? | [.id, .name, .status] | @tsv' <<<"$body")
  listed anomaly && body="$(api GET "/api/${org}/anomaly_detection")" && while IFS=$'\t' read -r id name; do
    [[ "$name" == "${P}"* ]] && del "$name" "/api/${org}/anomaly_detection/${id}"
  done < <(jq -r '.[]? | [.anomaly_id, .name] | @tsv' <<<"$body")
  if [[ -s "${work}/incident_ids" ]]; then
    while IFS=$'\t' read -r name id; do
      guard "$name" || continue
      api GET "/api/v2/${org}/incidents/integrations/${id}/senders" >/dev/null
      [[ "$api_status" == 404 ]] && continue
      del "$name" "/api/v2/${org}/incidents/integrations/${id}"
    done <"${work}/incident_ids"
  fi
  return 0
}

owned=0
trap teardown EXIT

# --- CLI under test: connection only from the environment, no ~/.o2.
o2="${work}/o2"
(cd "$root" && go build -o "$o2" ./cmd/o2)
export HOME="${work}/home"
mkdir -p "$HOME"
export OPENOBSERVE_ENDPOINT="$O2_E2E_ENDPOINT" OPENOBSERVE_USERNAME="$O2_E2E_USERNAME"
export OPENOBSERVE_PASSWORD="$O2_E2E_PASSWORD" OPENOBSERVE_ORG_ID="$org"
unset O2_PROFILE OPENOBSERVE_TLS_VERIFY

# render SRC DST [VERSION] [FOLDER] [SED-EXPR]: the fixture with the run's names; SED-EXPR fills in other placeholders
render() {
  local src="$1" dst="$2" v="${3:-v1}" folder="${4:-${P}_alerts_a}" extra="${5:-s/^\$//}"
  sed -e "s/__P__/${P}/g" -e "s/__V__/${v}/g" -e "s/__FOLDER__/${folder}/g" -e "s/__ORG__/${org}/g" -e "$extra" "${fixtures}/${src}" >"${work}/${dst}"
  local names
  if [[ "$dst" == *.json ]]; then
    names="$(jq -r '(.name // .title // .view_name), (.. | objects | .stream_name? // empty), (.destinations[]? | if type == "string" then . else tostring end)' "${work}/${dst}")"
  else
    names="$(sed -n -E 's/^  (name|title): *"?([^"]*)"?.*/\2/p; s/^ +(stream_name|streamName|function): *"([^"]*)"/\2/p; s/^    - "(.*)"$/\1/p; s/^ +- (alert|record): *(.*)$/\2/p' "${work}/${dst}" | grep -v '^o2e2e-' || true)"
  fi
  if [[ -z "$names" ]] || grep -qv "^${P}" <<<"$names"; then
    echo "SAFETY: rendered ${src} names something outside the run: $(grep -v "^${P}" <<<"$names" | head -3 | tr '\n' ' ')" >&2; exit 1
  fi
}

check() {
  local what="$1"; shift
  if "$@" >"${work}/out" 2>"${work}/err"; then ok "$what"; else bad "${what}: $(tail -n 3 "${work}/err")"; fi
}
cleanjson() {
  local what="$1"; shift
  if "$@" -o json >"${work}/out" 2>"${work}/err" && { [[ ! -s "${work}/out" ]] || jq -e . "${work}/out" >/dev/null; }; then
    ok "${what}: stdout is JSON ($( [[ -s "${work}/out" ]] && jq 'length' "${work}/out" || echo 0) items)"
  else
    bad "${what}: $(head -c 200 "${work}/out") $(tail -n 2 "${work}/err")"
  fi
}
fails() {
  local what="$1" pattern="$2"; shift 2
  local rc=0
  "$@" >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq 1 && ! -s "${work}/out" && $(wc -l <"${work}/err") -eq 1 ]] && grep -qE -- "$pattern" "${work}/err"; then
    ok "${what} ($(sed 's/Available:.*/Available: [list omitted]/' "${work}/err" | cut -c1-160))"
  else
    bad "${what}: rc=${rc} $(head -c 200 "${work}/out") $(head -n 2 "${work}/err")"
  fi
}
# server WHAT JQ PATH: the API answer for PATH must satisfy the jq filter
server() {
  local what="$1" filter="$2" path="$3" body
  if body="$(api GET "$path")" && jq -e --arg p "$P" "$filter" >/dev/null <<<"$body"; then ok "$what"; else bad "${what} (HTTP ${api_status})"; fi
}
alert_json() { api GET "/api/v2/${org}/alerts" | jq --arg n "$1" '[.list[]? | select(.name == $n)] | first // empty'; }
pipeline_json() { api GET "/api/${org}/pipelines" | jq --arg n "$1" '[.list[]? | select(.name == $n)] | first // empty'; }

# The public /config tells which edition the server is before anything else is read; unread, the Enterprise kinds would go uninventoried.
has_ent=0
config="$(api GET /config)" || { echo "SAFETY: GET /config failed (HTTP $(cat "${work}/api.status")), so the edition is unknown; aborting before creating anything" >&2; exit 1; }
case "$(jq -r '.build_type // empty' <<<"$config" 2>/dev/null)" in enterprise | cloud) has_ent=1 ;; esac

echo "--- preflight"
snapshot >"${work}/before.all.tsv"
if [[ -n "$(ours <"${work}/before.all.tsv")" ]]; then
  echo "SAFETY: objects named ${P}* already exist; aborting before creating anything" >&2; exit 1
fi
# A failed listing could hide a ${P}* object, which teardown would then delete as the run's.
if grep -q '<HTTP' "${work}/before.all.tsv"; then
  echo "SAFETY: listing failed for: $(grep '<HTTP' "${work}/before.all.tsv" | tr '\t\n' ' '); aborting before creating anything" >&2; exit 1
fi
owned=1
if grep -q '<unsupported' "${work}/before.all.tsv"; then
  echo "        not offered by this server, so never deleted: $(grep '<unsupported' "${work}/before.all.tsv" | cut -f1 | tr '\n' ' ')"
fi
others <"${work}/before.all.tsv" >"${work}/before.tsv"
echo "        before: $(counts "${work}/before.tsv")"
ok "no ${P}* object exists before the run"

echo "--- connection"
if "$o2" status -o json >"${work}/status.json" 2>"${work}/err"; then
  edition="$(jq -r .build_type "${work}/status.json")"
  if [[ "$edition" == enterprise || "$edition" == cloud || ( "$edition" == opensource && "${O2_E2E_ALLOW_OSS:-}" == 1 ) ]]; then
    ok "status: authenticated, build_type=${edition}, version=$(jq -r .version "${work}/status.json")"
  else
    bad "status: unexpected build_type '${edition}'"; exit 1
  fi
else
  bad "status: $(cat "${work}/err")"; exit 1
fi
for kind in organizations alert dashboard template destination function pipeline folder; do
  cleanjson "list ${kind} -o json" "$o2" list "$kind"
done

echo "--- seed streams of the run"
now="$(($(date +%s) * 1000000))"
printf '[{"level":"error","message":"o2 e2e","run":"%s"},{"level":"info","message":"o2 e2e","run":"%s"}]' "$P" "$P" >"${work}/logs.json"
printf '[{"__name__":"%s_metric","__type__":"gauge","value":1,"_timestamp":%s,"run":"%s"}]' "$P" "$now" "$P" >"${work}/metric.json"
check "ingest into ${P}_logs" api POST "/api/${org}/${P}_logs/_json" "${work}/logs.json"
check "ingest into ${P}_logs2" api POST "/api/${org}/${P}_logs2/_json" "${work}/logs.json"
check "ingest into ${P}_metric" api POST "/api/${org}/ingest/metrics/_json" "${work}/metric.json"

echo "--- templates"
render template.json tpl.json; render template.yaml tpl1.yaml v1; render template.yaml tpl2.yaml v2
check "template create (raw)" "$o2" create template -f "${work}/tpl.json"
check "template create (CRD)" "$o2" template create -f "${work}/tpl1.yaml" --crd
check "template get" "$o2" get template "${P}_tpl_crd" -o json
check "template update (CRD)" "$o2" update template -f "${work}/tpl2.yaml" --crd
server "template update reached the server" '(if type == "array" then . else .list end) | map(select(.name == ($p + "_tpl_crd")))[0].body | contains("v2")' "/api/${org}/alerts/templates"

echo "--- destinations"
render destination.json dst.json; render destination.yaml dst1.yaml v1; render destination.yaml dst2.yaml v2
check "destination create (raw)" "$o2" create destination -f "${work}/dst.json"
check "destination create (CRD)" "$o2" destination create -f "${work}/dst1.yaml" --crd
check "destination get" "$o2" destination get "${P}_dst_crd" -o json
check "destination update (CRD)" "$o2" update destination -f "${work}/dst2.yaml" --crd
server "destination update reached the server, URL is example.com" '(if type == "array" then . else .list end) | map(select(.name == ($p + "_dst_crd")))[0].url | startswith("https://example.com/") and endswith("/v2")' "/api/${org}/alerts/destinations"

echo "--- functions"
render function.json fn.json; render function.yaml fn1.yaml v1; render function.yaml fn2.yaml v2
check "function create (raw)" "$o2" create function -f "${work}/fn.json"
check "function create (CRD)" "$o2" function create -f "${work}/fn1.yaml" --crd
echo '[{"message":"o2 e2e"}]' >"${work}/events.json"
if [[ "$edition" == cloud ]]; then
  fails "function test is blocked on Cloud, and the CLI says so" "does not allow function test runs" "$o2" function test "${P}_fn_crd" --test-file "${work}/events.json"
else
  check "function test" "$o2" function test "${P}_fn_crd" --test-file "${work}/events.json"
fi
check "function update (CRD)" "$o2" update function -f "${work}/fn2.yaml" --crd
server "function update reached the server" '.list | map(select(.name == ($p + "_fn_crd")))[0].function | contains("v2")' "/api/${org}/functions"
render function.yaml fnx.yaml v1
sed -i.bak -e "s/${P}_fn_crd/${P}_fn_missing/" "${work}/fnx.yaml"
fails "update of a function that does not exist fails" "." "$o2" update function -f "${work}/fnx.yaml" --crd
server "the failed update created nothing" '.list | map(select(.name == ($p + "_fn_missing"))) | length == 0' "/api/${org}/functions"

echo "--- alerts (created disabled; the threshold cannot be reached by the run's two rows)"
render alert.json alert.json; render alert.yaml alert1.yaml v1 "${P}_alerts_a"; render alert.yaml alert2.yaml v2 "${P}_alerts_b"
check "alert create (raw) into a new folder" "$o2" create alert -f "${work}/alert.json" --folder "${P}_alerts_a"
check "alert create (CRD)" "$o2" alert create -f "${work}/alert1.yaml" --crd
a_raw="$(alert_json "${P}_alert_raw" || true)"; a_crd="$(alert_json "${P}_alert_crd" || true)"
if [[ -n "$a_raw" && -n "$a_crd" ]] && jq -e '.enabled == false' <<<"$a_raw" >/dev/null && jq -e '.enabled == false' <<<"$a_crd" >/dev/null; then
  ok "both alerts exist on the server and are disabled"
else
  bad "alerts missing or enabled: raw=$(jq -c '{enabled,folder_name}' <<<"${a_raw:-null}") crd=$(jq -c '{enabled,folder_name}' <<<"${a_crd:-null}")"
fi
crd_id="$(jq -r '.alert_id // empty' <<<"${a_crd:-null}")"
check "alert get" "$o2" alert get "${P}_alert_crd" -o json
check "alert folder create (move target)" "$o2" folder create "${P}_alerts_b" --type alerts
check "alert update (CRD): new description and folder" "$o2" update alert -f "${work}/alert2.yaml" --crd
a_crd2="$(alert_json "${P}_alert_crd" || true)"
if jq -e --arg id "$crd_id" --arg f "${P}_alerts_b" '.alert_id == $id and .folder_name == $f and .enabled == false and (.description | contains("v2"))' <<<"${a_crd2:-null}" >/dev/null; then
  ok "alert moved to ${P}_alerts_b, kept ID ${crd_id}, took the new description, stayed disabled"
else
  bad "alert after update: $(jq -c '{alert_id,folder_name,enabled,description}' <<<"${a_crd2:-null}")"
fi
check "alert enable (P alert only; cannot fire)" "$o2" alert enable "$crd_id"
server "alert is enabled" ".list | map(select(.alert_id == \"${crd_id}\"))[0].enabled == true" "/api/v2/${org}/alerts"
check "alert disable" "$o2" alert disable "$crd_id"
server "alert is disabled again" ".list | map(select(.alert_id == \"${crd_id}\"))[0].enabled == false" "/api/v2/${org}/alerts"

echo "--- pipelines (created disabled; sources are the run's streams)"
render pipeline.json pipe.json; render pipeline.yaml pipe1.yaml v1; render pipeline.yaml pipe2.yaml v2
check "pipeline create (raw)" "$o2" create pipeline -f "${work}/pipe.json"
check "pipeline create (CRD, function node)" "$o2" pipeline create -f "${work}/pipe1.yaml" --crd
p_raw="$(pipeline_json "${P}_pipe_raw" || true)"; p_crd="$(pipeline_json "${P}_pipe_crd" || true)"
if jq -e '.enabled == false' <<<"${p_raw:-null}" >/dev/null && jq -e '.enabled == false' <<<"${p_crd:-null}" >/dev/null; then
  ok "both pipelines exist and are disabled"
else
  bad "pipelines missing or enabled: raw=$(jq -c '{enabled}' <<<"${p_raw:-null}") crd=$(jq -c '{enabled}' <<<"${p_crd:-null}")"
fi
pipe_id="$(jq -r '.pipeline_id // empty' <<<"${p_crd:-null}")"
check "pipeline resume (P pipeline, P streams only)" "$o2" pipeline resume "${P}_pipe_crd"
server "pipeline is running" ".list | map(select(.name == \"${P}_pipe_crd\"))[0].enabled == true" "/api/${org}/pipelines"
check "pipeline pause (upper case)" "$o2" pipeline pause "$(tr '[:lower:]' '[:upper:]' <<<"${P}_pipe_crd")"
server "pipeline is disabled again" ".list | map(select(.name == \"${P}_pipe_crd\"))[0].enabled == false" "/api/${org}/pipelines"
check "pipeline update (CRD)" "$o2" update pipeline -f "${work}/pipe2.yaml" --crd
server "pipeline update kept its ID and stayed disabled" ".list | map(select(.name == \"${P}_pipe_crd\"))[0] | .pipeline_id == \"${pipe_id}\" and .enabled == false and (.description | contains(\"v2\"))" "/api/${org}/pipelines"
fails "deleting a function a pipeline uses names the pipeline" "${P}_pipe_crd" "$o2" delete function "${P}_fn_crd"

echo "--- dashboards"
render dashboard.json dash.json; render dashboard.yaml dash1.yaml v1 "${P}_dash_a"; render dashboard.yaml dash2.yaml v2 "${P}_dash_b"
check "dashboard create (CRD) into a new folder" "$o2" create dashboard -f "${work}/dash1.yaml" --crd --folder "${P}_dash_a"
check "dashboard create (raw) into the same folder" "$o2" dashboard create -f "${work}/dash.json" --folder "${P}_dash_a"
d_json="$("$o2" list dashboard --folder "${P}_dash_a" -o json 2>/dev/null || true)"
dash_id="$(jq -r --arg t "${P}_dash_crd" '.[]? | select(.title == $t) | .dashboard_id' <<<"${d_json:-[]}")"
raw_id="$(jq -r --arg t "${P}_dash_raw" '.[]? | select(.title == $t) | .dashboard_id' <<<"${d_json:-[]}")"
if [[ -n "$dash_id" && -n "$raw_id" ]]; then
  ok "both dashboards listed in ${P}_dash_a"
  check "dashboard get" "$o2" dashboard get "$dash_id" -o json
  check "dashboard folder create (move target)" "$o2" folder create "${P}_dash_b" --type dashboards
  check "dashboard update (CRD) with folder move" "$o2" update dashboard "$dash_id" -f "${work}/dash2.yaml" --crd
  moved="$("$o2" list dashboard --folder "${P}_dash_b" -o json 2>/dev/null || true)"
  if jq -e --arg id "$dash_id" '[.[]?.dashboard_id] | index($id)' <<<"${moved:-[]}" >/dev/null; then
    ok "dashboard moved to ${P}_dash_b and kept ID ${dash_id}"
  else
    bad "dashboard ${dash_id} is not in ${P}_dash_b"
  fi
  check "dashboard delete" "$o2" delete dashboard "$dash_id"
  check "dashboard delete (raw)" "$o2" dashboard delete "$raw_id"
  # Enterprise and Cloud answer 403 for a dashboard that no longer exists; open source answers 404.
  if [[ "$edition" == opensource ]]; then
    fails "dashboard get after delete" "not found" "$o2" dashboard get "$dash_id"
  else
    fails "dashboard get after delete explains the 403" "may have been deleted, or the account may lack access" "$o2" dashboard get "$dash_id"
  fi
else
  bad "dashboards not listed in ${P}_dash_a"
fi

echo "--- folders"
check "folder create" "$o2" create folder "${P}_folder" --type dashboards --description "o2 e2e"
fid="$("$o2" folder list --type dashboards -o json 2>/dev/null | jq -r --arg n "${P}_folder" '.[]? | select(.name == $n) | .folder_id' || true)"
guard "${P}_folder" && [[ -n "$fid" ]] && ok "folder listed with ID ${fid}" || bad "folder ${P}_folder not listed"
check "folder update (rename within the prefix)" "$o2" folder update "$fid" --type dashboards --name "${P}_folder_renamed"
server "folder renamed, description kept" ".list | map(select(.folderId == \"${fid}\"))[0] | .name == (\$p + \"_folder_renamed\") and .description == \"o2 e2e\"" "/api/v2/${org}/folders/dashboards"
check "folder delete" "$o2" delete folder "$fid" --type dashboards

echo "--- raw updates (default format; objects stay disabled)"
jq '.body = "{\"alert\": \"{alert_name}\", \"version\": \"raw2\"}"' "${work}/tpl.json" >"${work}/tpl-raw2.json"
check "template update (raw)" "$o2" update template -f "${work}/tpl-raw2.json"
server "raw template update reached the server" '(if type == "array" then . else .list end) | map(select(.name == ($p + "_tpl_raw")))[0].body | contains("raw2")' "/api/${org}/alerts/templates"
fails "a CRD file without --crd is refused before any request" "pass --crd" "$o2" update template -f "${work}/tpl2.yaml"
jq --arg u "https://example.com/${P}/raw2" '.url = $u' "${work}/dst.json" >"${work}/dst-raw2.json"
check "destination update (raw)" "$o2" update destination -f "${work}/dst-raw2.json"
server "raw destination update reached the server, URL is example.com" '(if type == "array" then . else .list end) | map(select(.name == ($p + "_dst_raw")))[0].url | startswith("https://example.com/") and endswith("/raw2")' "/api/${org}/alerts/destinations"
jq '.function = ".o2e2e_version = \"raw2\"\n."' "${work}/fn.json" >"${work}/fn-raw2.json"
check "function update (raw)" "$o2" update function -f "${work}/fn-raw2.json"
server "raw function update reached the server" '.list | map(select(.name == ($p + "_fn_raw")))[0].function | contains("raw2")' "/api/${org}/functions"
raw_id="$(jq -r '.alert_id // empty' <<<"$(alert_json "${P}_alert_raw" || true)")"
jq '.description = "raw2, never fires"' "${work}/alert.json" >"${work}/alert-raw2.json"
check "alert update (raw)" "$o2" update alert -f "${work}/alert-raw2.json"
a_raw2="$(alert_json "${P}_alert_raw" || true)"
if jq -e --arg id "$raw_id" --arg f "${P}_alerts_a" '.alert_id == $id and .folder_name == $f and .enabled == false and .description == "raw2, never fires"' <<<"${a_raw2:-null}" >/dev/null; then
  ok "raw alert update kept ID ${raw_id} and folder, stayed disabled"
else
  bad "raw alert after update: $(jq -c '{alert_id,folder_name,enabled,description}' <<<"${a_raw2:-null}")"
fi
jq '.description = "raw2"' "${work}/pipe.json" >"${work}/pipe-raw2.json"
check "pipeline update (raw)" "$o2" update pipeline -f "${work}/pipe-raw2.json"
server "raw pipeline update reached the server and stayed disabled" '.list | map(select(.name == ($p + "_pipe_raw")))[0] | .description == "raw2" and .enabled == false' "/api/${org}/pipelines"
check "dashboard create (raw) for the raw update" "$o2" dashboard create -f "${work}/dash.json" --folder "${P}_dash_a"
rdash="$("$o2" list dashboard --folder "${P}_dash_a" -o json 2>/dev/null | jq -r --arg t "${P}_dash_raw" '.[]? | select(.title == $t) | .dashboard_id' || true)"
jq --arg t "${P}_dash_raw2" '.title = $t' "${work}/dash.json" >"${work}/dash-raw2.json"
check "dashboard update (raw) with --folder move" "$o2" update dashboard "$rdash" -f "${work}/dash-raw2.json" --folder "${P}_dash_b"
moved="$("$o2" list dashboard --folder "${P}_dash_b" -o json 2>/dev/null || true)"
if jq -e --arg id "$rdash" --arg t "${P}_dash_raw2" '.[]? | select(.dashboard_id == $id) | .title == $t' <<<"${moved:-[]}" >/dev/null; then
  ok "raw dashboard update kept ID ${rdash}, new title, moved to ${P}_dash_b"
else
  bad "raw dashboard ${rdash} not updated and moved"
fi
check "raw dashboard delete" "$o2" delete dashboard "$rdash"

echo "--- alert move, composites, RUM token, request rate"
check "alert move --to-folder (P alert, P folders)" "$o2" alert move "${P}_alert_raw" --to-folder "${P}_alerts_b"
a_mv="$(alert_json "${P}_alert_raw" || true)"
if jq -e --arg id "$raw_id" --arg f "${P}_alerts_b" '.alert_id == $id and .folder_name == $f and .enabled == false' <<<"${a_mv:-null}" >/dev/null; then
  ok "moved alert kept ID ${raw_id}, is in ${P}_alerts_b, still disabled"
else
  bad "alert after move: $(jq -c '{alert_id,folder_name,enabled}' <<<"${a_mv:-null}")"
fi
fails "alert move to a missing folder never creates it" "not found" "$o2" alert move "${P}_alert_raw" --to-folder "${P}_nofolder2"
printf '{"expression":"{%s} && !{%s}"}' "$raw_id" "$crd_id" >"${work}/composite.json"
if "$o2" alert validate-composite -f "${work}/composite.json" -o json >"${work}/out" 2>"${work}/err" && jq -e '.valid == true and (.children | length) == 2' "${work}/out" >/dev/null; then
  ok "validate-composite: valid, both P children resolved (nothing saved)"
else
  bad "validate-composite: $(head -c 200 "${work}/out") $(tail -n 2 "${work}/err")"
fi
printf '{"composite_condition":{"expression":"{%s} && {nothing}"}}' "$raw_id" >"${work}/bad-composite.json"
fails "validate-composite: a bad expression fails" "composite_invalid_expression|not valid" "$o2" alert validate-composite -f "${work}/bad-composite.json"
if "$o2" alert references "${P}_alert_raw" -o json >"${work}/out" 2>"${work}/err" && jq -e '.references | length == 0' "${work}/out" >/dev/null; then
  ok "alert references: none ($(jq -r '.hidden_reference_count' "${work}/out") hidden)"
else
  bad "alert references: $(tail -n 2 "${work}/err")"
fi
# The token is a credential, so only its presence is checked and nothing of it is printed.
if "$o2" rum-token get -o json >"${work}/out" 2>"${work}/err" && jq -e '(.rum_token // "" | length) > 0' "${work}/out" >/dev/null; then
  ok "rum-token get returns a token (not printed)"
else
  bad "rum-token get: $(tail -n 1 "${work}/err")"
fi
rm -f "${work}/out"
check "--max-rps 2 still lists" "$o2" list template --max-rps 2
fails "--max-rps out of range" "from 0 to 10000" "$o2" list template --max-rps 20000

# ours FILE: every object an apply or diff printed must belong to the run, or the run stops before writing anything
ours_only() {
  local foreign
  foreign="$(sed -nE 's/^(would create|would update|created|updated|unchanged) [a-z-]+\/([^ ]+).*/\2/p; s/^[a-z-]+\/([^ :]+)[ :].*/\1/p' "$1" | grep -v "^${P}" || true)"
  if [[ -n "$foreign" ]]; then echo "SAFETY: apply or diff named objects outside the run: $(head -3 <<<"$foreign" | tr '\n' ' ')" >&2; exit 1; fi
}

echo "--- composite alerts (disabled; the children are the run's two alerts)"
render composite.yaml composite.yaml v1 "${P}_alerts_a" "s/__RAW__/${raw_id}/"
guard "${P}_composite" || exit 1
{ cat "${work}/alert2.yaml"; echo "---"; cat "${work}/composite.yaml"; } >"${work}/composite-bundle.yaml"
check "composite create (CRD; one child by alertRef to the run's Alert document)" "$o2" alert composite create -f "${work}/composite-bundle.yaml" --crd
comp="$(alert_json "${P}_composite" || true)"
comp_id="$(jq -r '.alert_id // empty' <<<"${comp:-null}")"
if jq -e --arg f "${P}_alerts_a" '.alert_type == "composite" and .enabled == false and .folder_name == $f' <<<"${comp:-null}" >/dev/null; then
  ok "the composite is on the server, disabled, in ${P}_alerts_a"
else
  bad "composite on the server: $(jq -c '{alert_type,enabled,folder_name}' <<<"${comp:-null}")"
fi
if "$o2" alert composite get "${P}_composite" -o json >"${work}/out" 2>"${work}/err" &&
  jq -e --arg e "({${raw_id}} && (!{${crd_id}}))" '.composite_condition.expression == $e and (.children | length) == 2' "${work}/out" >/dev/null; then
  ok "composite get: the expression names the run's two alerts by ID"
else
  bad "composite get: $(head -c 300 "${work}/out") $(tail -n 2 "${work}/err")"
fi
if "$o2" alert references "${P}_alert_raw" -o json >"${work}/out" 2>"${work}/err" && jq -e --arg id "$comp_id" '[.references[].alert_id] | index($id)' "${work}/out" >/dev/null; then
  ok "alert references lists the composite"
else
  bad "alert references: $(head -c 200 "${work}/out") $(tail -n 2 "${work}/err")"
fi
fails "deleting a child the composite uses is refused" "composite|child_referenced" "$o2" delete alert "${P}_alert_crd"
fails "composite create of a taken name" "already exists" "$o2" alert composite create -f "${work}/composite-bundle.yaml" --crd
check "composite get -o crd" "$o2" alert composite get "${P}_composite" -o crd
cp "${work}/out" "${work}/composite-crd.yaml"
check "diff of the exported composite: exit 0" "$o2" diff -f "${work}/composite-crd.yaml" --crd
ours_only "${work}/out"
"$o2" alert composite get "${P}_composite" -o json 2>/dev/null | jq 'del(.id, .children, .evaluation, .scheduler_job_present) | .description = "o2 e2e raw v2, disabled"' >"${work}/composite-raw.json"
check "composite update (raw)" "$o2" alert composite update "${P}_composite" -f "${work}/composite-raw.json"
server "the composite kept its ID, took the description, stayed disabled" ".list | map(select(.name == (\$p + \"_composite\")))[0] | .alert_id == \"${comp_id}\" and .enabled == false and .description == \"o2 e2e raw v2, disabled\"" "/api/v2/${org}/alerts"
rc=0; "$o2" diff -f "${work}/composite-crd.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
ours_only "${work}/out"
if [[ $rc -eq 1 ]] && grep -q "spec.description: server" "${work}/out"; then ok "diff of the old export names the description: exit 1"; else bad "composite diff: rc=${rc} $(cat "${work}/out")"; fi
check "apply of the export restores it in place" "$o2" apply -f "${work}/composite-crd.yaml" --crd
ours_only "${work}/out"
if grep -q "^updated composite-alert/${P}_composite (${comp_id})" "${work}/out"; then ok "apply updated the composite in place"; else bad "composite apply: $(cat "${work}/out")"; fi
check "composite delete" "$o2" alert composite delete "${P}_composite"
fails "composite get after delete" "not found" "$o2" alert composite get "${P}_composite"
fails "composite get of a plain alert" "not a composite alert" "$o2" alert composite get "${P}_alert_raw"

echo "--- SLOs (writes only where the account may also read, update and delete them, and never on Cloud or Enterprise)"
rc=0; "$o2" slo list -o json >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 0 ]]; then
  ok "slo list: $( [[ -s "${work}/out" ]] && jq 'length' "${work}/out" || echo 0) SLOs (read-only)"
  first_slo="$( [[ -s "${work}/out" ]] && jq -r '.[0].id // empty' "${work}/out" || true)"
  if [[ -n "$first_slo" ]]; then
    check "slo get of an existing SLO (read-only; read from the list when by-ID reads are refused)" "$o2" slo get "$first_slo" -o json
    check "slo get -o crd of an existing SLO (read-only)" "$o2" slo get "$first_slo" -o crd
  fi
else
  bad "slo list: $(tail -n 1 "${work}/err")"
fi
slo_probe="$(api GET "/api/${org}/slos/o2e2e-preflight-missing?folder=default" >/dev/null 2>&1; echo "$api_status")"
if [[ "$edition" == opensource && "$slo_probe" == 404 ]]; then
  render slo.yaml slo1.yaml v1 "${P}_slo_a"; render slo.yaml slo2.yaml v2 "${P}_slo_a"
  guard "${P}_slo" || exit 1
  slo_created=1
  check "slo create (CRD) into a new folder" "$o2" slo create -f "${work}/slo1.yaml" --crd
  slo_id="$("$o2" slo list -o json 2>/dev/null | jq -r --arg n "${P}_slo" '.[]? | select(.name == $n) | .id')"
  server "the SLO is on the server, disabled, over the run's stream" ".list | map(select(.name == (\$p + \"_slo\")))[0] | .enabled == false and .config.source.query.stream == (\$p + \"_logs\")" "/api/${org}/slos"
  check "slo enable (the run's SLO; it has no alerts)" "$o2" slo enable "${P}_slo"
  server "the SLO is measuring" ".list | map(select(.name == (\$p + \"_slo\")))[0].enabled == true" "/api/${org}/slos"
  check "slo disable" "$o2" slo disable "${P}_slo"
  server "the SLO is paused" ".list | map(select(.name == (\$p + \"_slo\")))[0].enabled == false" "/api/${org}/slos"
  check "slo update (CRD)" "$o2" slo update -f "${work}/slo2.yaml" --crd
  server "the SLO kept its ID and took the description" ".list | map(select(.name == (\$p + \"_slo\")))[0] | .id == \"${slo_id}\" and (.description | contains(\"v2\"))" "/api/${org}/slos"
  check "alerts folder of the run (SLO move target)" "$o2" folder create "${P}_slo_b" --type alerts
  check "slo move" "$o2" slo move "${P}_slo" --to-folder "${P}_slo_b"
  check "slo groups" "$o2" slo groups "${P}_slo"
  check "slo get -o crd" "$o2" slo get "${P}_slo" -o crd
  cp "${work}/out" "${work}/slo-crd.yaml"
  check "diff of the exported SLO: exit 0" "$o2" diff -f "${work}/slo-crd.yaml" --crd
  ours_only "${work}/out"
  rc=0; "$o2" diff -f "${work}/slo2.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
  ours_only "${work}/out"
  if [[ $rc -eq 1 ]] && grep -q "spec.folderName: server \"${P}_slo_b\", file \"${P}_slo_a\"" "${work}/out"; then ok "diff names the moved folder: exit 1"; else bad "slo diff: rc=${rc} $(cat "${work}/out")"; fi
  check "apply moves the SLO back" "$o2" apply -f "${work}/slo2.yaml" --crd
  ours_only "${work}/out"
  server "the SLO is back in ${P}_slo_a with its ID" ".list | map(select(.name == (\$p + \"_slo\")))[0].id == \"${slo_id}\"" "/api/${org}/slos"
  "$o2" slo get "${P}_slo" -o json 2>/dev/null | jq --arg n "${P}_slo_raw" '.name = $n | del(.id)' >"${work}/slo-raw.json"
  guard "${P}_slo_raw" || exit 1
  check "slo create (raw)" "$o2" slo create -f "${work}/slo-raw.json" --folder "${P}_slo_a"
  check "slo delete (raw)" "$o2" slo delete "${P}_slo_raw"
  check "slo delete" "$o2" slo delete "${P}_slo"
  fails "slo get after delete" "not found" "$o2" slo get "${P}_slo"
else
  echo "DIFF    slo: no SLO is created here (build_type=${edition}; GET of a missing SLO by ID answered ${slo_probe}, 404 means the account may manage SLOs by ID)"
fi

echo "--- synthetic checks (disabled, https://example.com only, the run's folders only)"
syn_loc=""
rc=0; "$o2" synthetic locations -o json >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 0 ]]; then
  syn_loc="$( [[ -s "${work}/out" ]] && jq -r '[.[] | select(.kind == "public" and .enabled and .status == "online" and ((.types // []) | index("http")))][0].id // empty' "${work}/out" || true)"
  ok "synthetic locations: $( [[ -s "${work}/out" ]] && jq 'length' "${work}/out" || echo 0) (online public http location: ${syn_loc:-none})"
elif grep -q "switched off" "${work}/err"; then
  ok "synthetics are switched off here, and the CLI says so"
else
  bad "synthetic locations: $(tail -n 1 "${work}/err")"
fi
check "synthetic list (read-only)" "$o2" synthetic list -o json
if [[ -n "$syn_loc" ]]; then
  syn_pass="o2e2e-$(printf '%04x%04x' $((RANDOM)) $((RANDOM)))"
  render synthetic.yaml syn1.yaml v1 "${P}_syn_a" "s/__LOC__/${syn_loc}/; s/__PASS__/${syn_pass}/"
  guard "${P}_synthetic" || exit 1
  check "synthetic create (CRD; credentials from the Secret document)" "$o2" synthetic create -f "${work}/syn1.yaml" --crd
  syn_id="$("$o2" synthetic list -o json 2>/dev/null | jq -r --arg n "${P}_synthetic" '.[]? | select(.name == $n) | .id')"
  server "the check is on the server, disabled, targeting example.com" ".enabled == false and (.target | startswith(\"https://example.com/\")) and .name == (\$p + \"_synthetic\") and .auth.type == \"basic\"" "/api/${org}/synthetics/${syn_id}"
  stored_pw="$(api GET "/api/${org}/synthetics/${syn_id}" | jq -r '.auth.password // ""')"
  if [[ "$stored_pw" == "$syn_pass" ]]; then syn_reads=clear; else syn_reads=redacted; echo "DIFF    synthetic: GET by ID does not return the password (it answers it redacted), so updates cannot keep a placeholder"; fi
  unset stored_pw
  check "synthetic get -o json" "$o2" synthetic get "${P}_synthetic" -o json
  if grep -q "$syn_pass" "${work}/out"; then bad "synthetic get printed the password"; else ok "synthetic get never prints the password"; fi
  cp "${work}/out" "${work}/syn.json"
  jq '.description = "o2 e2e raw v2, disabled: never runs"' "${work}/syn.json" >"${work}/syn2.json"
  if [[ "$syn_reads" == clear ]]; then
    check "synthetic update (raw; the placeholder keeps the server's password)" "$o2" synthetic update "${P}_synthetic" -f "${work}/syn2.json"
    server "the check kept its ID and password, took the description, stayed disabled" ".id == \"${syn_id}\" and .enabled == false and .auth.password == \"${syn_pass}\" and (.description | contains(\"raw v2\"))" "/api/${org}/synthetics/${syn_id}"
  else
    fails "synthetic update with a placeholder the server cannot fill is refused" "auth.password" "$o2" synthetic update "${P}_synthetic" -f "${work}/syn2.json"
  fi
  jq --arg n "${P}_synthetic_raw" '.name = $n | del(.id)' "${work}/syn.json" >"${work}/syn-raw.json"
  fails "synthetic create with a placeholder is refused before any request" "REDACTED_BY_O2_EXPORT" "$o2" synthetic create -f "${work}/syn-raw.json"
  check "synthetic disable (stays disabled)" "$o2" synthetic disable "${P}_synthetic"
  server "the check is disabled" ".enabled == false" "/api/${org}/synthetics/${syn_id}"
  check "synthetics folder of the run (move target)" "$o2" folder create "${P}_syn_b" --type synthetics
  check "synthetic move" "$o2" synthetic move "${P}_synthetic" --to-folder "${P}_syn_b"
  check "synthetic list --folder ${P}_syn_b" "$o2" synthetic list --folder "${P}_syn_b" -o json
  if jq -e --arg id "$syn_id" '[.[].id] | index($id)' "${work}/out" >/dev/null; then ok "the moved check kept its ID ${syn_id}"; else bad "check ${syn_id} not in ${P}_syn_b"; fi
  check "synthetic get -o crd" "$o2" synthetic get "${P}_synthetic" -o crd
  cp "${work}/out" "${work}/syn-crd.yaml"
  if grep -q "$syn_pass" "${work}/syn-crd.yaml" || ! grep -q "name: REDACTED_BY_O2_EXPORT" "${work}/syn-crd.yaml"; then bad "the exported check holds a credential or no placeholder"; else ok "the exported check names its Secret as a placeholder"; fi
  check "diff of the exported check: exit 0" "$o2" diff -f "${work}/syn-crd.yaml" --crd
  ours_only "${work}/out"
  check "apply of the exported check changes nothing" "$o2" apply -f "${work}/syn-crd.yaml" --crd
  ours_only "${work}/out"
  if grep -q "^unchanged synthetic/${P}_synthetic" "${work}/out"; then ok "the check is unchanged"; else bad "synthetic apply: $(cat "${work}/out")"; fi
  check "apply of the Secret file moves it back and sends the Secret's password" "$o2" apply -f "${work}/syn1.yaml" --crd
  ours_only "${work}/out"
  server "the check is back in ${P}_syn_a with its ID, disabled" ".id == \"${syn_id}\" and .enabled == false" "/api/${org}/synthetics/${syn_id}"
  check "synthetic delete" "$o2" synthetic delete "${P}_synthetic"
  fails "synthetic get after delete" "not found" "$o2" synthetic get "${P}_synthetic"
else
  echo "DIFF    synthetic: no check is created here (no online public location probes http)"
fi

echo "--- export of composites, SLOs and synthetics (read-only, every object of the organization)"
check "export --kind composite-alert,slo,synthetic (read-only)" "$o2" export --kind composite-alert,slo,synthetic --dir "${work}/obj-crds" --config-ref e2e
for k in composite-alerts slos synthetics; do
  echo "        exported ${k}: $(find "${work}/obj-crds/${k}" -name '*.yaml' 2>/dev/null | wc -l | tr -d ' ')"
done
if grep -rhE '^ +(password|token): ' "${work}/obj-crds" >/dev/null 2>&1; then bad "an exported object holds a password or token field"; else ok "no exported object holds a password or token field"; fi
if grep -rh -A2 'secretRef:\|valueFrom:' "${work}/obj-crds" 2>/dev/null | grep -E '^ +name: ' | grep -vq 'REDACTED_BY_O2_EXPORT'; then bad "an exported Secret reference is not the placeholder"; else ok "every exported Secret reference is the placeholder"; fi
rm -rf "${work}/obj-crds"

echo "--- Prometheus rules"
render rules.yaml rules.yaml
check "import-prometheus --dry-run" "$o2" alert import-prometheus -f "${work}/rules.yaml" --destination "${P}_dst_raw" --dry-run
check "import-prometheus --disabled into ${P}_prom_folder" "$o2" alert import-prometheus -f "${work}/rules.yaml" --destination "${P}_dst_raw" --folder "${P}_prom_folder" --stream "${P}_metric" --disabled
a_prom="$(alert_json "${P}_prom" || true)"
if jq -e --arg f "${P}_prom_folder" '.enabled == false and .folder_name == $f' <<<"${a_prom:-null}" >/dev/null; then
  ok "imported alert ${P}_prom is disabled, in ${P}_prom_folder"
else
  bad "imported alert: $(jq -c '{enabled,folder_name}' <<<"${a_prom:-null}")"
fi
check "promrule render (offline)" "$o2" promrule render -f "${work}/rules.yaml"

echo "--- errors"
fails "missing function: one line, exit 1" "not found" "$o2" function get "${P}_nope"
fails "missing alert" "not found" "$o2" alert get "${P}_nope"
fails "get never creates a folder" "not found" "$o2" alert get "${P}_nope" --folder "${P}_nofolder"
server "no folder ${P}_nofolder was created" '.list | map(select(.name == ($p + "_nofolder"))) | length == 0' "/api/v2/${org}/folders/alerts"
fails "raw create of a YAML file is refused" "." "$o2" create template -f "${work}/tpl1.yaml"
fails "unknown organization" "." "$o2" list template --org "${P}_noorg"
# A made-up user, so no real account collects a failed login.
fails "unknown credentials" "401|403|authentication|Unauthorized" env OPENOBSERVE_USERNAME="${P}@example.com" OPENOBSERVE_PASSWORD="${P}-wrong" "$o2" list template


echo "--- streams (only the run's; no existing stream is updated or deleted)"
check "stream list --type logs --name-prefix (read-only)" "$o2" stream list --type logs --name-prefix "$P" -o json
if jq -e --arg n "${P}_logs" '[.[].name] | index($n)' "${work}/out" >/dev/null; then ok "stream list shows the run's ${P}_logs"; else bad "stream list: $(head -c 200 "${work}/out")"; fi
check "stream get (the run's stream)" "$o2" stream get "${P}_logs" -o json
sname="${P}_stream_cli"
guard "$sname" || exit 1
check "stream create ${sname}" "$o2" stream create "$sname"
server "the stream exists, with default settings" '.name == ($p + "_stream_cli") and (.settings.full_text_search_keys | length) == 0' "/api/${org}/streams/${sname}/schema?type=logs"
fails "stream create of an existing stream changes nothing" "already exists" "$o2" stream create "$sname"
# Newer servers refuse a partition key that is also a full-text search field.
printf '{"data_retention": 3, "full_text_search_keys": ["message", "log"], "partition_keys": [{"field": "level"}]}' >"${work}/settings.json"
check "stream update-settings" "$o2" stream update-settings "$sname" -f "${work}/settings.json"
server "settings reached the server" '.settings.data_retention == 3 and (.settings.full_text_search_keys | sort) == ["log", "message"] and (.settings.partition_keys | tostring | contains("level"))' "/api/${org}/streams/${sname}/schema?type=logs"
printf '{"full_text_search_keys": ["message"]}' >"${work}/settings2.json"
check "stream update-settings removes one key and keeps the rest" "$o2" stream update-settings "$sname" -f "${work}/settings2.json"
server "only the delta changed: one key left, retention kept" '.settings.data_retention == 3 and .settings.full_text_search_keys == ["message"]' "/api/${org}/streams/${sname}/schema?type=logs"
check "stream update-settings with the same file changes nothing" "$o2" stream update-settings "$sname" -f "${work}/settings2.json"
if grep -q "already has these settings" "${work}/err"; then ok "a second update sends nothing"; else bad "second update-settings: $(cat "${work}/err")"; fi
check "stream get -o crd" "$o2" stream get "$sname" -o crd
cp "${work}/out" "${work}/stream.yaml"
check "diff of the stream CRD: exit 0" "$o2" diff -f "${work}/stream.yaml" --crd
ours_only "${work}/out"
sed -e 's/dataRetentionDays: 3/dataRetentionDays: 5/' "${work}/stream.yaml" >"${work}/stream5.yaml"
rc=0; "$o2" diff -f "${work}/stream5.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
ours_only "${work}/out"
if [[ $rc -eq 1 ]] && grep -q "spec.dataRetentionDays: server 3, file 5" "${work}/out"; then ok "diff of a changed retention: exit 1, names the field"; else bad "stream diff: rc=${rc} $(cat "${work}/out")"; fi
check "apply the changed stream" "$o2" apply -f "${work}/stream5.yaml" --crd
ours_only "${work}/out"
server "apply changed the retention only" '.settings.data_retention == 5 and .settings.full_text_search_keys == ["message"]' "/api/${org}/streams/${sname}/schema?type=logs"
check "apply again" "$o2" apply -f "${work}/stream5.yaml" --crd
if grep -q "^unchanged stream/${sname} (logs)" "${work}/out"; then ok "a second stream apply changes nothing"; else bad "second stream apply: $(cat "${work}/out")"; fi
fails "stream delete without --yes is refused before any request" "pass --yes" "$o2" stream delete "$sname"
server "the stream still exists" '.name == ($p + "_stream_cli")' "/api/${org}/streams/${sname}/schema?type=logs"
guard "${P}_stream_crd" || exit 1
sed -e "s/${sname}/${P}_stream_crd/" -e 's/name: logs-o2e2e-.*/name: o2e2e-stream-crd/' "${work}/stream5.yaml" >"${work}/stream-crd.yaml"
check "stream create from a Stream CRD" "$o2" stream create -f "${work}/stream-crd.yaml" --crd
server "the CRD stream has the file's settings" '.settings.data_retention == 5 and .settings.full_text_search_keys == ["message"]' "/api/${org}/streams/${P}_stream_crd/schema?type=logs"
fails "stream get of a missing stream" "not found" "$o2" stream get "${P}_nostream"

echo "--- saved views (only the run's)"
render savedview.json view.json v1; render savedview.json view2.json v2; render savedview.yaml view1.yaml v1; render savedview.yaml view2.yaml v2
check "saved-view create (raw)" "$o2" saved-view create -f "${work}/view.json"
check "saved-view create (CRD, traces)" "$o2" saved-view create -f "${work}/view1.yaml" --crd
fails "saved-view create of a taken name" "already exists" "$o2" saved-view create -f "${work}/view.json"
view_id="$(api GET "/api/${org}/savedviews" | jq -r --arg n "${P}_view_raw" '.views[]? | select(.view_name == $n) | .view_id')"
[[ -n "$view_id" ]] && ok "raw view has ID ${view_id}" || bad "raw view not listed"
check "saved-view list --type traces" "$o2" saved-view list --type traces -o json
if jq -e --arg n "${P}_view_crd" '[.[].view_name] | index($n)' "${work}/out" >/dev/null; then ok "the CRD view is a traces view"; else bad "saved-view list: $(head -c 200 "${work}/out")"; fi
check "saved-view get" "$o2" saved-view get "${P}_view_raw" -o json
check "saved-view update (raw)" "$o2" saved-view update "${P}_view_raw" -f "${work}/view2.json"
server "the view kept its ID and took the new data" ".view_id == \"${view_id}\" and .data.version == \"v2\"" "/api/${org}/savedviews/${view_id}"
check "saved-view get -o crd" "$o2" saved-view get "${P}_view_crd" -o crd
cp "${work}/out" "${work}/view-crd.yaml"
check "diff of the view CRD: exit 0" "$o2" diff -f "${work}/view-crd.yaml" --crd
ours_only "${work}/out"
check "apply of a changed view CRD" "$o2" apply -f "${work}/view2.yaml" --crd
ours_only "${work}/out"
if grep -q "^updated saved-view/${P}_view_crd" "${work}/out"; then ok "apply updated the view in place"; else bad "view apply: $(cat "${work}/out")"; fi

echo "--- reports (read-only on existing ones; writes only to a disabled report of the run without recipients)"
rc=0; "$o2" report list -o json >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -eq 0 ]]; then
  n="$( [[ -s "${work}/out" ]] && jq 'length' "${work}/out" || echo 0)"
  ok "report list: ${n} reports"
  first="$( [[ -s "${work}/out" ]] && jq -r '.[0].report_id // empty' "${work}/out" || true)"
  if [[ -n "$first" ]]; then
    if "$o2" report get "$first" -o json >"${work}/out" 2>"${work}/err" && jq -e '.name' "${work}/out" >/dev/null; then
      ok "report get of an existing report (read-only): $(jq -r '[.enabled, (.dashboards | length), (.destinations | length)] | "enabled=\(.[0]) dashboards=\(.[1]) recipients=\(.[2])"' "${work}/out")"
    else
      bad "report get: $(tail -n 1 "${work}/err")"
    fi
  fi
else
  ok "report list is refused here: $(cut -c1-160 "${work}/err")"
fi
rm -f "${work}/out"
jq --arg t "${P}_dash_rep" '.title = $t' "${work}/dash.json" >"${work}/dash-rep.json"
check "dashboard for the report" "$o2" dashboard create -f "${work}/dash-rep.json" --folder "${P}_dash_a"
rep_dash="$("$o2" list dashboard --folder "${P}_dash_a" -o json 2>/dev/null | jq -r --arg t "${P}_dash_rep" '.[]? | select(.title == $t) | .dashboard_id' | head -1)"
rep_dfolder="$(api GET "/api/v2/${org}/folders/dashboards" | jq -r --arg n "${P}_dash_a" '.list[]? | select(.name == $n) | .folderId')"
render report.json report.json v1 "" "s/__START__/$(($(date +%s) * 1000000 + 86400000000))/; s/__DASH__/${rep_dash}/; s/__DFOLDER__/${rep_dfolder}/"
check "reports folder of the run" "$o2" folder create "${P}_reports" --type reports
rc=0; "$o2" report create -f "${work}/report.json" --folder "${P}_reports" >"${work}/out" 2>"${work}/err" || rc=$?
if [[ $rc -ne 0 ]] && grep -qE "Chrome|report user|SMTP|ENVs not set|blocked" "${work}/err"; then
  ok "the server refuses to save reports without its report setup: $(cut -c1-200 "${work}/err")"
elif [[ $rc -ne 0 ]]; then
  bad "report create: $(tail -n 2 "${work}/err")"
else
  ok "report create: $(cut -c1-120 "${work}/err")"
  rep="$(api GET "/api/v2/${org}/reports" | jq -c --arg n "${P}_report" '[.[]? | select(.name == $n)] | first // empty')"
  rep_id="$(jq -r '.report_id // empty' <<<"${rep:-null}")"
  if jq -e --arg f "${P}_reports" '.enabled == false and .folder_name == $f' <<<"${rep:-null}" >/dev/null; then ok "the report is disabled, in ${P}_reports"; else bad "report on the server: $(jq -c '{enabled,folder_name}' <<<"${rep:-null}")"; fi
  check "report get" "$o2" report get "${P}_report" -o json
  jq '.description = "o2 e2e v2, disabled, no recipients"' "${work}/out" >"${work}/report2.json"
  check "report update (raw)" "$o2" report update "${P}_report" -f "${work}/report2.json"
  server "the report kept its ID, took the new description, stayed disabled" '.description == "o2 e2e v2, disabled, no recipients" and .enabled == false and (.destinations | length) == 0' "/api/v2/${org}/reports/${rep_id}"
  check "report delete" "$o2" report delete "${P}_report"
  fails "report get after delete" "not found" "$o2" report get "${P}_report"
fi
check "dashboard delete (report)" "$o2" delete dashboard "$rep_dash"

echo "--- export as CRDs (read-only), then apply and diff on the run's objects only"
crds="${work}/crds"
check "export the run's objects (--name-prefix, read-only)" "$o2" export --kind template,destination,function,folder,alert,pipeline,stream,saved-view --name-prefix "$P" --dir "$crds" --config-ref e2e
for want in templates:2 destinations:2 functions:2 alerts:3 pipelines:2 folders:3 streams:5 saved-views:2; do
  n="$(find "${crds}/${want%%:*}" -name '*.yaml' 2>/dev/null | wc -l | tr -d ' ')"
  if [[ "$n" -ge "${want##*:}" ]]; then ok "export wrote ${n} ${want%%:*}"; else bad "export wrote ${n} ${want%%:*}, want ${want##*:}"; fi
done
dst_file="$(grep -l "name: ${P}_dst_raw" "${crds}"/destinations/*.yaml | head -1)"
if [[ -n "$dst_file" ]] && grep -q "Content-Type: REDACTED_BY_O2_EXPORT # secret not exported" "$dst_file" && ! grep -q "application/json" "$dst_file"; then
  ok "the destination header is exported as a placeholder with a comment, never in clear"
else
  bad "destination header not redacted in ${dst_file:-<no file>}"
fi
rc=0; "$o2" diff -f "$crds" --crd >"${work}/diff.out" 2>"${work}/err" || rc=$?
ours_only "${work}/diff.out"
if [[ $rc -eq 0 ]]; then ok "diff of the export: no differences, exit 0"; else bad "diff of the export: rc=${rc} $(grep -v 'no differences' "${work}/diff.out" | head -5) $(tail -n 2 "${work}/err")"; fi
"$o2" apply -f "$crds" --crd --dry-run >"${work}/plan.out" 2>"${work}/err" || true
ours_only "${work}/plan.out"
check "apply of the export (every object is the run's)" "$o2" apply -f "$crds" --crd
ours_only "${work}/out"
if grep -qE '^(created|updated)' "${work}/out"; then bad "apply of the export wrote: $(grep -E '^(created|updated)' "${work}/out")"; else ok "apply of the export left every object unchanged"; fi

check "alert get -o crd" "$o2" alert get "${P}_alert_crd" -o crd
sed -E 's/^  description: .*/  description: o2 e2e apply v3, never fires/' "${work}/out" >"${work}/alert-v3.yaml"
crd_folder_before="$(jq -r '.folder_name' <<<"$(alert_json "${P}_alert_crd" || echo null)")"
rc=0; "$o2" diff -f "${work}/alert-v3.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
ours_only "${work}/out"
if [[ $rc -eq 1 ]] && grep -q "spec.description: server" "${work}/out"; then ok "diff of a changed description: exit 1, names the field"; else bad "diff: rc=${rc} $(cat "${work}/out")"; fi
"$o2" apply -f "${work}/alert-v3.yaml" --crd --dry-run >"${work}/out" 2>"${work}/err" || true
ours_only "${work}/out"
if grep -q "^would update alert/${P}_alert_crd" "${work}/out"; then ok "apply --dry-run lists the update"; else bad "apply --dry-run: $(cat "${work}/out")"; fi
check "apply the changed alert" "$o2" apply -f "${work}/alert-v3.yaml" --crd
ours_only "${work}/out"
a_v3="$(alert_json "${P}_alert_crd" || true)"
if jq -e --arg id "$crd_id" --arg f "$crd_folder_before" '.alert_id == $id and .folder_name == $f and .enabled == false and .description == "o2 e2e apply v3, never fires"' <<<"${a_v3:-null}" >/dev/null; then
  ok "apply updated the alert in place: same ID and folder, still disabled"
else
  bad "alert after apply: $(jq -c '{alert_id,folder_name,enabled,description}' <<<"${a_v3:-null}")"
fi
check "diff after apply: exit 0" "$o2" diff -f "${work}/alert-v3.yaml" --crd
check "apply again" "$o2" apply -f "${work}/alert-v3.yaml" --crd
if grep -q "^unchanged alert/${P}_alert_crd" "${work}/out"; then ok "a second apply changes nothing"; else bad "second apply: $(cat "${work}/out")"; fi

# Round trips on the run's objects: export one, delete it, recreate it from the export, compare.
roundtrip() {
  local what="$1" name="$2" file="${work}/rt-${1}.yaml"
  guard "$name" || exit 1
  if "$o2" get "$what" "$name" -o crd >"$file" 2>"${work}/err" && "$o2" delete "$what" "$name" >/dev/null 2>>"${work}/err" &&
    "$o2" create "$what" -f "$file" --crd >/dev/null 2>>"${work}/err" && "$o2" diff -f "$file" --crd >"${work}/out" 2>>"${work}/err"; then
    ok "${what} ${name}: get -o crd, delete, create --crd, diff: no differences"
  else
    bad "${what} ${name} round trip: $(tail -n 3 "${work}/out") $(tail -n 2 "${work}/err")"
  fi
}
roundtrip pipeline "${P}_pipe_crd"
server "the recreated pipeline is disabled" ".list | map(select(.name == \"${P}_pipe_crd\"))[0].enabled == false" "/api/${org}/pipelines"
roundtrip alert "${P}_alert_raw"
a_rt="$(alert_json "${P}_alert_raw" || true)"
if jq -e --arg f "${P}_alerts_b" '.enabled == false and .folder_name == $f' <<<"${a_rt:-null}" >/dev/null; then ok "the recreated alert is disabled, in ${P}_alerts_b"; else bad "recreated alert: $(jq -c '{enabled,folder_name}' <<<"${a_rt:-null}")"; fi
fails "create from an export with a header placeholder is refused before any request" "still holds REDACTED_BY_O2_EXPORT" "$o2" create destination -f "$dst_file" --crd
render dashboard.yaml dash-rt.yaml rt "${P}_dash_a"
check "dashboard for the export round trip" "$o2" create dashboard -f "${work}/dash-rt.yaml" --crd
check "export the run's dashboards (--folder)" "$o2" export --kind dashboard --folder "${P}_dash_a" --name-prefix "$P" --dir "${work}/dash-crds"
dash_file="$(find "${work}/dash-crds/dashboards" -name '*.yaml' | head -1)"
check "diff of the exported dashboard: exit 0" "$o2" diff -f "${dash_file:-/nonexistent}" --crd
ours_only "${work}/out"
rt_id="$("$o2" list dashboard --folder "${P}_dash_a" -o json 2>/dev/null | jq -r --arg t "${P}_dash_crd" '.[]? | select(.title == $t) | .dashboard_id' | head -1)"
check "dashboard delete (export round trip)" "$o2" delete dashboard "$rt_id"
check "dashboard create from the export" "$o2" create dashboard -f "$dash_file" --crd
check "diff of the recreated dashboard: exit 0" "$o2" diff -f "$dash_file" --crd
rt_id="$("$o2" list dashboard --folder "${P}_dash_a" -o json 2>/dev/null | jq -r --arg t "${P}_dash_crd" '.[]? | select(.title == $t) | .dashboard_id' | head -1)"
check "dashboard delete (recreated)" "$o2" delete dashboard "$rt_id"
check "raw apply of the run's function" "$o2" apply -f "${work}/fn.json"
ours_only "${work}/out"
check "raw diff after apply: exit 0" "$o2" diff -f "${work}/fn.json"
rc=0; "$o2" diff -f "${work}/no-such-file.yaml" --crd >/dev/null 2>&1 || rc=$?
if [[ $rc -eq 2 ]]; then ok "diff of a missing file exits 2"; else bad "diff of a missing file exited ${rc}"; fi
check "--max-retries 2 still lists" "$o2" list template --max-retries 2
fails "--max-retries out of range" "from 0 to 100" "$o2" list template --max-retries 101

echo "--- CLI deletes"
check "delete pipeline (raw)" "$o2" delete pipeline "${P}_pipe_raw"
check "delete pipeline (by file)" "$o2" delete pipeline -f "${work}/pipe2.yaml"
check "delete alert (raw)" "$o2" delete alert "${P}_alert_raw"
check "delete alert (by ID)" "$o2" alert delete "$crd_id"
check "delete alert (imported)" "$o2" delete alert "${P}_prom"
check "delete function (raw)" "$o2" delete function "${P}_fn_raw"
check "delete function (CRD)" "$o2" function delete "${P}_fn_crd"
check "delete destination (raw)" "$o2" delete destination "${P}_dst_raw"
check "delete destination (by file)" "$o2" delete destination -f "${work}/dst2.yaml"
check "delete template (raw)" "$o2" delete template "${P}_tpl_raw"
check "delete template (CRD)" "$o2" template delete "${P}_tpl_crd"
check "delete saved view (by name)" "$o2" saved-view delete "${P}_view_raw"
check "delete saved view (by ID)" "$o2" saved-view delete "$(api GET "/api/${org}/savedviews" | jq -r --arg n "${P}_view_crd" '.views[]? | select(.view_name == $n) | .view_id')"
for s in "${P}_stream_cli" "${P}_stream_crd"; do
  guard "$s" || exit 1
  check "stream delete --yes (${s})" "$o2" stream delete "$s" --yes
done

# Enterprise kinds: the full lifecycle on Cloud and Enterprise, the EnterpriseRequired refusal on open source.
# shellcheck source=test/e2e/remote-enterprise.sh
source "${here}/remote-enterprise.sh"

for hook in "${here}"/remote.d/*.sh; do
  [[ -e "$hook" ]] || continue
  echo "--- hook $(basename "$hook")"
  # shellcheck source=/dev/null
  source "$hook"
done
