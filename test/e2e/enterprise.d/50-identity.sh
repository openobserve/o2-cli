# shellcheck shell=bash
# Identity commands on Enterprise (sourced by enterprise.sh): FeatureDisabled without OpenFGA, then the full lifecycle on a second server with an in-memory OpenFGA.

eid="ent_id_$(printf '%04x' $((RANDOM % 65536)))"
fga_net="o2-cli-e2e-fga-net-$$"
fga_name="o2-cli-e2e-fga-$$"
fga_ent="o2-cli-e2e-entfga-$$"
fga_image="${O2_OPENFGA_IMAGE:-openfga/openfga:latest}"
fga_ent_image="${O2_ENTERPRISE_IMAGE:-public.ecr.aws/zinclabs/openobserve-enterprise:latest}"
# Enterprise refuses passwords shorter than 15 characters.
printf '%s' 'Entidpass#123456' >"${work}/ent-id.pw"
chmod 600 "${work}/ent-id.pw"

ent_fga_cleanup() {
  docker rm -f "$fga_ent" "$fga_name" >/dev/null 2>&1 || true
  docker network rm "$fga_net" >/dev/null 2>&1 || true
}
# The containers must go even if enterprise.sh stops early, so the cleanup runs before its own exit trap.
eval "ent_fga_prev=( $(trap -p EXIT) )"
trap "ent_fga_cleanup; ${ent_fga_prev[2]:-}" EXIT

echo "--- identity (Enterprise without OpenFGA): roles and groups are switched off"
fails "role list" "O2_OPENFGA_ENABLED is not true" "$o2" role list
fails "role create" "O2_OPENFGA_ENABLED is not true" "$o2" role create "${eid}_r" --permission stream=AllowGet --yes
fails "group list" "O2_OPENFGA_ENABLED is not true" "$o2" group list
fails "group create" "O2_OPENFGA_ENABLED is not true" "$o2" group create "${eid}_g" --yes
check "resources list answers without OpenFGA" "$o2" resources list
expect "user roles offers only admin without OpenFGA" '[.[].value] == ["admin"]' "$o2" user roles
check "service-account create" "$o2" service-account create --email "${eid}_sa@example.com" --token-file "${work}/ent-sa.token" --yes
if ! grep -qF -- "$(cat "${work}/ent-sa.token")" "${work}/out" "${work}/err"; then ok "the token is not printed"; else bad "the token was printed"; fi
check "service-account delete" "$o2" service-account delete "${eid}_sa@example.com" --yes

echo "--- identity (Enterprise with OpenFGA)"
fga_skip=""
if ! docker network create "$fga_net" >/dev/null 2>&1; then
  fga_skip="docker network create failed"
elif ! docker run -d --name "$fga_name" --network "$fga_net" "$fga_image" run >/dev/null 2>"${work}/fga.err"; then
  fga_skip="${fga_image} did not start: $(tail -n 1 "${work}/fga.err")"
elif ! docker run -d --name "$fga_ent" --network "$fga_net" -p 127.0.0.1:0:5080 \
  -e ZO_ROOT_USER_EMAIL="$user" -e ZO_ROOT_USER_PASSWORD="$pass" -e ZO_SKIP_SSRF_CHECKS=true \
  -e O2_OPENFGA_ENABLED=true -e O2_OPENFGA_BASE_URL="http://${fga_name}:8080" "$fga_ent_image" >/dev/null 2>"${work}/fga.err"; then
  fga_skip="Enterprise with OpenFGA did not start: $(tail -n 1 "${work}/fga.err")"
