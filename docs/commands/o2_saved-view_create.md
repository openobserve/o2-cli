---
page_title: "o2 saved-view create"
description: |-
  Create saved views from a file
---

## o2 saved-view create

Create saved views from a file

### Synopsis

Create a saved view from raw API JSON ({"view_name", "view_type", "data"}, as
'o2 saved-view get -o json' prints it), or the views of a SavedView CRD file
with --crd. A view whose name is taken is an error; use 'o2 apply' to create or
update.

```
o2 saved-view create [flags]
```

### Examples

```
  o2 saved-view create -f view.json
  o2 saved-view create -f view.yaml --crd
```

### Options

```
      --crd           read --file as Kubernetes CRD YAML
  -f, --file string   view file: raw API JSON, or a SavedView CRD with --crd (required)
  -h, --help          help for create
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

