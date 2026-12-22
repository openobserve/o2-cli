# Status pages on open source, read-only in the CLI: a draft page made through the raw API on this throwaway server is
# listed, read and exported, apply and diff skip its CRD and do the rest of the file, and custom domains need Enterprise;
# the raw API deletes it.
# Sourced by cli.sh (see README.md). The account reaches curl as a config on stdin and request bodies through pipes, both
# built by shell builtins, so no credential is in any process's arguments or in a file.

echo "--- status pages (read-only in the CLI)"
# sp_api METHOD PATH [BODY-FILE]: the raw API as the account; prints the HTTP status (000 without a reply), the reply goes to
# ${SP_OUT:-${work}/sp.api}
sp_api() {
  local u="${user//\\/\\\\}" p="${pass//\\/\\\\}"
  local args=(-sS -g -X "$1" -o "${SP_OUT:-${work}/sp.api}" -w '%{http_code}' -K -)
  u="${u//\"/\\\"}"
  p="${p//\"/\\\"}"
  [[ $# -ge 3 ]] && args+=(-H 'Content-Type: application/json' --data-binary "@$3")
  # stdin comes from a process substitution, not a pipe: bash 3.2 closes the body's /dev/fd in a pipeline's commands.
  curl "${args[@]}" "http://127.0.0.1:${port}$2" < <(printf 'user = "%s:%s"\n' "$u" "$p") || true
}

# sp_skips WHAT RC KIND PATTERN CMD...: CMD exits RC, warns once that it skipped a KIND document, and prints PATTERN
sp_skips() {
  local what="$1" want="$2" kind="$3" pattern="$4" rc=0
  shift 4
  "$@" >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq $want && "$(grep -c "skipped ${kind} [^ ]*: status pages are managed by the o2-k8s-operator; the o2 CLI reads them only$" "${work}/err")" == 1 ]] &&
    cat "${work}/out" "${work}/err" | grep -q -- "$pattern"; then
    ok "$what"
  else
    bad "${what}: rc=${rc} $(head -c 300 "${work}/out") $(head -n 3 "${work}/err")"
  fi
}

sp_code="$(sp_api GET /api/default/status_pages)"
# Only a missing route means the feature is off; any other answer is a failure, not a skip.
if [[ "$sp_code" == 404 ]]; then
  echo "skip    status pages: the server answered 404 (synthetics off, or older than v1.1.0)"
  fails "status page list names the cause" "switched off" "$o2" status-page list
elif [[ "$sp_code" != 200 ]]; then
  bad "status pages: the list route answered HTTP ${sp_code}"
else
  sp_name="cli_sp_${RANDOM}"
  sp_id=""
  sp_code="$(sp_api POST /api/default/status_pages <(printf '{"name": "%s", "description": "e2e"}' "$sp_name"))"
  [[ "$sp_code" == 2* ]] && sp_id="$(jq -r '.id // empty' "${work}/sp.api" 2>/dev/null || true)"
  if [[ ! "$sp_id" =~ ^[A-Za-z0-9_-]+$ ]]; then
    bad "status page create through the raw API: HTTP ${sp_code}"
  else
    sp_code="$(sp_api PUT "/api/default/status_pages/${sp_id}/components" <(printf '{"components": [{"name": "API", "check_ids": []}]}'))"
    [[ "$sp_code" == 2* ]] || bad "status page components through the raw API: HTTP ${sp_code}"
    expect "status page list shows the page, a draft without a password" \
      "[.[] | select(.id == \"${sp_id}\")] | length == 1 and .[0].visibility == 0 and .[0].password_set == false" "$o2" status-page list
    expect "status page get: draft, no password, one component" \
      '.visibility == 0 and .password_set == false and ([.components[].name] == ["API"])' "$o2" status-page get "$sp_name"
    if "$o2" status-page get "$sp_id" -o crd >"${work}/sp.yaml" 2>"${work}/err" && grep -q "^kind: StatusPage$" "${work}/sp.yaml" &&
      grep -q "visibility: draft" "${work}/sp.yaml"; then
      ok "status page get -o crd"
    else
      bad "status page get -o crd: $(cat "${work}/err")"
    fi
    if "$o2" export --kind status-page --name-prefix "$sp_name" >"${work}/out" 2>"${work}/err" && grep -q "^kind: StatusPage$" "${work}/out" &&
      grep -q "name: ${sp_name}$" "${work}/out"; then
      ok "export --kind status-page writes the page"
    else
      bad "status page export: $(cat "${work}/err")"
    fi
    sp_skips "apply skips a file of only a StatusPage" 1 StatusPage "nothing to apply" "$o2" apply -f "${work}/sp.yaml" --crd
    sp_skips "diff skips a file of only a StatusPage" 2 StatusPage "nothing to apply" "$o2" diff -f "${work}/sp.yaml" --crd
    # A default export holds status pages next to other kinds, so the rest of such a file is still compared and applied.
    sp_tpl="cli_sp_tpl_${RANDOM}"
    printf '{"name": "%s", "type": "http", "title": "", "body": "{}"}\n' "$sp_tpl" >"${work}/sp-tpl.json"
    if "$o2" template create -f "${work}/sp-tpl.json" >"${work}/out" 2>"${work}/err" && "$o2" get template "$sp_tpl" -o crd >"${work}/sp-tpl.yaml" 2>"${work}/err"; then
      { cat "${work}/sp.yaml"; printf -- '---\n'; cat "${work}/sp-tpl.yaml"; } >"${work}/sp-mixed.yaml"
      sp_skips "diff skips the StatusPage and compares the template next to it" 0 StatusPage "^template/${sp_tpl}: no differences$" \
        "$o2" diff -f "${work}/sp-mixed.yaml" --crd
      sp_skips "apply skips the StatusPage and applies the template next to it" 0 StatusPage "^unchanged template/${sp_tpl}$" \
        "$o2" apply -f "${work}/sp-mixed.yaml" --crd
      expect "the skipped page is unchanged: still a draft" "[.[] | select(.id == \"${sp_id}\")] | length == 1 and .[0].visibility == 0" "$o2" status-page list
      check "status page: template delete" "$o2" delete template "$sp_tpl"
    else
      bad "a template to apply next to the page: $(cat "${work}/err")"
      "$o2" delete template "$sp_tpl" >/dev/null 2>&1 || true
    fi
    rm -f "${work}/sp-tpl.json" "${work}/sp-tpl.yaml" "${work}/sp-mixed.yaml"
    sp_rc=0
    "$o2" status-page domain list "$sp_name" >"${work}/out" 2>"${work}/err" || sp_rc=$?
    if [[ $sp_rc -eq 1 ]] && grep -qE "requires OpenObserve Enterprise|switched off" "${work}/err"; then
      ok "custom domains need Enterprise"
    else
      bad "custom domains on open source: rc=${sp_rc} $(cat "${work}/err")"
    fi
    sp_code="$(sp_api DELETE "/api/default/status_pages/${sp_id}")"
    if [[ "$sp_code" == 2* ]]; then ok "status page delete through the raw API"; else bad "status page delete through the raw API: HTTP ${sp_code}"; fi
    fails "a deleted status page is gone" "not found" "$o2" status-page get "$sp_id"
  fi
  rm -f "${work}/sp.api"
fi
