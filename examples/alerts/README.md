# Alert examples

One alert per stream type and query type, in operator CRD format, plus one
scheduled SQL alert as raw API JSON.

## Before you create one

- The destination `webhook-alert-dest`, which every CRD example notifies:
  `o2 create destination -f examples/destinations/http-alert-destination.yaml --crd`.
  The raw example notifies `webhook-raw` from
  `../destinations/raw/http-alert-destination.json`.
- The streams the examples query: logs and traces streams named `default`, and
  the metrics stream `cpu_usage_seconds_total`. OpenObserve refuses an alert
  whose stream does not exist (`Stream default not found`), so send some data
  first or change `streamName`. Columns in `groupBy` must exist in the stream too.

The CRD alerts are created in the folder `test_alerts` (created if missing),
except `real-time-logs-alert.yaml`, which uses the `default` folder.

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
| `raw/scheduled-sql-alert.json` | no | sql | logs |

Each file lists the optional fields in comments.

## Use

```bash
o2 create alert -f examples/alerts/scheduled-sql-logs-alert.yaml --crd
o2 create alert -f examples/alerts/raw/scheduled-sql-alert.json --folder team-a
o2 list alert --folder test_alerts
o2 get alert scheduled-sql-logs-alert -o json
o2 alert disable scheduled-sql-logs-alert
o2 alert enable scheduled-sql-logs-alert
o2 update alert -f examples/alerts/scheduled-sql-logs-alert.yaml --crd
o2 delete alert scheduled-sql-logs-alert
```

`--folder` on `create alert` takes a folder name or ID and creates a missing
folder by name; for a raw file it also sets the body's `folder_id`.

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: my-alert
  namespace: o2operator
spec:
  configRef:                   # read by the operator; the CLI ignores it
    name: openobserve-account
  name: my-alert               # name in OpenObserve
  org: default                 # optional; --org wins, then this, then the profile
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

- `frequencyType` is `minutes` or `cron`; `hours` and `days` are deprecated and
  converted to minutes.
- `scheduled-promql-alert.yaml` sets `queryCondition.promqlCondition`, which
  holds the PromQL value comparison. Without it, `triggerCondition.operator` and
  `threshold` are used for that comparison.
- Several examples set `deduplication`. OpenObserve ignores it; configure
  deduplication for the organization in OpenObserve instead.
- `rowTemplateType` is `String` or `Json`; `json` is accepted but deprecated.
- `o2 update alert` updates the alert in place and keeps its ID. When
  `folderName` names another folder, the alert is moved there; that folder must
  already exist.
- Alert names are unique per folder, not per organization. When a name exists in
  several folders, pass `--folder` or the alert ID.
- Delete alerts before the destinations they use; a destination in use cannot
  be deleted.

See also [alert templates](../alerttemplates/), [destinations](../destinations/)
and [Troubleshooting](../../docs/guides/troubleshooting.md).
