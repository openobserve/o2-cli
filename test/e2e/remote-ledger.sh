# Sourced by remote.sh: the ledger of the objects this run created, and the teardown that deletes only those.
# An object enters the ledger with its server, org, kind, ID and prefixed name only after the command that created it
# succeeded, the ID taken from that command's own answer; teardown deletes each by that ID, only when a fresh listing shows
# exactly one object with that ID and it still carries the recorded name. Nothing is ever selected for deletion by prefix,
# name or listing, and a missing or unreadable ledger deletes nothing.
# Uses remote.sh's P, org, base, work and its helpers api, ok and bad.

ledger="${work}/ledger.tsv"

# The page list must hold every page, each with its id and name, or the listing fails; total is the server's count of all pages.
status_pages_jq='if (.pages | type) == "array" and (.total | type) == "number" and .total == (.pages | length)
  and all(.pages[]; (.id | type) == "string" and .id != "" and (.name | type) == "string" and .name != "")
  then .pages else error("incomplete status page list") end'

# one_doc FILTER: FILTER applied to exactly one JSON document on stdin; an empty, repeated or unreadable reply fails
one_doc() {
  jq -r -s "if length == 1 then .[0] | (${1}) else error(\"not one JSON document\") end" 2>/dev/null
}

# rows_of PATH LIST ROW: one tab-separated ROW per element of the array LIST of PATH's reply; fails unless LIST is an array
rows_of() {
  local body
  body="$(api GET "$1")" || return 1
  one_doc "(${2}) as \$l | if (\$l | type) == \"array\" then \$l[] | ${3} | @tsv else error(\"no list\") end" <<<"$body"
}

# ledger_rows KIND [PARENT]: "id<TAB>name<TAB>where" for every object of KIND; fails when any listing it needs does not read whole
ledger_rows() {
  local kind="$1" parent="${2:-}" body fid fids rows
  case "$kind" in
    template) rows_of "/api/${org}/alerts/templates" 'if type == "array" then . else .list end' '[.name, .name, ""]' ;;
    destination) rows_of "/api/${org}/alerts/destinations" 'if type == "array" then . else .list end' '[.name, .name, ""]' ;;
    function) rows_of "/api/${org}/functions" '.list' '[.name, .name, ""]' ;;
    alert) rows_of "/api/v2/${org}/alerts" '.list' '[.alert_id, .name, .folder_id]' ;;
    folder_*) rows_of "/api/v2/${org}/folders/${kind#folder_}" '.list' '[.folderId, .name, ""]' ;;
    pipeline) rows_of "/api/${org}/pipelines" '.list' '[.pipeline_id, .name, ""]' ;;
    dashboard)
      fids="$(rows_of "/api/v2/${org}/folders/dashboards" '.list' '[.folderId]')" || return 1
      for fid in $fids; do
        rows="$(rows_of "/api/${org}/dashboards?folder=${fid}" '.dashboards' '[.dashboard_id, .title, ""]')" || return 1
        [[ -z "$rows" ]] || awk -F'\t' -v OFS='\t' -v f="$fid" '{ $3 = f; print }' <<<"$rows"
      done ;;
    saved_view) rows_of "/api/${org}/savedviews" '.views' '[.view_id, .view_name, ""]' ;;
    report) rows_of "/api/v2/${org}/reports" '.' '[.report_id, .name, ""]' ;;
    slo) rows_of "/api/${org}/slos" '.list' '[.id, .name, .folder_id]' ;;
    synthetic) rows_of "/api/${org}/synthetics?page=0&page_size=1000" '.checks' '[.id, .name, .folder_id]' ;;
    status_page)
      body="$(api GET "/api/${org}/status_pages")" || return 1
      one_doc "${status_pages_jq} | .[] | [.id, .name, \"\"] | @tsv" <<<"$body" ;;
    status_page_domain)
      [[ -n "$parent" ]] || return 1
      rows_of "/api/${org}/status_pages/${parent}/domains" '.' '[.id, .domain, ""]' ;;
    stream_*) rows_of "/api/${org}/streams?type=${kind#stream_}&fetchSchema=false" '.list' '[.name, .name, ""]' ;;
    regex_pattern) rows_of "/api/${org}/re_patterns" '.patterns' '[.id, .name, ""]' ;;
    anomaly) rows_of "/api/${org}/anomaly_detection" '.' '[.anomaly_id, .name, ""]' ;;
    downtime) rows_of "/api/v2/${org}/downtimes" '.items' '[.id, .name, .status]' ;;
    oncall_team) rows_of "/api/${org}/oncall/teams" '.' '[.id, .name, ""]' ;;
    ownership_rule) rows_of "/api/${org}/oncall/ownership" '.' '[.id, (.dimensions | [.[]] | sort | join(",")), ""]' ;;
    *) return 1 ;;
  esac
}

