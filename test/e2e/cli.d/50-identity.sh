# shellcheck shell=bash
# Identity commands on open source (sourced by cli.sh); objects start with $idp, and tokens and the second org stay because OpenObserve cannot delete them.

idp="cli_id_$(printf '%04x' $((RANDOM % 65536)))"
id_url="http://127.0.0.1:${port}"
id_user="${idp}_u@example.com"
id_sa="${idp}_sa@example.com"
id_sa2="${idp}_sa2@example.com"
printf '%s' 'Idpass#12345' >"${work}/id.pw"
printf '%s' 'Idpass#67890' >"${work}/id2.pw"
chmod 600 "${work}/id.pw" "${work}/id2.pw"

# id_code USER SECRETFILE METHOD PATH [BODY]: the HTTP status of a request signed in as USER with the secret in the file
id_code() {
  local args=(-s -o /dev/null -w '%{http_code}' -K - -X "$3" "${id_url}$4")
  [[ -n "${5:-}" ]] && args+=(-H 'Content-Type: application/json' -d "$5")
  printf 'user = "%s:%s"\n' "$1" "$(cat "$2")" | curl "${args[@]}"
}
# id_secret_clean FILE: the secret in FILE is on neither stdout nor stderr of the last command
id_secret_clean() {
  if ! grep -qF -- "$(cat "$1")" "${work}/out" "${work}/err"; then ok "$2: the secret is not printed"; else bad "$2: the secret was printed"; fi
}
id_mode600() {
  if [[ -n "$(find "$1" -perm 600 2>/dev/null)" ]]; then ok "$2 has mode 0600"; else bad "$2 is not mode 0600"; fi
}

echo "--- identity: refusals send nothing"
fails "user create without --yes" "pass --yes to confirm" "$o2" user create --email "$id_user" --role admin --password-file "${work}/id.pw"
fails "user create --password is refused" "never taken from a flag" "$o2" user create --email "$id_user" --role admin --password 'Idpass#12345' --yes
if grep -q 'Idpass' "${work}/err"; then bad "the refused password was echoed"; else ok "the refused password is not echoed"; fi
fails "a role the server does not offer" "not a built-in role this server offers" "$o2" user create --email "$id_user" --role viewer --password-file "${work}/id.pw" --yes
fails "custom roles need Enterprise" "requires OpenObserve Enterprise" "$o2" user create --email "$id_user" --role admin --custom-role readers --password-file "${work}/id.pw" --yes
fails "--read-only blocks a create" "--read-only: refusing POST" "$o2" --read-only service-account create --email "$id_sa" --yes
fails "ingestion-token create without --yes" "pass --yes to confirm" "$o2" ingestion-token create --name "${idp}_tok"
if ! api /api/default/users | jq -e --arg e "$id_user" --arg s "$id_sa" '[.data[].email] | index($e) or index($s)' >/dev/null &&
  ! api /api/default/ingestion-tokens | jq -e --arg n "${idp}_tok" '[.data[].name] | index($n)' >/dev/null; then
  ok "the refused commands created nothing"
else
  bad "a refused command created something"
fi

echo "--- identity: users"
expect "user roles lists admin" '[.[].value] | index("admin")' "$o2" user roles
check "user create --password-file" "$o2" user create --email "${idp}_U@example.com" --first-name Id --role admin --password-file "${work}/id.pw" --yes
id_secret_clean "${work}/id.pw" "user create"
expect "user list has the user, lowercased, and no token field" "([.[] | select(.email == \"${id_user}\")] | length == 1) and ([.[] | has(\"token\")] | any | not)" "$o2" user list
if [[ "$(id_code "$id_user" "${work}/id.pw" GET /api/default/streams)" == 200 ]]; then ok "the user signs in with the password from the file"; else bad "the new user cannot sign in"; fi
check "user update --first-name" "$o2" user update "$id_user" --first-name Renamed --yes
expect "user get shows the new name" '.first_name == "Renamed" and .role == "admin"' "$o2" user get "$id_user"
check "user update --password-stdin" "$o2" user update "$id_user" --password-stdin --yes <"${work}/id2.pw"
if [[ "$(id_code "$id_user" "${work}/id2.pw" GET /api/default/streams)" == 200 && "$(id_code "$id_user" "${work}/id.pw" GET /api/default/streams)" == 401 ]]; then
  ok "the new password works and the old one is refused"
else
  bad "password change did not take"
