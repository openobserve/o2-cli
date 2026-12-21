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
      --config string     config file (default is $HOME/.o2/config.yaml)
      --max-retries int   times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES) (default 5)
      --max-rps int       most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string        organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string     output format (table|json|yaml|wide; get commands also take crd, an operator CRD) (default "table")
      --profile string    use a specific profile (env: O2_PROFILE) (default "default")
      --read-only         send only GET and HEAD requests; any other fails before it is sent, including POST-based reads such as function test (env: OPENOBSERVE_READ_ONLY)
```

### SEE ALSO

* [o2 dashboard](o2_dashboard.md)	 - Manage OpenObserve dashboards

