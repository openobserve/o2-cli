---
page_title: "o2 anomaly-alert update"
description: |-
  Replace an anomaly alert's settings, keeping its ID
---

## o2 anomaly-alert update

Replace an anomaly alert's settings, keeping its ID

### Synopsis

Replace an anomaly alert's settings. It keeps its ID; its stream cannot change.

A raw file is sent as it is; give the whole object. A raw body without
folder_id keeps the current folder; one with folder_id moves the alert there.
With --crd the file is an AnomalyAlert CRD; a folderName or folderId moves the
alert, and the detection schedule restarts only when scheduleInterval changes.

```
o2 anomaly-alert update [name-or-id] [flags]
```

### Examples

```
  o2 anomaly-alert update checkout-latency -f anomaly.json
  o2 anomaly-alert update -f anomaly.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     raw API JSON, or an AnomalyAlert CRD with --crd; - reads stdin (required)
      --folder string   alerts folder (name or ID) the anomaly alert is in, when its name is used in several
  -h, --help            help for update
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

