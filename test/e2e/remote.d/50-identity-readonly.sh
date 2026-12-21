# shellcheck shell=bash
# Read-only identity checks (every call --read-only); answers hold colleagues' emails and token fields, so only counts and booleans are printed.

echo "--- identity (read-only)"
idr="${work}/identity-ro"
mkdir -p "$idr"
chmod 700 "$idr"

# idro WHAT FILE CMD...: runs CMD with --read-only, stdout to FILE; on failure the first stderr line is left in ${idr}/err
idro() {
  local out="$2"
  shift 2
  "$@" --read-only >"$out" 2>"${idr}/err"
}
idro_reason() { head -n 1 "${idr}/err" | sed 's/^[^A-Za-z]*Error: //' | cut -c1-160; }

if idro "user list" "${idr}/users.json" "$o2" user list -o json; then
  if n="$(jq 'length' "${idr}/users.json" 2>/dev/null)" && [[ "$n" -gt 0 ]] && jq -e 'all(.[]; has("token") | not)' "${idr}/users.json" >/dev/null; then
    ok "user list -o json parses: ${n} users, no token field"
  else
    bad "user list -o json is empty, unparsable or carries a token field"
  fi
else
  bad "user list: $(idro_reason)"
fi

if idro "service-account list" "${idr}/sa.json" "$o2" service-account list -o json; then
  if [[ ! -s "${idr}/sa.json" ]]; then
    ok "service-account list: none in the organization"
  elif n="$(jq 'length' "${idr}/sa.json" 2>/dev/null)" && jq -e 'all(.[]; ((.token // "") == ""))' "${idr}/sa.json" >/dev/null; then
    ok "service-account list -o json parses: ${n} accounts, no token value"
  else
    bad "service-account list -o json is unparsable or carries a token value"
  fi
else
  bad "service-account list: $(idro_reason)"
fi

id_it=1
if idro "ingestion-token list" "${idr}/it.json" "$o2" ingestion-token list -o json; then
  if [[ ! -s "${idr}/it.json" ]]; then
    ok "ingestion-token list: none in the organization"
  elif n="$(jq 'length' "${idr}/it.json" 2>/dev/null)" && jq -e 'all(.[]; .token == "" or (.token | test("^[*]{4}.{0,4}$")))' "${idr}/it.json" >/dev/null; then
    ok "ingestion-token list -o json parses: ${n} tokens, every value masked"
  else
    bad "ingestion-token list -o json is unparsable or shows an unmasked token"
  fi
else
  # Listing tokens needs Admin or Root in the organization; a narrower account is refused with 403.
  id_it=0
  echo "DIFF    ingestion-token list refused on this ${edition} server: $(idro_reason)"
fi

id_fga=1
for kind in role group; do
  if idro "${kind} list" "${idr}/${kind}.json" "$o2" "$kind" list -o json; then
    n=0
    [[ -s "${idr}/${kind}.json" ]] && n="$(jq 'length' "${idr}/${kind}.json")"
    ok "${kind} list -o json: ${n} ${kind}s"
  else
    id_fga=0
    echo "DIFF    ${kind} list refused on this ${edition} server: $(idro_reason)"
  fi
done

# A kind is exported only where its list answered; an explicit --kind fails on a server that refuses it.
id_kinds="service-account"
[[ "$id_it" == 1 ]] && id_kinds="ingestion-token,${id_kinds}"
[[ "$id_fga" == 1 ]] && id_kinds+=",role,group"
if idro "export" "${idr}/export.out" "$o2" export --kind "$id_kinds" --dir "${idr}/crds"; then
  id_counts=""
  for d in ingestion-tokens service-accounts roles groups; do
    [[ -d "${idr}/crds/${d}" ]] && id_counts+="${d}=$(find "${idr}/crds/${d}" -name '*.yaml' | wc -l | tr -d ' ') "
  done
  # Token-like values: a credential key, an ingestion token's o2oi_ prefix, or a server-masked token.
  if [[ -d "${idr}/crds" ]] && grep -rqE '^[[:space:]]*(token|password|apiToken|tokenValue):|o2oi_|[*]{4}' "${idr}/crds"; then
    bad "export --kind ${id_kinds} wrote a token-like value"
  else
    ok "export --kind ${id_kinds}: ${id_counts:-no objects}, no token-like value"
  fi
else
  bad "export --kind ${id_kinds}: $(idro_reason)"
fi
rm -rf "$idr"
unset idr id_it id_fga id_kinds id_counts n