# valid_id ID: an object ID or name that is one path segment of letters, digits, _ and -, so it cannot leave its collection
valid_id() {
  [[ "$1" =~ ^[A-Za-z0-9][A-Za-z0-9_-]{0,254}$ ]]
}

# name_is_id KIND: the kinds whose server ID is the name the run gave, so a successful create confirms it
name_is_id() {
  case "$1" in template | destination | function | stream_*) return 0 ;; esac
  return 1
}

# ledger_path KIND ID WHERE: the DELETE path of the object; WHERE is its folder where the API needs one, each part URL-encoded
ledger_path() {
  local kind="$1" id where
  valid_id "$2" || return 0
  id="$(jq -rn --arg v "$2" '$v | @uri')"
  where="$(jq -rn --arg v "$3" '$v | @uri')"
  case "$kind" in
    template) echo "/api/${org}/alerts/templates/${id}" ;;
    destination) echo "/api/${org}/alerts/destinations/${id}" ;;
    function) echo "/api/${org}/functions/${id}" ;;
    alert) echo "/api/v2/${org}/alerts/${id}?folder=${where}" ;;
    folder_*) echo "/api/v2/${org}/folders/${kind#folder_}/${id}" ;;
    pipeline) echo "/api/${org}/pipelines/${id}" ;;
    dashboard) echo "/api/${org}/dashboards/${id}?folder=${where}" ;;
    saved_view) echo "/api/${org}/savedviews/${id}" ;;
    report) echo "/api/v2/${org}/reports/${id}" ;;
    slo) echo "/api/${org}/slos/${id}?folder=${where}" ;;
    synthetic) echo "/api/${org}/synthetics/${id}?folder=${where}" ;;
    status_page) echo "/api/${org}/status_pages/${id}" ;;
    status_page_domain) echo "/api/${org}/status_pages/domains/${id}" ;;
    stream_*) echo "/api/${org}/streams/${id}?type=${kind#stream_}" ;;
    regex_pattern) echo "/api/${org}/re_patterns/${id}" ;;
    anomaly) echo "/api/${org}/anomaly_detection/${id}" ;;
    downtime) echo "/api/v2/${org}/downtimes/${id}" ;;
    oncall_team) echo "/api/${org}/oncall/teams/${id}" ;;
    ownership_rule) echo "/api/${org}/oncall/ownership/${id}" ;;
    incident_integration) echo "/api/v2/${org}/incidents/integrations/${id}" ;;
  esac
}

# run_name KIND NAME: whether NAME is one this run gives objects of KIND; a hostname has the prefix with hyphens for underscores
run_name() {
  case "$1" in
    status_page_domain) [[ "$2" == "${P//_/-}."* ]] ;;
    *) [[ -n "$2" && "$2" == "${P}"* ]] ;;
  esac
}

# record KIND NAME [PARENT] [ID]: adds the run's object NAME of KIND, created by the command that just succeeded, to the ledger.
# ID is the create's own answer, or the name for a kind whose ID is its name. Only kinds whose create the CLI does not yet
# report an ID for yet fall back to the one object of that name a complete listing shows.
record() {
  local kind="$1" name="$2" parent="${3:-}" id="${4:-}" rows tries=0
  if ! run_name "$kind" "$name"; then
    bad "ledger: '${name}' is not a name of this run, so it is not recorded"
    return 0
  fi
  if [[ -n "$parent" ]] && ! valid_id "$parent"; then
    bad "ledger: ${kind} ${name} has a parent that is not an ID, so it is not recorded"
    return 0
  fi
  if [[ -z "$id" ]] && name_is_id "$kind"; then
    id="$name"
  fi
  if [[ -z "$id" && ( "$kind" == status_page || "$kind" == status_page_domain || "$kind" == incident_integration ) ]]; then
    bad "ledger: ${kind} ${name} has no ID from its create, so it is not recorded"
    return 0
  fi
  while [[ -z "$id" ]]; do
    # A stream or a new object may take a moment to be listed.
    if rows="$(ledger_rows "$kind" "$parent")"; then
      id="$(awk -F'\t' -v n="$name" '$2 == n { print $1 }' <<<"$rows")"
      if [[ $(grep -c . <<<"$id") -gt 1 ]]; then
        bad "ledger: ${kind} ${name} is listed more than once, so none is recorded or deleted"
        return 0
      fi
    fi
    tries=$((tries + 1))
    [[ -n "$id" || $tries -ge 5 ]] && break
    sleep 2
  done
  if [[ -z "$id" ]]; then
    bad "ledger: ${kind} ${name} was created but is not listed, so teardown cannot delete it"
    return 0
  fi
  if ! valid_id "$id"; then
    bad "ledger: ${kind} ${name} has an ID that is not one path segment, so it is not recorded"
    return 0
  fi
  # An empty parent is written as -, since read collapses adjacent tabs and would shift the server into its place.
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$kind" "$id" "$org" "$name" "${parent:--}" "$base" >>"$ledger"
}

