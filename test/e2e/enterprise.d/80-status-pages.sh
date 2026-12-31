# Status pages on Enterprise, read-only in the CLI: a password page with a logo, and a custom domain claim in proxy TLS
# mode, made through the raw API on this throwaway server, are listed, read and exported; an export keeps the page a
# password page, apply and diff skip both kinds with a warning, verify keeps the claim pending, and the raw API removes both.
# Sourced by enterprise.sh (see README.md). The account reaches curl as a config on stdin and the page password as a
# request body through a pipe, both built by shell builtins, so neither is in any process's arguments or in a file.

echo "--- status pages and custom domains (read-only in the CLI)"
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
  sprun "$@" || rc=$?
  if [[ $rc -eq $want && "$(grep -c "skipped ${kind} [^ ]*: status pages are managed by the o2-k8s-operator; the o2 CLI reads them only$" "${work}/err")" == 1 ]] &&
    grep -q -- "$pattern" "${work}/out" "${work}/err"; then
    ok "$what"
  else
    bad "${what}: rc=${rc} $(head -c 300 "${work}/out") $(head -n 3 "${work}/err")"
  fi
}

sp_code="$(sp_api GET /api/default/status_pages)"
# Only a missing route means the feature is off; any other answer is a failure, not a skip.
if [[ "$sp_code" == 404 ]]; then
  echo "skip    status pages: the server answered 404 (synthetics off, or older than v1.1.0)"
elif [[ "$sp_code" != 200 ]]; then
  bad "status pages: the list route answered HTTP ${sp_code}"
