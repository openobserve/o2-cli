# Status pages on a shared server: the CLI reads status pages only and the o2-k8s-operator writes them, so the run
# creates no page or claim here and only lists the pages, counting them in a pipe without printing or keeping any.
# Sourced by remote.sh (see README.md). A feature the server has off is recorded as SKIP with its reason.

echo "--- status pages (list only)"
if ! listed status_page; then
  echo "SKIP    status pages: the server has no status page routes (synthetics off, or older than v1.1.0)"
# An empty list prints nothing, even with -o json, so no output counts as 0 pages.
elif sp_count="$("$o2" status-page list -o json 2>"${work}/err" | jq 'if type == "array" then length else error("not a list") end')"; then
  ok "status page list (read-only): ${sp_count:-0} pages"
else
  bad "status page list: $(tail -n 1 "${work}/err" | cut -c1-200)"
fi
