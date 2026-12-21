# Pipeline examples

A `Pipeline` reads from a source and sends the data through condition and
function nodes to one or more outputs. The source is either a stream, processed
in real time as data arrives, or a scheduled SQL or PromQL query.

## Before you create one

- The function `basic_transformation`, used by the `*2` and `*3` examples:
  `o2 create function -f examples/functions/basic-function.yaml --crd`.
- For the real-time examples, the source log streams `testlogs`, `testlogs2`
  and `testlogs3`. OpenObserve allows one real-time pipeline per source stream.
- `promql-query-pipeline3.yaml` also sends to the pipeline destination
  `openobserve-pipeline-dest`:
  `o2 create destination -f examples/destinations/pipeline-openobserve-destination.yaml --crd`.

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
| `raw/real-time-pipeline.json` | stream `app_logs` | condition, stream output (raw API JSON) |

```bash
o2 create function -f examples/functions/basic-function.yaml --crd
o2 create pipeline -f examples/pipelines/real-time-pipeline2.yaml --crd
o2 create pipeline -f examples/pipelines/raw/real-time-pipeline.json
o2 list pipeline
o2 pipeline pause real-time-pipeline2
o2 pipeline resume real-time-pipeline2
o2 update pipeline -f examples/pipelines/real-time-pipeline2.yaml --crd
o2 delete pipeline real-time-pipeline2
```

Pipeline names are matched without regard to case.

In raw API JSON the source is also the first node, and every node, including
the source, is connected by an explicit edge; see `raw/real-time-pipeline.json`.

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: Pipeline
metadata:
  name: my-pipeline
  namespace: o2operator
spec:
  configRef:                   # read by the operator; the CLI ignores it
    name: openobserve-account
  name: my-pipeline            # name in OpenObserve
  description: Route errors
  enabled: true
  org: default                 # optional; --org wins, then this, then the profile
  source: {}                   # see below
  nodes: []                    # see below
  edges:
    - source: node1
      target: node2
```

`o2 update pipeline` finds the pipeline by `spec.name`.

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

`frequencyType: hours` and `days` are deprecated: they are converted to minutes.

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
node: the CLI, like the operator, creates the source node from `spec.source` and
connects it to every node that has no incoming edge. A pipeline with a single output node
therefore needs no edges (`edges: []`).

## Common errors

- A function or destination does not exist: create it first, then the pipeline.
- `A realtime pipeline with same source stream already exists`: use another
  source stream or delete the other pipeline.
- Delete pipelines before the functions they use; a function in use cannot be
  deleted.

See also [functions](../functions/) and [destinations](../destinations/).
