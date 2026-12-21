# A refused write that carried credentials prints an allowlisted summary, never the server's reply or the credential.
# Sourced by cli.sh (see README.md).

echo "--- refused writes: credential-bearing errors withhold the server's reply"
rw_tpl="cli_refused_tpl_${RANDOM}"
rw_dest="cli_refused_dest_${RANDOM}"
rw_hdr="rw$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
printf '{"name": "%s", "type": "http", "title": "", "body": "{}"}\n' "$rw_tpl" >"${work}/rw-tpl.json"
printf '{"name": "%s", "type": "http", "url": "https://example.com/hook", "method": "post", "template": "%s", "headers": {"Authorization": "Bearer %s"}}\n' \
  "$rw_dest" "$rw_tpl" "$rw_hdr" >"${work}/rw-dest.json"
check "refused writes: template create" "$o2" template create -f "${work}/rw-tpl.json"
check "refused writes: destination create" "$o2" destination create -f "${work}/rw-dest.json"
fails "refused writes: a second create is refused with the summary" "server reply withheld because the request carried credentials (HTTP 4" \
  "$o2" destination create -f "${work}/rw-dest.json"
if ! grep -qF "$rw_hdr" "${work}/out" "${work}/err"; then ok "refused writes: the error holds no credential"; else bad "refused writes: the credential was printed"; fi
O2_SHOW_SERVER_ERRORS=true "$o2" destination create -f "${work}/rw-dest.json" >"${work}/out" 2>"${work}/err" || true
if ! grep -q "server reply withheld" "${work}/err" && ! grep -qF "$rw_hdr" "${work}/out" "${work}/err"; then
  ok "refused writes: O2_SHOW_SERVER_ERRORS prints the reply without the credential"
else
  bad "refused writes: O2_SHOW_SERVER_ERRORS: $(cat "${work}/err")"
fi
check "refused writes: destination delete" "$o2" delete destination "$rw_dest"
check "refused writes: template delete" "$o2" delete template "$rw_tpl"
