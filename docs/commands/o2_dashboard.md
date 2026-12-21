---
page_title: "o2 dashboard"
description: |-
  Manage OpenObserve dashboards
---

## o2 dashboard

Manage OpenObserve dashboards

### Synopsis

Create, update, delete, and query OpenObserve dashboards.

Dashboards are addressed by their numeric ID, which create prints and list
shows.

### Examples

```
  o2 dashboard list                       # List all dashboards
  o2 dashboard create -f dashboard.yaml   # Create from file
  o2 dashboard get 123456789              # Get specific dashboard
  o2 dashboard delete 123456789           # Delete dashboard
```

### Options

```
  -h, --help   help for dashboard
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
* [o2 dashboard create](o2_dashboard_create.md)	 - Create a new dashboard
* [o2 dashboard delete](o2_dashboard_delete.md)	 - Delete a dashboard
* [o2 dashboard get](o2_dashboard_get.md)	 - Get a dashboard by ID
* [o2 dashboard list](o2_dashboard_list.md)	 - List dashboards
* [o2 dashboard update](o2_dashboard_update.md)	 - Update a dashboard

