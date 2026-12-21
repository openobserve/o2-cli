# Files and formats

## Which command reads what

| Command | Raw API JSON | CRD YAML | Short form |
|---|---|---|---|
| `o2 create <kind> -f F` | default | `--crd` | templates, destinations, functions, with `--crd` |
| `o2 update <kind> [name] -f F` | default (replaces the whole object) | `--crd` | templates, destinations, functions, with `--crd` |
| `o2 delete <kind> -f F` | no | always (name, `spec.org`, and an alert's or dashboard's folder; not with a name too) | templates, destinations, functions |
| `o2 apply -f F_OR_DIR`, `o2 diff -f F_OR_DIR` | default (one object per file, kind told from fields) | `--crd` (all documents) | no |
| `o2 export`, `o2 get <kind> NAME -o crd` | no | writes it | no |

Organizations take flags, not files. Folders take a name, or a `Folder` CRD with
`o2 folder create -f F --crd`.

## Raw API JSON

Sent to the API byte for byte. Consequences:

- It must be JSON. A YAML file without `--crd` fails with
  `Failed to parse the request body as JSON`.
- Field names are the API's snake_case (`stream_type`, `query_condition`,
  `trigger_condition`, `skip_tls_verify`), except where the API itself uses
  camelCase (functions' `transType`, dashboards' panel fields).
- Nothing is validated locally; errors are the server's HTTP 400 text.
- Source: the OpenObserve UI's export, or the API's answer for an object minus
  server fields (IDs, owner, timestamps). **Not** `o2 get -o json`, which is a
  summary.

Minimal shapes that a live server accepted:

```json
{"name": "http-alert-raw", "type": "http", "title": "", "body": "{\"alert\": \"{alert_name}\"}"}
```

```json
{"name": "webhook-raw", "type": "http", "url": "https://example.com/alerts", "method": "post",
 "skip_tls_verify": false, "headers": {"Content-Type": "application/json"}, "template": "http-alert-raw"}
```

```json
{"name": "add_environment_raw", "function": ".environment = \"production\"\n.", "params": "row", "transType": 0}
```

```json
{"name": "error-count-raw", "stream_type": "logs", "stream_name": "default", "is_real_time": false,
 "query_condition": {"type": "sql", "sql": "SELECT COUNT(*) AS errors FROM \"default\" WHERE level = 'error'", "conditions": null},
 "trigger_condition": {"period": 15, "operator": ">=", "threshold": 1, "frequency": 5, "frequency_type": "minutes", "silence": 30},
 "destinations": ["webhook-raw"], "enabled": true}
```

Pipelines and dashboards are longer; copy `examples/pipelines/raw/real-time-pipeline.json`
and `examples/dashboards/raw/dashboard.json`. In a raw pipeline the source is
also a node (`io_type: input`), and every node is connected by an explicit edge.

## CRD YAML

The OpenObserve operator's resources, `apiVersion: openobserve.ai/v1alpha1`:
`Alert`, `AlertTemplate`, `Destination`, `Function`, `Pipeline`, `Dashboard`,
`Folder`. The CLI reads `spec` by its camelCase JSON names and converts it with
the operator's code. Ignored: `metadata`, `spec.configRef`, a function's `test`
block, and (except in `apply` and `diff`) every document after the first.

- Exports: `REDACTED_BY_O2_EXPORT` marks a credential that was not exported
  (destination headers, secret metadata, URL tokens). Redaction is
  classification-based: a credential under an unrecognised name is exported as
  it is. Apply keeps the server's
  value for it; create refuses it. A scheduled pipeline's query is exported as
  its first node, of type `query`.

- Name: `spec.name` (dashboards have `spec.title` and are updated by ID).
- Organization: `spec.org` (not for templates).
- Folder: `spec.folderName` for alerts and dashboards.
- Pipelines: do not list the source as a node; it is built from `spec.source`
  and connected to every node with no incoming edge.

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Alert
metadata:
  name: errors
spec:
  configRef:
    name: unused-by-the-cli
  name: errors
  streamName: default
  streamType: logs
  isRealTime: false
  enabled: true
  folderName: team-a
  queryCondition:
    type: sql
    sql: SELECT count(*) AS total FROM "default" WHERE level = 'error'
  triggerCondition:
    frequency: 5
    frequencyType: minutes
    period: 15
    operator: ">="
    threshold: 1
    silence: 30
  destinations:
    - webhook-alert-dest
```

## Short form

For templates, destinations and functions, the fields can sit at the top level
of a YAML file with `name` set, instead of under `spec`:

```yaml
name: add_environment
function: |
  .environment = "production"
  .
```

## Organization and folder precedence

- Organization: `--org`, then the file's (`spec.org`, or `org_id` in raw JSON
  for alerts, destinations, functions, pipelines), then `OPENOBSERVE_ORG_ID`,
  then the profile, then `default`. Templates ignore the file.
- Folder on `create alert|dashboard`: `--folder` (created if missing), then the
  file's, then `default`. A raw alert's `folder_id` is rewritten to match
  `--folder`.
- Folder on `apply` of a raw dashboard without `dashboardId`: its `folder_id`,
  else `default`; the title is looked up only there, and the folder must exist.
