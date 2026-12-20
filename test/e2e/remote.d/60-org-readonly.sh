# Organization and platform admin commands on a shared server: reads only, every call with --read-only, nothing exported is printed.
# Sourced by remote.sh (see README.md). A feature the server has off is recorded as SKIP with its reason, a known edition difference as DIFF.

echo "--- org admin (read-only): org settings, calibration, fleet, routing, cipher keys, rate limits, password policy"
# roread WHAT CMD...: the read must succeed, or fail because the feature is off, which is recorded as SKIP
roread() {
  local what="$1"; shift
  local rc=0
  "$@" --read-only -o json >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq 0 ]] && { [[ ! -s "${work}/out" ]] || jq -e . "${work}/out" >/dev/null; }; then
    ok "${what} (read-only)"
    return 0
  fi
  if grep -qE "requires OpenObserve Enterprise|switched off on this OpenObserve server" "${work}/err"; then
    echo "SKIP    ${what}: $(head -n 1 "${work}/err" | cut -c1-200)"
  else
    bad "${what}: rc=${rc} $(head -c 200 "${work}/out") $(head -n 2 "${work}/err" | cut -c1-300)"
  fi
  return 1
}
roread "org-settings get" "$o2" org-settings get || true
roread "alert calibration get" "$o2" alert calibration get || true
roread "fleet list" "$o2" fleet list || true
roread "fleet settings get" "$o2" fleet settings get || true
roread "fleet config list" "$o2" fleet config list || true
if roread "fleet token list" "$o2" fleet token list; then
  if [[ ! -s "${work}/out" ]] || jq -e 'all(.[]; has("token") | not) and all(.[]; (.prefix // "") | length < 20)' "${work}/out" >/dev/null; then
    ok "fleet token list: $( [[ -s "${work}/out" ]] && jq length "${work}/out" || echo 0) tokens, none with its value"
  else
    bad "fleet token list holds a token value"
  fi
fi
roread "oncall routing get" "$o2" oncall routing get || true
if roread "cipher-key list" "$o2" cipher-key list; then
  if [[ ! -s "${work}/out" ]] || jq -e '[.. | objects | (.local?, .access_id?, .access_key?, .password?, .username?, .encrypted_data?) | select(. != null and . != "" and . != "[redacted]")] | length == 0' "${work}/out" >/dev/null; then
    ok "cipher-key list: $( [[ -s "${work}/out" ]] && jq length "${work}/out" || echo 0) keys, every secret field redacted"
  else
    bad "cipher-key list shows a secret value"
  fi
fi
# The password policy and rate limit rules live on _meta, which only root and its admins may use; anyone else gets 401 or 403.
for args in "password-policy get" "ratelimit modules"; do
  rc=0
  # shellcheck disable=SC2086
  "$o2" $args --read-only -o json >"${work}/out" 2>"${work}/err" || rc=$?
  if [[ $rc -eq 0 ]] && jq -e . "${work}/out" >/dev/null; then
    ok "${args} (read-only): readable, so this account is root or an admin of _meta"
  elif grep -qE "answered (401|403)" "${work}/err"; then
    echo "DIFF    ${args}: $(grep -oE "answered (401|403)" "${work}/err") for this account, which is not root or an admin of _meta (expected)"
  elif grep -qE "requires OpenObserve Enterprise|switched off" "${work}/err"; then
    echo "SKIP    ${args}: $(head -n 1 "${work}/err" | cut -c1-200)"
  else
    bad "${args}: rc=${rc} $(head -n 2 "${work}/err" | cut -c1-300)"
  fi
done

echo "--- org admin (read-only): export of the org kinds into the work dir, counted, never printed"
orgx="${work}/org-kinds"
exported=0
for kind in org-settings alert-calibration-config fleet-settings fleet-config fleet oncall-routing-config; do
  rc=0; "$o2" export --read-only --kind "$kind" --dir "$orgx" --config-ref e2e >/dev/null 2>"${work}/err" || rc=$?
  if [[ $rc -eq 0 ]]; then
    exported=$((exported + 1))
  elif grep -qE "requires OpenObserve Enterprise|switched off|are off" "${work}/err"; then
    echo "SKIP    export --kind ${kind}: the feature is off on this server"
  else
    bad "export --kind ${kind}: rc=${rc} $(head -n 1 "${work}/err" | cut -c1-300)"
  fi
done
n_objs="$(find "$orgx" -name '*.yaml' 2>/dev/null | wc -l | tr -d ' ')"
if [[ "$n_objs" -eq 0 ]] || find "$orgx" -name '*.yaml' -print0 | xargs -0 -n1 sh -c 'grep -q "^kind: " "$0"'; then
  ok "export of ${exported} org kinds (read-only): ${n_objs} objects, each a CRD document"
else
  bad "export of the org kinds wrote a file that is not a CRD document"
fi
rm -rf "$orgx"