fi
fga_port=""
if [[ -z "$fga_skip" ]]; then
  for _ in $(seq 1 120); do
    fga_port="$(docker port "$fga_ent" 5080/tcp 2>/dev/null | head -n1 | sed 's/.*://')" || true
    [[ -n "$fga_port" ]] && curl -fsS "http://127.0.0.1:${fga_port}/healthz" >/dev/null 2>&1 && break
    [[ "$(docker inspect -f '{{.State.Running}}' "$fga_ent" 2>/dev/null)" == true ]] || break
    sleep 1
  done
  if [[ -z "$fga_port" ]] || ! curl -fsS "http://127.0.0.1:${fga_port}/healthz" >/dev/null 2>&1; then
    fga_skip="Enterprise with OpenFGA did not become healthy: $(docker logs --tail 3 "$fga_ent" 2>&1 | tr '\n' ' ' | cut -c1-300)"
  fi
fi

# eo2 runs the CLI against the OpenFGA-backed server; the variables of enterprise.sh stay as they are.
eo2() { OPENOBSERVE_ENDPOINT="http://127.0.0.1:${fga_port}/" "$o2" "$@"; }
eapi() { curl -fsS -u "${user}:${pass}" "http://127.0.0.1:${fga_port}$1"; }

if [[ -n "$fga_skip" ]]; then
  echo "SKIP    roles, groups and resources with OpenFGA: ${fga_skip}"
else
  echo "        OpenFGA-backed Enterprise on port ${fga_port}"
  check "role list on a fresh server" eo2 role list
  expect "resources list has streams" '[.[].key] | index("stream")' eo2 resources list
  expect "user roles offers more than admin with OpenFGA" '[.[].value] | index("viewer")' eo2 user roles
  check "role create with permissions and a user" eo2 role create "${eid}_readers" --permission stream=AllowList --permission "stream:${eid}_logs=AllowGet" --user "$user" --yes
  check "role create (empty)" eo2 role create "${eid}_writers" --yes
  expect "role get has both grants and the user" "(.permissions | length == 2) and (.users == [\"${user}\"])" eo2 role get "${eid}_readers"
  fails "role create of an existing name" "already exists" eo2 role create "${eid}_readers" --yes
  check "role update sends a delta" eo2 role update "${eid}_readers" --add-permission dashboard=AllowGet --remove-permission "stream:${eid}_logs=AllowGet" --remove-user "$user" --yes
  expect "role permissions after the update" '[.[] | .object + "=" + .permission] | sort == ["dashboard:_all_default=AllowGet", "stream:_all_default=AllowList"]' eo2 role permissions "${eid}_readers"
  if [[ "$(eapi "/api/default/roles/${eid}_readers/users" | jq length)" == 0 ]]; then ok "the user was taken off the role"; else bad "role users after --remove-user"; fi
  check "role update of what it already has" eo2 role update "${eid}_readers" --add-permission dashboard=AllowGet --yes
  if grep -q "already matches" "${work}/err"; then ok "an update with nothing new sends nothing"; else bad "an update with nothing new: $(cat "${work}/err")"; fi
  check "group create with a member and a role" eo2 group create "${eid}_sre" --user "$user" --role "${eid}_readers" --yes
  expect "group get" "(.users == [\"${user}\"]) and (.roles == [\"${eid}_readers\"])" eo2 group get "${eid}_sre"
  check "group update sends a delta" eo2 group update "${eid}_sre" --add-role "${eid}_writers" --remove-user "$user" --yes
  expect "group after the update" "(.users == []) and (.roles | sort == [\"${eid}_readers\", \"${eid}_writers\"])" eo2 group get "${eid}_sre"
  check "service-account create with a custom role" eo2 service-account create --email "${eid}_sa@example.com" --first-name Bot --custom-role "${eid}_readers" --token-file "${work}/fga-sa.token" --yes
  expect "service-account get shows the custom role" ".custom_roles == [\"${eid}_readers\"]" eo2 service-account get "${eid}_sa@example.com"
  check "user create with a custom role" eo2 user create --email "${eid}_u@example.com" --role viewer --custom-role "${eid}_writers" --password-file "${work}/ent-id.pw" --yes
  expect "user get shows the custom role" ".role == \"viewer\" and .custom_roles == [\"${eid}_writers\"]" eo2 user get "${eid}_u@example.com"
  check "user update --clear-custom-roles" eo2 user update "${eid}_u@example.com" --clear-custom-roles --yes
  expect "user has no custom role left" '(.custom_roles // []) == []' eo2 user get "${eid}_u@example.com"

  echo "--- identity (OpenFGA): export, edit, apply and diff"
  check "export --kind role,group,service-account" eo2 export --kind role,group,service-account --name-prefix "$eid" --dir "${work}/fga-crds"
  if [[ "$(find "${work}/fga-crds" -name '*.yaml' | wc -l | tr -d ' ')" == 4 ]] && ! grep -rqF -- "$(cat "${work}/fga-sa.token")" "${work}/fga-crds"; then
    ok "the export has two roles, a group and an account, and no token"
  else
    bad "export: $(find "${work}/fga-crds" -name '*.yaml' | wc -l) files"
  fi
  check "diff of the export shows no differences" eo2 diff -f "${work}/fga-crds" --crd
  fga_readers="$(find "${work}/fga-crds/roles" -name '*readers*.yaml' | head -n1)"
  fga_readers_ref="$(sed -n 's/^  name: //p' "$fga_readers" | head -n1)"
  sed -i.bak 's/permission: AllowList/permission: AllowGet/' "$fga_readers"
  sed -i.bak 's/firstName: Bot/firstName: Edited/' "${work}/fga-crds/service-accounts/"*.yaml
  fga_group="$(find "${work}/fga-crds/groups" -name '*.yaml' | head -n1)"
  cat >"$fga_group" <<EOF