# recorded KIND NAME [PARENT]: record, only when the last check passed
recorded() {
  [[ "${last_ok:-0}" == 1 ]] && record "$@"
  return 0
}

# ledger_entries: the ledger's latest line per kind and ID, newest first, so objects go before what they were built on; an empty
# field is shown as -, which no ID, org, name or server is, so read keeps every field in its place
ledger_entries() {
  awk -F'\t' -v OFS='\t' '{ for (i = 1; i <= 6; i++) if ($i == "") $i = "-"; key = $1 FS $2; line[key] = $0; at[key] = NR }
    END { for (k in line) print at[k] "\t" line[k] }' "$ledger" |
    sort -t$'\t' -k1,1nr | cut -f2-
}

# ledger_delete KIND ID ORG NAME PARENT SERVER: deletes the object when a fresh listing shows exactly one object with the ID and it is
# still named NAME, on the same server and org; fails when it should retry
ledger_delete() {
  local kind="$1" id="$2" lorg="$3" name="$4" parent="$5" lserver="$6" rows row now where path
  if ! valid_id "$id" || [[ "$lorg" != "$org" || "$lserver" != "$base" ]] || ! run_name "$kind" "$name" ||
    { [[ -n "$parent" ]] && ! valid_id "$parent"; } || [[ -z "$(ledger_path "$kind" "$id" "")" ]]; then
    bad "ledger: a malformed entry for '${name}' (${kind}) is not deleted"
    return 0
  fi
  if [[ "$kind" == incident_integration ]]; then
    # An integration is never listed; its ID came from the create's own answer, and the senders route tells whether it is there.
    api GET "/api/v2/${org}/incidents/integrations/${id}/senders" >/dev/null
    api_status="$(cat "${work}/api.status")"
    [[ "$api_status" == 404 ]] && return 0
    [[ "$api_status" =~ ^2 ]] || { echo "        could not check ${kind} ${name} (HTTP ${api_status}); not deleted"; return 1; }
  else
    if ! rows="$(ledger_rows "$kind" "$parent")"; then
      # A deleted page released its claims, and its claim list answers 404.
      [[ "$kind" == status_page_domain && "$(cat "${work}/api.status")" == 404 ]] && return 0
      echo "        could not list ${kind} to check ${name}; not deleted"
      return 1
    fi
    row="$(awk -F'\t' -v i="$id" '$1 == i' <<<"$rows")"
    [[ -n "$row" ]] || return 0
    # One ID listed twice, under any names, is an inventory no deletion can trust.
    if [[ $(grep -c . <<<"$row") -ne 1 ]]; then
      bad "ledger: ${kind} ${id} is listed more than once, so it is not deleted"
      return 0
    fi
    IFS=$'\t' read -r _ now where <<<"$row"
    if [[ "$now" != "$name" ]]; then
      bad "ledger: ${kind} ${id} is no longer named ${name}, so it is not deleted"
      return 0
    fi
  fi
  if [[ "$kind" == downtime && ( "$where" == active || "$where" == scheduled ) ]]; then
    api POST "/api/v2/${org}/downtimes/${id}/cancel" >/dev/null || true
  fi
  path="$(ledger_path "$kind" "$id" "${where:-}")"
  if api DELETE "$path" >/dev/null; then
    echo "        deleted ${kind} ${name}"
    return 0
  fi
  echo "        could not delete ${kind} ${name} (HTTP $(cat "${work}/api.status"))"
  return 1
}

# ledger_sweep: deletes every object of the ledger still there, newest first, in two passes for what a dependency held back
ledger_sweep() {
  local pass retry kind id lorg name parent lserver
  if [[ ! -f "$ledger" || ! -r "$ledger" ]]; then
    bad "the run's ledger ${ledger} is missing or unreadable, so teardown deletes nothing"
    return 0
  fi
  for pass in 1 2; do
    retry=0
    while IFS=$'\t' read -r kind id lorg name parent lserver; do
      [[ "$parent" == - ]] && parent=""
      ledger_delete "$kind" "$id" "$lorg" "$name" "$parent" "$lserver" || retry=1
    done < <(ledger_entries)
    [[ $retry -eq 0 ]] && break
  done
  return 0
}
