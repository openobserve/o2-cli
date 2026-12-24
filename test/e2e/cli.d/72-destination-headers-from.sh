# A Destination's headersFrom takes its value only from a labelled Secret document of the files, and never prints it.
# Sourced by cli.sh (see README.md).

echo "--- destination headersFrom: values from Secret documents"
hf_tpl="cli_hf_tpl_${RANDOM}"
hf_dest="cli_hf_dest_${RANDOM}"
hf_one="h1$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
hf_two="h2$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
printf '{"name": "%s", "type": "http", "title": "", "body": "{}"}\n' "$hf_tpl" >"${work}/hf-tpl.json"
check "headersFrom: template create" "$o2" template create -f "${work}/hf-tpl.json"
# hf_file VALUE LABEL [SECRET]: a Secret (labelled when LABEL is "true", left out when SECRET is "none") and the Destination
hf_file() {
  if [[ "${3:-}" != none ]]; then
    printf 'apiVersion: v1\nkind: Secret\nmetadata:\n  name: cli-hf-auth\n  namespace: cli\n'
    [[ "$2" == true ]] && printf '  labels:\n    openobserve.ai/destination-headers: "true"\n'
    printf 'stringData:\n  token: %s\n  second: s-%s\n---\n' "$1" "$hf_one"
  fi
  printf 'apiVersion: openobserve.ai/v1alpha1\nkind: Destination\nmetadata:\n  name: cli-hf\n  namespace: cli\nspec:\n'
  printf '  name: %s\n  type: http\n  url: https://example.com/hf\n  method: post\n  template: %s\n' "$hf_dest" "$hf_tpl"
  printf '  headers:\n    Content-Type: application/json\n'
  printf '  headersFrom:\n    - name: X-Api-Key\n      valueFrom: {name: cli-hf-auth, key: token}\n'
  printf '    - name: X-Second\n      valueFrom: {name: cli-hf-auth, key: second}\n'
}
: >"${work}/hf-all"
hfrun() { local rc=0; "$@" >"${work}/out" 2>"${work}/err" || rc=$?; cat "${work}/out" "${work}/err" >>"${work}/hf-all"; return $rc; }
hf_stored() { api "/api/default/alerts/destinations/${hf_dest}" | jq -r '.headers["X-Api-Key"] // empty'; }
hf_second() { api "/api/default/alerts/destinations/${hf_dest}" | jq -r '.headers["X-Second"] // empty'; }
hf_file "$hf_one" true >"${work}/hf-one.yaml"
hf_file "$hf_two" true >"${work}/hf-two.yaml"
hf_file "$hf_two" false >"${work}/hf-unlabelled.yaml"
hf_file "$hf_two" true none >"${work}/hf-nosecret.yaml"
rc=0; hfrun "$o2" apply -f "${work}/hf-one.yaml" --crd || rc=$?
if [[ $rc -eq 0 ]] && grep -q "^created destination/${hf_dest}$" "${work}/out" && [[ "$(hf_stored)" == "$hf_one" && "$(hf_second)" == "s-${hf_one}" ]]; then
  ok "apply creates the destination with both of the Secret's header values"
else
  bad "headersFrom apply: rc=${rc} $(cat "${work}/out" "${work}/err")"
fi
rc=0; hfrun "$o2" diff -f "${work}/hf-one.yaml" --crd || rc=$?
if [[ $rc -eq 0 ]] && grep -q "^destination/${hf_dest}: no differences$" "${work}/out"; then ok "diff compares the resolved header"; else bad "headersFrom diff: rc=${rc} $(cat "${work}/out" "${work}/err")"; fi
rc=0; hfrun "$o2" diff -f "${work}/hf-two.yaml" --crd || rc=$?
if [[ $rc -eq 1 ]] && grep -q "spec.headers.X-Api-Key: differs (secret, not shown)" "${work}/out"; then
  ok "diff of a rotated Secret names the header without its value"
else
  bad "rotated diff: rc=${rc} $(cat "${work}/out" "${work}/err")"
fi
for refused in unlabelled nosecret; do
  rc=0; hfrun "$o2" apply -f "${work}/hf-${refused}.yaml" --crd || rc=$?
  if [[ $rc -ne 0 ]] && [[ "$(hf_stored)" == "$hf_one" ]]; then ok "apply refuses the ${refused} file and keeps the stored value"; else bad "${refused} apply: rc=${rc} $(cat "${work}/err")"; fi
done
rc=0; hfrun "$o2" destination update -f "${work}/hf-two.yaml" --crd || rc=$?
if [[ $rc -ne 0 ]] && grep -q "apply it with: o2 apply -f ${work}/hf-two.yaml --crd" "${work}/err" && [[ "$(hf_stored)" == "$hf_one" ]]; then
  ok "destination update --crd refuses headersFrom and points to apply"
else
  bad "headersFrom update: rc=${rc} $(cat "${work}/err")"
fi
rc=0; hfrun "$o2" apply -f "${work}/hf-two.yaml" --crd || rc=$?
if [[ $rc -eq 0 ]] && [[ "$(hf_stored)" == "$hf_two" ]]; then ok "apply writes the rotated value"; else bad "headersFrom rotation: rc=${rc} $(cat "${work}/err")"; fi
if ! grep -qF -e "$hf_one" -e "$hf_two" "${work}/hf-all"; then ok "no headersFrom output held a header value"; else bad "a headersFrom value was printed"; fi
check "headersFrom: destination delete" "$o2" delete destination "$hf_dest"
check "headersFrom: template delete" "$o2" delete template "$hf_tpl"