fi
check "organization create (second org)" "$o2" organization create "${idp}_org"
id_org2="$(api /api/organizations | jq -r --arg n "${idp}_org" '.data[] | select(.name == $n) | .identifier')"
check "user add-to-org" "$o2" user add-to-org "$id_user" "${idp}_org" --role admin --yes
if api "/api/${id_org2}/users" | jq -e --arg e "$id_user" '[.data[].email] | index($e)' >/dev/null; then ok "the user is a member of the second org"; else bad "add-to-org did not add the user"; fi
fails "add-to-org again says it is a member" "already a member" "$o2" user add-to-org "$id_user" "${idp}_org" --role admin --yes
check "user delete in the second org" "$o2" --org "${idp}_org" user delete "$id_user" --yes
check "user delete" "$o2" user delete "$id_user" --yes
if ! api /api/default/users | jq -e --arg e "$id_user" '[.data[].email] | index($e)' >/dev/null &&
  ! api "/api/${id_org2}/users" | jq -e --arg e "$id_user" '[.data[].email] | index($e)' >/dev/null; then
  ok "the user is gone from both orgs"
else
  bad "the user is still listed"
fi
fails "delete of a missing user" "not found" "$o2" user delete "$id_user" --yes
fails "delete of the CLI's own account needs --self" "--self" "$o2" user delete "$user" --yes

echo "--- identity: service accounts"
check "service-account create --token-file" "$o2" service-account create --email "$id_sa" --first-name Bot --token-file "${work}/sa1.token" --yes
id_secret_clean "${work}/sa1.token" "service-account create"
id_mode600 "${work}/sa1.token" "the token file"
if [[ "$(id_code "$id_sa" "${work}/sa1.token" GET /api/default/streams)" == 200 ]]; then ok "the API answers 200 to the new token"; else bad "the new token is refused"; fi
expect "service-account list has no token field" "([.[] | select(.email == \"${id_sa}\")] | length == 1) and ([.[] | has(\"token\")] | any | not)" "$o2" service-account list
check "service-account get" "$o2" service-account get "$id_sa"
id_secret_clean "${work}/sa1.token" "service-account get"
# Newer servers list a service account's token masked; then get --show-token must refuse rather than print the mask.
if id_shown="$("$o2" service-account get "$id_sa" --show-token 2>"${work}/err")"; then
  if [[ "$id_shown" == "$(cat "${work}/sa1.token")" ]]; then ok "get --show-token prints the token"; else bad "get --show-token printed something else"; fi
elif grep -q "lists only a masked token" "${work}/err"; then
  ok "get --show-token refuses the masked token the server lists"
else
  bad "get --show-token: $(head -n 2 "${work}/err")"
fi
unset id_shown
fails "rotate-token without a place for the token" "so the new one is not lost" "$o2" service-account rotate-token "$id_sa" --yes
check "service-account rotate-token --token-file" "$o2" service-account rotate-token "$id_sa" --token-file "${work}/sa2.token" --yes
if [[ "$(id_code "$id_sa" "${work}/sa1.token" GET /api/default/streams)" == 401 && "$(id_code "$id_sa" "${work}/sa2.token" GET /api/default/streams)" == 200 ]]; then
  ok "after rotation the old token gets 401 and the new one 200"
else
  bad "rotation: old $(id_code "$id_sa" "${work}/sa1.token" GET /api/default/streams), new $(id_code "$id_sa" "${work}/sa2.token" GET /api/default/streams)"
fi
check "service-account rotate-token --secret-yaml" "$o2" service-account rotate-token "$id_sa" --secret-yaml "${work}/sa-secret.yaml" --secret-namespace obs --yes
id_mode600 "${work}/sa-secret.yaml" "the Secret manifest"
sed -n 's/^  token: //p' "${work}/sa-secret.yaml" >"${work}/sa3.token"
if grep -q '^kind: Secret' "${work}/sa-secret.yaml" && grep -q "^  username: ${id_sa}" "${work}/sa-secret.yaml" && [[ "$(id_code "$id_sa" "${work}/sa3.token" GET /api/default/streams)" == 200 ]]; then
  ok "the Secret holds username and a working token"
else
  bad "the Secret manifest"
fi
check "service-account update --first-name" "$o2" service-account update "$id_sa" --first-name Renamed --yes
expect "service-account get shows the new name" '.first_name == "Renamed"' "$o2" service-account get "$id_sa"
fails "service-account custom roles need Enterprise" "requires OpenObserve Enterprise" "$o2" service-account update "$id_sa" --custom-role readers --yes
check "service-account delete" "$o2" service-account delete "$id_sa" --yes
if [[ "$(id_code "$id_sa" "${work}/sa3.token" GET /api/default/streams)" == 401 ]]; then ok "the deleted account's token gets 401"; else bad "the deleted account's token still works"; fi

