#!/usr/bin/env bash
# Starts a throwaway OpenObserve in Docker on a free port, seeds a logs stream, and runs cli.sh against it.
# It then starts OpenObserve Enterprise the same way and runs enterprise.sh against it.
# Environment: O2_IMAGE (default public.ecr.aws/zinclabs/openobserve:latest), O2_ENTERPRISE_IMAGE (default
#   public.ecr.aws/zinclabs/openobserve-enterprise:latest; SKIP_ENTERPRISE=1 skips it), KEEP=1 leaves the containers running.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
image="${O2_IMAGE:-public.ecr.aws/zinclabs/openobserve:latest}"
user="root@example.com"
pass="Complexpass#123"
name="o2-cli-e2e-$$"
ent_name="o2-cli-e2e-ent-$$"
ent_image="${O2_ENTERPRISE_IMAGE:-public.ecr.aws/zinclabs/openobserve-enterprise:latest}"

for tool in docker curl jq go; do
  command -v "$tool" >/dev/null || { echo "run.sh: $tool is required" >&2; exit 2; }
done

cleanup() {
  if [[ "${KEEP:-}" == 1 ]]; then
    echo "KEEP=1: containers ${name} and ${ent_name} left running" >&2
  else
    docker rm -f "$name" "$ent_name" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

# Publishing to port 0 lets Docker pick a free host port, so parallel runs never collide.
# Stream statistics reach the stream list after the WAL is persisted (ZO_MAX_FILE_RETENTION_TIME), the stats job runs (every
# max(10s, ZO_CALCULATE_STATS_INTERVAL)) and the stats cache reloads (every max(60s, it)): about 90 s with these, not 20 minutes.
docker run -d --name "$name" -p 127.0.0.1:0:5080 \
  -e ZO_ROOT_USER_EMAIL="$user" -e ZO_ROOT_USER_PASSWORD="$pass" -e ZO_MAX_FILE_RETENTION_TIME=10 -e ZO_CALCULATE_STATS_INTERVAL=10 \
  "$image" >/dev/null
# On a busy host the published port can appear a moment after docker run returns.
port=""
for _ in $(seq 1 15); do
  port="$(docker port "$name" 5080/tcp 2>/dev/null | head -n1 | sed 's/.*://')" && [[ -n "$port" ]] && break
  sleep 1
done
[[ -n "$port" ]] || { docker logs --tail 50 "$name" >&2; echo "OpenObserve did not start" >&2; exit 1; }
base="http://127.0.0.1:${port}"
echo "OpenObserve ${image} on ${base}"

for _ in $(seq 1 120); do
  curl -fsS "${base}/healthz" >/dev/null 2>&1 && break
  sleep 1
done
curl -fsS "${base}/healthz" >/dev/null || { docker logs --tail 50 "$name" >&2; echo "OpenObserve did not become healthy" >&2; exit 1; }

# Alerts are refused on a stream that does not exist yet, and the example alerts query `default`.
curl -fsS -u "${user}:${pass}" -H 'Content-Type: application/json' -X POST "${base}/api/default/default/_json" -d '[
  {"level":"error","message":"payment failed","service":"api","host":"web-1","status":500,"response_time":812},
  {"level":"info","message":"ok","service":"api","host":"web-2","status":200,"response_time":12}
]' >/dev/null
echo "seeded the logs stream 'default'"

rc=0
"${here}/cli.sh" "$port" "$user" "$pass" || rc=$?
[[ "${SKIP_ENTERPRISE:-}" == 1 ]] && exit "$rc"
# The open source server is done; removing it first leaves Docker the memory the Enterprise one needs.
[[ "${KEEP:-}" == 1 ]] || docker rm -f "$name" >/dev/null 2>&1 || true

# The same settings as the operator's test/e2e/openobserve-enterprise.yaml: example.com hosts, SMTP for email destinations, incidents on, status page domains in proxy TLS mode.
docker run -d --name "$ent_name" -p 127.0.0.1:0:5080 \
  -e ZO_ROOT_USER_EMAIL="$user" -e ZO_ROOT_USER_PASSWORD="$pass" -e ZO_SKIP_SSRF_CHECKS=true \
  -e ZO_SMTP_ENABLED=true -e ZO_SMTP_HOST=localhost -e ZO_SMTP_FROM_EMAIL=alerts@example.com -e O2_INCIDENTS_ENABLED=true \
  -e ZO_STATUS_PAGE_DOMAIN_TLS=proxy -e ZO_MAX_FILE_RETENTION_TIME=10 -e ZO_CALCULATE_STATS_INTERVAL=10 \
  "$ent_image" >/dev/null
ent_port=""
for _ in $(seq 1 15); do
  ent_port="$(docker port "$ent_name" 5080/tcp 2>/dev/null | head -n1 | sed 's/.*://')" && [[ -n "$ent_port" ]] && break
  sleep 1
done
[[ -n "$ent_port" ]] || { docker logs --tail 50 "$ent_name" >&2; echo "OpenObserve Enterprise did not start" >&2; exit 1; }
echo "OpenObserve Enterprise ${ent_image} on http://127.0.0.1:${ent_port}"
for _ in $(seq 1 120); do
  curl -fsS "http://127.0.0.1:${ent_port}/healthz" >/dev/null 2>&1 && break
  sleep 1
done
curl -fsS "http://127.0.0.1:${ent_port}/healthz" >/dev/null || { docker logs --tail 50 "$ent_name" >&2; echo "OpenObserve Enterprise did not become healthy" >&2; exit 1; }
"${here}/enterprise.sh" "$ent_port" "$user" "$pass" || rc=$?
exit "$rc"
