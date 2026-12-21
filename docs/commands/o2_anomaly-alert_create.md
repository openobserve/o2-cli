---
page_title: "o2 anomaly-alert create"
description: |-
  Create anomaly alerts from a file
---

## o2 anomaly-alert create

Create anomaly alerts from a file

### Synopsis

Create anomaly alerts. The file is raw API JSON (the body the UI sends, with
name, stream_name, detection_function, histogram_interval, schedule_interval
and detection_window_seconds), or AnomalyAlert CRD YAML with --crd.

--folder takes a folder name or ID and overrides the file's; a name that does
not exist is created. A name already used by an anomaly alert is refused.

```
o2 anomaly-alert create [flags]
```

### Examples

```
  o2 anomaly-alert create -f anomaly.json --folder Production
  o2 anomaly-alert create -f anomaly.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     raw API JSON, or AnomalyAlert CRD YAML with --crd; - reads stdin (required)
      --folder string   alerts folder (name or ID) to create in, created when missing; wins over the file's
  -h, --help            help for create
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

* [o2 anomaly-alert](o2_anomaly-alert.md)	 - Manage anomaly alerts (Enterprise)

