#!/usr/bin/env bash
# Starts a throwaway OpenObserve in Docker on a free port, seeds a logs stream, and runs cli.sh against it.
# Environment: O2_IMAGE (default public.ecr.aws/zinclabs/openobserve:latest), KEEP=1 leaves the container running.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
image="${O2_IMAGE:-public.ecr.aws/zinclabs/openobserve:latest}"
user="root@example.com"
pass="Complexpass#123"
name="o2-cli-e2e-$$"

for tool in docker curl jq go; do
  command -v "$tool" >/dev/null || { echo "run.sh: $tool is required" >&2; exit 2; }
done

cleanup() {
  if [[ "${KEEP:-}" == 1 ]]; then
    echo "KEEP=1: container ${name} left running" >&2
  else
    docker rm -f "$name" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

# Publishing to port 0 lets Docker pick a free host port, so parallel runs never collide.
docker run -d --name "$name" -p 127.0.0.1:0:5080 \
  -e ZO_ROOT_USER_EMAIL="$user" -e ZO_ROOT_USER_PASSWORD="$pass" \
  "$image" >/dev/null
port="$(docker port "$name" 5080/tcp | head -n1 | sed 's/.*://')"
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

"${here}/cli.sh" "$port" "$user" "$pass"
