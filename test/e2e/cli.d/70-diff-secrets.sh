# diff and apply --dry-run never print a destination's credentials, in the URL, the headers or an error.
# Sourced by cli.sh (see README.md).

echo "--- diff secrets: destination URL and header credentials stay hidden"
ds_tpl="cli_diffsec_tpl_${RANDOM}"
ds_dest="cli_diffsec_dest_${RANDOM}"
ds_pw="pw$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
ds_hdr="hd$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
ds_new="nw$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
printf '{"name": "%s", "type": "http", "title": "", "body": "{}"}\n' "$ds_tpl" >"${work}/ds-tpl.json"
printf '{"name": "%s", "type": "http", "url": "https://ops:%s@example.com/a", "method": "post", "template": "%s", "headers": {"Authorization": "Bearer %s", "Content-Type": "application/json"}}\n' \
  "$ds_dest" "$ds_pw" "$ds_tpl" "$ds_hdr" >"${work}/ds-dest.json"
check "diff secrets: template create" "$o2" template create -f "${work}/ds-tpl.json"
check "diff secrets: destination create with credentials" "$o2" create destination -f "${work}/ds-dest.json"
: >"${work}/ds-all"
dsrun() { local rc=0; "$@" >"${work}/out" 2>"${work}/err" || rc=$?; cat "${work}/out" "${work}/err" >>"${work}/ds-all"; return $rc; }
dsrun "$o2" get destination "$ds_dest" -o crd || true
cp "${work}/out" "${work}/ds-crd.yaml"
sed -e "s#example.com/a#example.com/b#" -e "s#Authorization: REDACTED_BY_O2_EXPORT.*#Authorization: Bearer ${ds_new}#" \
  -e "/Authorization: Bearer/{p;s#Authorization: .*#X-Extra: ${ds_new}#;}" "${work}/ds-crd.yaml" >"${work}/ds-edit.yaml"
rc=0; dsrun "$o2" diff -f "${work}/ds-edit.yaml" --crd || rc=$?
if [[ $rc -eq 1 ]] && grep -q "spec.headers.Authorization: differs (secret, not shown)" "${work}/out"; then
  ok "diff of an edited destination names the header without its value"
else
  bad "destination diff: rc=${rc} $(cat "${work}/out" "${work}/err")"
fi
dsrun "$o2" apply -f "${work}/ds-edit.yaml" --crd --dry-run || true
if grep -q "^would update destination/${ds_dest}" "${work}/out"; then ok "apply --dry-run of the edit"; else bad "dry run: $(cat "${work}/out" "${work}/err")"; fi
sed -e "s#\"https://ops:${ds_pw}@example.com/a\"#\"https://ops:${ds_new}@example.com/c\"#" -e "s#Bearer ${ds_hdr}#Bearer ${ds_new}#" "${work}/ds-dest.json" >"${work}/ds-raw.json"
rc=0; dsrun "$o2" diff -f "${work}/ds-raw.json" || rc=$?
if [[ $rc -eq 1 ]] && grep -q "url: differs (secret, not shown)" "${work}/out"; then ok "diff of a raw destination hides the URL credential"; else bad "raw diff: rc=${rc} $(cat "${work}/out" "${work}/err")"; fi
if ! grep -qF -e "$ds_pw" -e "$ds_hdr" -e "$ds_new" "${work}/ds-all"; then ok "no diff or dry run output held a destination credential"; else bad "a destination credential was printed"; fi
check "diff secrets: destination delete" "$o2" delete destination "$ds_dest"
check "diff secrets: template delete" "$o2" delete template "$ds_tpl"
