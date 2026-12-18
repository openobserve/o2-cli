# Pipeline examples

A `Pipeline` reads from a source and sends the data through condition and
function nodes to one or more outputs. The source is either a stream, processed
in real time as data arrives, or a scheduled SQL or PromQL query.

## Before you apply

- A `Config` named `openobserve-account` in namespace `o2operator` that is
  Ready, for organization `default`. See [configs](../configs/).
- The function `basic_transformation`, used by the `*2` and `*3` examples:
  `kubectl apply -f examples/functions/basic-function.yaml`.
- For the real-time examples, the source log streams `testlogs`, `testlogs2`
  and `testlogs3`. OpenObserve allows one real-time pipeline per source stream.
- `promql-query-pipeline3.yaml` also sends to the pipeline destination
  `openobserve-pipeline-dest`:
  `kubectl apply -f examples/destinations/pipeline-openobserve-destination.yaml`.

## Files

| File | Source | Nodes |
|------|--------|-------|
| `real-time-pipeline1.yaml` | stream `testlogs` | one stream output |
| `real-time-pipeline2.yaml` | stream `testlogs2` | condition, function, stream output |
| `real-time-pipeline3.yaml` | stream `testlogs3` | two condition, function, output branches |
| `sql-query-pipeline1.yaml` | scheduled SQL | one stream output |
| `sql-query-pipeline2.yaml` | scheduled SQL | condition, function, stream output |
| `sql-query-pipeline3.yaml` | scheduled SQL | two branches |
| `promql-query-pipeline1.yaml` | scheduled PromQL | one stream output |
| `promql-query-pipeline2.yaml` | scheduled PromQL | condition, function, stream output |
| `promql-query-pipeline3.yaml` | scheduled PromQL | two branches, one to a remote destination |

```bash
kubectl apply -f examples/functions/basic-function.yaml
kubectl apply -f examples/pipelines/real-time-pipeline2.yaml
kubectl -n o2operator get pipelines.openobserve.ai
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Pipeline
metadata:
  name: my-pipeline
  namespace: o2operator
spec:
  configRef:
    name: openobserve-account
  name: my-pipeline            # name in OpenObserve; cannot be changed later
  description: Route errors
  enabled: true
  org: default                 # optional; defaults to the Config's organization
  source: {}                   # see below
  nodes: []                    # see below
  edges:
    - source: node1
      target: node2
```

`spec.name` is immutable; to rename a pipeline, create a new resource and delete
the old one.

## Source

Real-time, from a stream:

```yaml
source:
  sourceType: realtime
  streamName: app_logs
  streamType: logs             # logs, metrics or traces
```

Scheduled SQL query:

```yaml
source:
  sourceType: scheduled
  streamType: logs
  queryCondition:
    type: sql
    sql: SELECT * FROM "app_logs" WHERE level = 'error'
    searchEventType: derivedstream
  triggerCondition:
    period: 10                 # minutes of data per run
    frequency: 10
    frequencyType: minutes     # minutes or cron
    timezone: UTC
```

Scheduled PromQL query:

```yaml
source:
  sourceType: scheduled
  streamType: metrics
  queryCondition:
    type: promql
    promql: rate(http_requests_total[5m])
    promqlCondition:
      column: value
      operator: ">="
      value: 0
    searchEventType: derivedstream
  triggerCondition:
    period: 10
    frequency: 10
    frequencyType: minutes
```

`frequencyType: hours` and `days` are deprecated: they are converted to minutes
and the webhook warns.

## Nodes

Each node has an `id`, a `type`, a `name` and a `config`:

```yaml
nodes:
  - id: node1
    type: condition
    name: Errors only
    config:
      conditions:
        and:
          - column: level
            operator: "="
            value: ERROR
            ignore_case: false

  - id: node2
    type: function
    name: Enrich
    config:
      function: basic_transformation   # spec.name of a Function
      after_flatten: false
      num_args: 0

  - id: output1
    type: stream
    name: Error stream
    config:
      org_id: default
      stream_name: error_logs
      stream_type: logs

  - id: output2
    type: remote_stream
    name: To another system
    config:
      destination_name: openobserve-pipeline-dest   # spec.name of a pipeline Destination
```

## Edges

`edges` connect node IDs (`source` to `target`). Do not add the source as a
node: the operator creates the source node from `spec.source` and connects it to
every node that has no incoming edge. A pipeline with a single output node
therefore needs no edges (`edges: []`).

## What the webhook checks

- Functions named in `function` nodes exist in OpenObserve.
- Destinations named in `remote_stream` nodes exist in OpenObserve.
- No other real-time pipeline, in OpenObserve or in the cluster, reads the same
  source stream.

If OpenObserve cannot be reached, only the cluster-side duplicate-stream check
runs.

## Troubleshooting

```bash
kubectl -n o2operator describe pipelines.openobserve.ai <name>
kubectl -n o2operator get pipelines.openobserve.ai <name> -o jsonpath='{.status.lastError}'
```

- A function or destination does not exist: apply it first, then the pipeline.
- `Stream '...' is already in use by pipeline '...'`: use another source stream
  or delete the other pipeline.
- Delete pipelines before the functions they use; a function in use cannot be
  deleted.

See also [functions](../functions/) and [destinations](../destinations/).