apiVersion: openobserve.ai/v1alpha1
kind: OpenObserveGroup
metadata:
  name: ${eid//_/-}-sre
spec:
  configRef: {name: openobserve-account}
  name: ${eid}_sre
  users: ["${user}"]
  roles: ["${eid}_writers"]
  roleRefs: ["${fga_readers_ref}"]
EOF
  rm -f "${work}/fga-crds/"*/*.bak
  fails "apply of org-wide kinds needs --yes" "pass --yes to confirm" eo2 apply -f "${work}/fga-crds" --crd
  check "apply --yes" eo2 apply -f "${work}/fga-crds" --crd --yes
  check "diff after apply shows no differences" eo2 diff -f "${work}/fga-crds" --crd
  expect "the role holds the edited grant" '[.[] | .object + "=" + .permission] | index("stream:_all_default=AllowGet")' eo2 role permissions "${eid}_readers"
  expect "the group's roleRefs resolved and its member came back" "(.users == [\"${user}\"]) and (.roles | sort == [\"${eid}_readers\", \"${eid}_writers\"])" eo2 group get "${eid}_sre"
  expect "the account has the edited name" '.first_name == "Edited"' eo2 service-account get "${eid}_sa@example.com"

  echo "--- identity (OpenFGA): delete"
  check "group delete" eo2 group delete "${eid}_sre" --yes
  check "role delete (readers)" eo2 role delete "${eid}_readers" --yes
  check "role delete (writers)" eo2 role delete "${eid}_writers" --yes
  check "service-account delete" eo2 service-account delete "${eid}_sa@example.com" --yes
  check "user delete" eo2 user delete "${eid}_u@example.com" --yes
  if ! eapi /api/default/roles | jq -e --arg p "$eid" 'map(select(startswith($p))) | length > 0' >/dev/null &&
    ! eapi /api/default/groups | jq -e --arg p "$eid" 'map(select(startswith($p))) | length > 0' >/dev/null; then
    ok "no ${eid} role or group is left"
  else
    bad "roles or groups are left"
  fi
fi
ent_fga_cleanup
if [[ -z "$(docker ps -aq --filter "name=${fga_name}" --filter "name=${fga_ent}")" ]]; then ok "the OpenFGA containers and network are removed"; else bad "OpenFGA containers are left"; fi
