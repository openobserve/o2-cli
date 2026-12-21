---
page_title: "o2 dashboard update"
description: |-
  Update a dashboard
---

## o2 dashboard update

Update a dashboard

### Synopsis

Update a dashboard in place. The dashboard keeps its ID.

By default the file is raw dashboard JSON (as for 'o2 dashboard create'). With
--crd it is a Dashboard CRD, whose folderName moves the dashboard. --folder
moves it in either case; the target folder must already exist.

The dashboard must exist in the target organization (--org, the file's org, or
the profile's); otherwise nothing is changed. Other organizations are never
searched.

```
o2 dashboard update <dashboard-id> [flags]
```

### Options

```
      --crd             parse file as Kubernetes CRD format instead of raw API format
  -f, --file string     dashboard file: raw API JSON, or Kubernetes CRD YAML with --crd (required)
      --folder string   folder name or ID to move the dashboard to (with --crd, overrides folderName in the file)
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

* [o2 dashboard](o2_dashboard.md)	 - Manage OpenObserve dashboards

