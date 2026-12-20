---
page_title: "o2 saved-view"
description: |-
  Manage saved views of the logs, traces and metrics explorers
---

## o2 saved-view

Manage saved views of the logs, traces and metrics explorers

### Synopsis

Create, update, delete, and show saved views of the logs, traces and metrics
explorers.

A view is given by its ID or by its name. The server keeps view names unique in
an organization ignoring case, and keeps a view's type (logs, traces or
metrics_explorer) once it is created. Files are raw API JSON
({"view_name", "view_type", "data"}) or, with --crd, SavedView CRD YAML.

### Options

```
  -h, --help   help for saved-view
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line
* [o2 saved-view create](o2_saved-view_create.md)	 - Create saved views from a file
* [o2 saved-view delete](o2_saved-view_delete.md)	 - Delete a saved view
* [o2 saved-view get](o2_saved-view_get.md)	 - Show a saved view with its data
* [o2 saved-view list](o2_saved-view_list.md)	 - List saved views
* [o2 saved-view update](o2_saved-view_update.md)	 - Replace a saved view's name and data, keeping its ID