echo "--- identity: ingestion tokens"
check "ingestion-token create --token-file" "$o2" ingestion-token create --name "${idp}_tok" --description "cli e2e" --token-file "${work}/it.token" --yes
id_secret_clean "${work}/it.token" "ingestion-token create"
expect "ingestion-token list masks every token" "([.[] | select(.name == \"${idp}_tok\") | .token] == [\"****$(tr -d "\n" <"${work}/it.token" | tail -c 4)\"]) and ([.[].token | startswith(\"****\")] | all)" "$o2" ingestion-token list
id_body='[{"level":"info","message":"cli identity e2e"}]'
if [[ "$(id_code ingest "${work}/it.token" POST "/api/default/${idp}_logs/_json" "$id_body")" == 200 ]]; then ok "ingest with the token answers 200"; else bad "ingest with the new token was refused"; fi
check "ingestion-token disable" "$o2" ingestion-token disable "${idp}_tok" --yes
if [[ "$(id_code ingest "${work}/it.token" POST "/api/default/${idp}_logs/_json" "$id_body")" == 401 ]]; then ok "ingest with the disabled token is refused (401)"; else bad "the disabled token still ingests"; fi
check "ingestion-token enable" "$o2" ingestion-token enable "${idp}_tok" --yes
if [[ "$(id_code ingest "${work}/it.token" POST "/api/default/${idp}_logs/_json" "$id_body")" == 200 ]]; then ok "ingest works again after enable"; else bad "the re-enabled token is refused"; fi
fails "a token name can never be reused" "can never be reused" "$o2" ingestion-token create --name "${idp}_tok" --yes
if [[ "$("$o2" ingestion-token get "${idp}_tok" --show-token 2>/dev/null)" == "$(cat "${work}/it.token")" ]]; then ok "get --show-token prints the token"; else bad "get --show-token"; fi

echo "--- identity: export, edit, apply and diff"
check "service-account for the round trip" "$o2" service-account create --email "$id_sa2" --first-name Bot --yes
check "export --kind ingestion-token,service-account" "$o2" export --kind ingestion-token,service-account --name-prefix "$idp" --dir "${work}/id-crds"
if [[ "$(find "${work}/id-crds" -name '*.yaml' | wc -l | tr -d ' ')" == 2 ]] && ! grep -rqF -- "$(cat "${work}/it.token")" "${work}/id-crds"; then
  ok "the export has the token and the account, and no token value"
else
  bad "export: $(find "${work}/id-crds" -name '*.yaml' | wc -l) files"
fi
sed -i.bak 's/firstName: Bot/firstName: Edited/' "${work}/id-crds/service-accounts/"*.yaml
sed -i.bak 's/enabled: true/enabled: false/' "${work}/id-crds/ingestion-tokens/"*.yaml
rm -f "${work}/id-crds/"*/*.bak
fails "apply of org-wide kinds needs --yes and names them" "service-account/${id_sa2} changes the whole organization; pass --yes" "$o2" apply -f "${work}/id-crds" --crd
check "apply --yes" "$o2" apply -f "${work}/id-crds" --crd --yes
check "diff after apply shows no differences" "$o2" diff -f "${work}/id-crds" --crd
if api /api/default/service_accounts | jq -e --arg e "$id_sa2" '.data[] | select(.email == $e) | .first_name == "Edited"' >/dev/null &&
  api /api/default/ingestion-tokens | jq -e --arg n "${idp}_tok" '.data[] | select(.name == $n) | .enabled == false' >/dev/null; then
  ok "the server has the edited name and the disabled token"
else
  bad "apply did not reach the server"
fi
check "service-account delete (round trip)" "$o2" service-account delete "$id_sa2" --yes

echo "--- identity: roles and groups need Enterprise"
fails "role list" "requires OpenObserve Enterprise" "$o2" role list
fails "role create" "requires OpenObserve Enterprise" "$o2" role create "${idp}_role" --permission stream=AllowGet --yes
fails "group list" "requires OpenObserve Enterprise" "$o2" group list
fails "group create" "requires OpenObserve Enterprise" "$o2" group create "${idp}_group" --yes
fails "resources list" "requires OpenObserve Enterprise" "$o2" resources list
fails "export --kind role" "requires OpenObserve Enterprise" "$o2" export --kind role
fails "a role name the server would rewrite" "only letters, digits and underscores" "$o2" role create "${idp}-role" --yes
