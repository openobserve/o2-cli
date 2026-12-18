# Alert examples

One `Alert` per stream type and query type. For the rules behind each query
type, see [Alert query types](../../docs/operator/ALERT_QUERY_TYPES.md).

## Before you apply

- A `Config` named `openobserve-account` in namespace `o2operator` that is
  Ready, for organization `default`. See [configs](../configs/).
- The destination `webhook-alert-dest`, which every example notifies:
  `kubectl apply -f examples/destinations/http-alert-destination.yaml`.
- The streams the examples query: logs and traces streams named `default`, and
  the metrics stream `cpu_usage_seconds_total`. The webhook rejects an alert
  whose stream does not exist, so send some data first or change `streamName`.

The alerts are created in the folder `test_alerts` (created if missing), except
`real-time-logs-alert.yaml`, which uses the `default` folder.

## Files

| File | Real-time | Query type | Stream type |
|------|-----------|------------|-------------|
| `real-time-logs-alert.yaml` | yes | custom | logs |
| `real-time-metrics-alert.yaml` | yes | custom | metrics |
| `real-time-traces-alert.yaml` | yes | custom | traces |
| `scheduled-custom-logs-alert.yaml` | no | custom | logs |
| `scheduled-custom-metrics-alert.yaml` | no | custom | metrics |
| `scheduled-custom-traces-alert.yaml` | no | custom | traces |
| `scheduled-sql-logs-alert.yaml` | no | sql | logs |
| `scheduled-sql-metrics-alert.yaml` | no | sql | metrics |
| `scheduled-sql-traces-alert.yaml` | no | sql | traces |
| `scheduled-promql-alert.yaml` | no | promql | metrics |

Each file lists the optional fields in comments.

## Apply

```bash
kubectl apply -f examples/alerts/scheduled-sql-logs-alert.yaml
kubectl apply -f examples/alerts/            # all of them

kubectl -n o2operator get alerts.openobserve.ai
kubectl -n o2operator describe alerts.openobserve.ai scheduled-sql-logs-alert
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: my-alert
  namespace: o2operator
spec:
  configRef:
    name: openobserve-account
    namespace: o2operator      # optional; defaults to the alert's namespace
  name: my-alert               # name in OpenObserve
  org: default                 # optional; defaults to the Config's organization
  streamName: default
  streamType: logs             # logs, metrics or traces
  isRealTime: false
  enabled: true
  folderName: production       # optional; created if missing
  queryCondition:
    type: sql                  # custom, sql or promql
    sql: SELECT count(*) AS total FROM "default" WHERE level = 'error'
  triggerCondition:
    frequency: 5
    frequencyType: minutes     # minutes or cron
    period: 15
    operator: ">="
    threshold: 1
    silence: 30
  destinations:
    - webhook-alert-dest
```

## Notes

- `frequencyType: hours` and `days` are deprecated; they are converted to
  minutes and the webhook warns. Use `minutes` or `cron`.
- `scheduled-promql-alert.yaml` sets `queryCondition.promqlCondition`, which
  holds the PromQL value comparison. Without it, `triggerCondition.operator` and
  `threshold` are used for that comparison and the webhook warns.
- Several examples set `deduplication`. It is deprecated and ignored by
  OpenObserve, and the webhook warns about it; configure deduplication for the
  organization in OpenObserve instead.
- `rowTemplateType` is `String` or `Json`; `json` is accepted but deprecated.
- Updating an alert keeps its OpenObserve ID. Changing `folderName` moves the
  alert to the new folder.
- Delete alerts before the destinations they use; a destination in use cannot
  be deleted.

See also [alert templates](../alerttemplates/), [destinations](../destinations/)
and [Troubleshooting](../../docs/operator/TROUBLESHOOTING.md).
