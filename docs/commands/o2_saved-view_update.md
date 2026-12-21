---
page_title: "o2 saved-view update"
description: |-
  Replace a saved view's name and data, keeping its ID
---

## o2 saved-view update

Replace a saved view's name and data, keeping its ID

### Synopsis

Replace a saved view's name and data from a file in the same forms as create.
The view keeps its ID and its type. Without an argument the view is found by
the file's name.

```
o2 saved-view update [view-id-or-name] [flags]
```

### Examples

```
  o2 saved-view update "Errors last hour" -f view.json
  o2 saved-view update -f view.yaml --crd
```

### Options

```
      --crd           read --file as Kubernetes CRD YAML
  -f, --file string   view file: raw API JSON, or a SavedView CRD with --crd (required)
  -h, --help          help for update
  -t, --type string   view type (logs, traces, metrics_explorer), to pick among views of the same name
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

* [o2 saved-view](o2_saved-view.md)	 - Manage saved views of the logs, traces and metrics explorers

