---
page_title: "o2 dashboard create"
description: |-
  Create a new dashboard
---

## o2 dashboard create

Create a new dashboard

### Synopsis

Create a dashboard from raw API JSON, or from a Dashboard CRD with --crd.

--folder takes a folder name or ID and overrides the file's folder. A name that
does not exist is created. The new dashboard's ID is printed.

```
o2 dashboard create [flags]
```

### Options

```
      --crd             parse file as Kubernetes CRD format instead of raw API format
  -f, --file string     dashboard file (required)
      --folder string   folder name or ID (overrides folder in file)
  -h, --help            help for create
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --max-rps int      most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 dashboard](o2_dashboard.md)	 - Manage OpenObserve dashboards

