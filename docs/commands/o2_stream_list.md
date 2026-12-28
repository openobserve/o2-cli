---
page_title: "o2 stream list"
description: |-
  List streams with their size and retention
---

## o2 stream list

List streams with their size and retention

### Synopsis

List the organization's logs, metrics and traces streams, or the streams of one
type with --type. With -o json or -o yaml every stream's settings are printed too.

COMPRESSED_MB is the stored size and LAST_DATA the newest record's time, in RFC
3339 UTC (last_data in -o json). Like DOCS and SIZE_MB they count persisted
files only, so they lag ingestion by a few minutes; - means the stream holds no
persisted data yet, or the server reports no statistics for it.

```
o2 stream list [flags]
```

### Examples

```
  o2 stream list
  o2 stream list --type metrics --name-prefix k8s_ -o json
```

### Options

```
  -h, --help                 help for list
      --name-prefix string   only streams whose name starts with this
  -t, --type string          stream type (logs, metrics, traces, metadata); default: logs, metrics and traces
```

### Options inherited from parent commands

```
      --config string     config file (default is $HOME/.o2/config.yaml)
      --max-retries int   times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES) (default 5)
      --max-rps int       most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string        organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string     output format (table|json|yaml|wide; get commands also take crd, an operator CRD) (default "table")
      --profile string    use a specific profile (env: O2_PROFILE) (default "default")
      --read-only         send only GET and HEAD requests; any other fails before it is sent, including POST-based reads such as function test (env: OPENOBSERVE_READ_ONLY)
```

### SEE ALSO

* [o2 stream](o2_stream.md)	 - List streams and manage their settings