else
  sp_name="ent_sp_${RANDOM}"
  sp_pw="sp$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
  sp_id=""
  sp_code="$(sp_api POST /api/default/status_pages <(printf '{"name": "%s", "description": "e2e"}' "$sp_name"))"
  [[ "$sp_code" == 2* ]] && sp_id="$(jq -r '.id // empty' "${work}/sp.api" 2>/dev/null || true)"
  if [[ ! "$sp_id" =~ ^[A-Za-z0-9_-]+$ ]]; then
    bad "status page create through the raw API: HTTP ${sp_code}"
  else
    sp_code="$(sp_api PUT "/api/default/status_pages/${sp_id}/components" <(printf '{"components": [{"name": "API", "check_ids": []}]}'))"
    [[ "$sp_code" == 2* ]] || bad "status page components through the raw API: HTTP ${sp_code}"
    # The reply to the write that carries the password is never kept; only its status is used.
    sp_code="$(SP_OUT=/dev/null sp_api PUT "/api/default/status_pages/${sp_id}" \
      <(printf '{"visibility": 2, "password": "%s", "brand_name": "E2E", "logo_img": "aGVsbG8="}' "$sp_pw"))"
    [[ "$sp_code" == 2* ]] || bad "status page password through the raw API: HTTP ${sp_code}"
    : >"${work}/sp-all"
    sprun() { local rc=0; "$@" >"${work}/out" 2>"${work}/err" || rc=$?; cat "${work}/out" "${work}/err" >>"${work}/sp-all"; return $rc; }
    if sprun "$o2" status-page list -o json && jq -e --arg id "$sp_id" '[.[] | select(.id == $id)] | length == 1 and .[0].visibility == 2 and .[0].password_set == true' \
      "${work}/out" >/dev/null; then
      ok "status page list: a password page with a password set"
    else
      bad "status page list: $(cat "${work}/err")"
    fi
    sprun "$o2" status-page get "$sp_name" || true
    if grep -q "Password:    (set)" "${work}/out" && grep -q "Visibility:  password" "${work}/out"; then
      ok "status page get shows only that a password is set"
    else
      bad "status page get: $(cat "${work}/out" "${work}/err")"
    fi
    sp_rc=0
    sprun "$o2" status-page get "$sp_id" -o crd || sp_rc=$?
    cp "${work}/out" "${work}/sp.yaml"
    if [[ $sp_rc -eq 0 ]] && grep -q "visibility: password" "${work}/sp.yaml" && ! grep -q "visibility: public" "${work}/sp.yaml" &&
      grep -qE "name: ${sp_name//_/-}-[0-9a-f]{8}-password$" "${work}/sp.yaml" && grep -q "logoImage: aGVsbG8=" "${work}/sp.yaml"; then
      ok "get -o crd keeps the password page a password page and names its Secret"
    else
      bad "the CRD of a password page: rc=${sp_rc} $(cat "${work}/sp.yaml" "${work}/err")"
    fi
    sp_rc=0
    sprun "$o2" export --kind status-page --name-prefix "$sp_name" || sp_rc=$?
    if [[ $sp_rc -eq 0 ]] && grep -q "^kind: StatusPage$" "${work}/out" && grep -q "visibility: password" "${work}/out" && ! grep -q "visibility: public" "${work}/out"; then
      ok "export keeps the password page a password page"
    else
      bad "export of a password page: rc=${sp_rc} $(cat "${work}/err")"
    fi
    sp_skips "apply skips a password StatusPage and writes nothing" 1 StatusPage "nothing to apply" "$o2" apply -f "${work}/sp.yaml" --crd
    sp_skips "diff skips a password StatusPage" 2 StatusPage "nothing to apply" "$o2" diff -f "${work}/sp.yaml" --crd

    sp_host="ent-sp-${RANDOM}.o2e2e.invalid"
    sp_dom=""
    sp_code="$(sp_api POST "/api/default/status_pages/${sp_id}/domains" <(printf '{"domain": "%s"}' "$sp_host"))"
    [[ "$sp_code" == 2* ]] && sp_dom="$(jq -r '.id // empty' "${work}/sp.api" 2>/dev/null || true)"
    # This fixture is Enterprise with ZO_STATUS_PAGE_DOMAIN_TLS set, so only the server's own "not enabled" answer skips.
    if [[ "$sp_code" == 400 ]] && jq -se 'length == 1 and (.[0].message | type == "string" and test("^(validation: )?custom domains are not enabled on this installation\\.?$"; "i"))' "${work}/sp.api" >/dev/null 2>&1; then
      echo "skip    custom domains: the claim through the raw API answered HTTP 400, custom domains not enabled on this installation"
    elif [[ "$sp_code" == 400 || "$sp_code" == 403 ]]; then
      bad "custom domain claim through the raw API: HTTP ${sp_code} on the Enterprise fixture, an unexpected edition or request refusal"
    elif [[ ! "$sp_dom" =~ ^[A-Za-z0-9_-]+$ ]]; then
      bad "custom domain claim through the raw API: HTTP ${sp_code}"
    else
      # A missing field reads as null in jq, so each one the check relies on must be there with a value.
      expect "custom domain list: pending, with its record" \
        "[.[] | select(.domain == \"${sp_host}\")] | length == 1 and (.[0] | .id == \"${sp_dom}\" and .verification_state == \"pending\" and .record_type == \"TXT\" and (.record_name | type == \"string\" and test(\"\\\\S\")) and (.record_value | type == \"string\" and test(\"\\\\S\")))" \
        "$o2" status-page domain list "$sp_name"
      expect "custom domain verify: still pending, an .invalid name cannot be proven" \
        ".id == \"${sp_dom}\" and (.verification_state == \"pending\" or .verification_state == \"failed\")" "$o2" status-page domain verify "$sp_dom"
      if "$o2" export --kind status-page,status-page-domain --name-prefix "$sp_name" >"${work}/sp-dom.yaml" 2>"${work}/err" &&
        grep -q "kind: StatusPageDomain" "${work}/sp-dom.yaml" && grep -q "statusPageRef:" "${work}/sp-dom.yaml"; then
        ok "export --kind status-page-domain names the page by statusPageRef"
      else
        bad "domain export: $(cat "${work}/err") $(head -c 400 "${work}/sp-dom.yaml")"
      fi
      # Only the claim is in this file, so the warning can come from nothing but the StatusPageDomain document.
      if sprun "$o2" export --kind status-page-domain --name-prefix "$sp_name" && grep -q "^kind: StatusPageDomain$" "${work}/out" &&
        ! grep -q "^kind: StatusPage$" "${work}/out"; then
        cp "${work}/out" "${work}/sp-dom-only.yaml"
        sp_skips "apply skips a StatusPageDomain document" 1 StatusPageDomain "nothing to apply" "$o2" apply -f "${work}/sp-dom-only.yaml" --crd
      else
        bad "export of the claim alone: $(head -c 400 "${work}/out") $(cat "${work}/err")"
      fi
      # An absence counts only when the read that should show it succeeded and returned the page.
      if ! "$o2" export --name-prefix "$sp_name" >"${work}/plain.yaml" 2>"${work}/err" || ! grep -q "^kind: StatusPage$" "${work}/plain.yaml"; then
        bad "plain export of the page: $(cat "${work}/err")"
      elif grep -q "kind: StatusPageDomain" "${work}/plain.yaml"; then
        bad "a plain export wrote a custom domain claim"
      else
        ok "a plain export leaves custom domain claims out"
      fi
      sp_code="$(sp_api DELETE "/api/default/status_pages/domains/${sp_dom}")"
      if [[ "$sp_code" != 2* ]]; then
        bad "custom domain release through the raw API: HTTP ${sp_code}"
      elif ! "$o2" status-page domain list "$sp_name" -o json >"${work}/out" 2>"${work}/err"; then
        bad "custom domain list after the release: $(cat "${work}/err")"
      elif grep -qF "$sp_host" "${work}/out"; then
        bad "the released claim is still listed: $(cat "${work}/out")"
      else
        ok "the released claim is no longer listed"
      fi
    fi
    if [[ "$(<"${work}/sp-all")" != *"$sp_pw"* ]]; then ok "no status page output held the password"; else bad "a status page command printed the password"; fi
    sp_code="$(sp_api DELETE "/api/default/status_pages/${sp_id}")"
    if [[ "$sp_code" == 2* ]]; then ok "status page delete through the raw API"; else bad "status page delete through the raw API: HTTP ${sp_code}"; fi
    rm -f "${work}/sp-all" "${work}/sp.yaml" "${work}/sp-dom.yaml" "${work}/sp-dom-only.yaml" "${work}/plain.yaml"
  fi
  rm -f "${work}/sp.api"
  unset sp_pw
fi
