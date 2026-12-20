# diff and apply --dry-run never print a credential inside a collector YAML list that changed length.
# Sourced by enterprise.sh (see README.md).

echo "--- diff secrets: credentials in a changed collector YAML list stay hidden"
fl_cfg="ent-diffsec-${RANDOM}"
fl_pw="pw$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
fl_new="nw$(head -c 18 /dev/urandom | base64 | tr -dc 'A-Za-z0-9' | head -c 18)"
cat >"${work}/fl.yaml" <<EOF
receivers:
  prometheus:
    config:
      scrape_configs:
        - job_name: ent-a
          basic_auth:
            username: u
            password: ${fl_pw}
          static_configs:
            - targets: [localhost:9090]
exporters:
  otlphttp:
    endpoint: https://ops:${fl_pw}@example.com/a
service:
  pipelines:
    metrics:
      receivers: [prometheus]
      exporters: [otlphttp]
EOF
if "$o2" fleet config create "$fl_cfg" -f "${work}/fl.yaml" --yes >"${work}/out" 2>"${work}/err" &&
  "$o2" fleet config publish "$fl_cfg" -f "${work}/fl.yaml" --message v1 --yes >"${work}/out" 2>"${work}/err"; then
  ok "diff secrets: fleet config with a scrape config credential published"
else
  bad "diff secrets: fleet config: $(cat "${work}/err")"
fi
"$o2" export --kind fleet-config --name-prefix "$fl_cfg" --dir "${work}/fl-crds" >/dev/null 2>&1 || true
fl_crd="${work}/fl-crds/fleet-configs/${fl_cfg}.yaml"
# A second scrape config with its own credential makes the list one longer, so it differs as a whole.
awk -v v="$fl_new" '
  function emit() { print ind "- job_name: ent-b"; print ind "  bearer_token: " v; pending = 0 }
  pending && $0 !~ /^ *$/ && match($0, /^ */) && RLENGTH <= length(ind) { emit() }
  /^ *- job_name: ent-a/ { ind = substr($0, 1, index($0, "-") - 1); pending = 1 }
  { print }
  END { if (pending) emit() }' "$fl_crd" |
  sed -e 's#example.com/a#example.com/b#' >"${work}/fl-edit.yaml"
: >"${work}/fl-all"
rc=0; "$o2" diff -f "${work}/fl-edit.yaml" --crd >"${work}/out" 2>"${work}/err" || rc=$?
cat "${work}/out" "${work}/err" >>"${work}/fl-all"
if [[ $rc -eq 1 ]] && grep -q "spec.yaml.receivers.prometheus.config.scrape_configs: server " "${work}/out" &&
  grep -q 'spec.yaml.exporters.otlphttp.endpoint: server "https://ops:REDACTED_BY_O2_EXPORT@example.com/a"' "${work}/out"; then
  ok "diff names the changed list and the URL with credentials replaced"
else
  bad "diff secrets: fleet diff: rc=${rc} $(cat "${work}/out" "${work}/err")"
fi
"$o2" apply -f "${work}/fl-edit.yaml" --crd --dry-run >"${work}/out" 2>"${work}/err" || true
cat "${work}/out" "${work}/err" >>"${work}/fl-all"
if grep -q "^would update fleet-config/${fl_cfg}" "${work}/out"; then ok "apply --dry-run of the list edit"; else bad "diff secrets: dry run: $(cat "${work}/out" "${work}/err")"; fi
if ! grep -qF -e "$fl_pw" -e "$fl_new" "${work}/fl-all"; then ok "no diff or dry run output held a collector credential"; else bad "a collector credential was printed: $(cat "${work}/fl-all")"; fi
check "diff secrets: fleet config delete" "$o2" fleet config delete "$fl_cfg" --yes
