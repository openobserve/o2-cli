---
page_title: "o2 list"
description: |-
  List OpenObserve resources
---

## o2 list

List OpenObserve resources

### Synopsis

List various OpenObserve resources like dashboards, alerts, pipelines, etc.

### Examples

```
  o2 list organizations         # List all organizations
  o2 list dashboard             # List dashboards
  o2 list alert                 # List alerts
  o2 list pipeline              # List pipelines
  o2 list function              # List functions
  o2 list destination           # List destinations
  o2 list template              # List alert templates
  o2 list folder                # List folders
```

### Options

```
  -h, --help   help for list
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
* [o2 list alert](o2_list_alert.md)	 - List alerts
* [o2 list dashboard](o2_list_dashboard.md)	 - List dashboards
* [o2 list destination](o2_list_destination.md)	 - List destinations
* [o2 list folder](o2_list_folder.md)	 - List folders
* [o2 list function](o2_list_function.md)	 - List functions
* [o2 list organizations](o2_list_organizations.md)	 - List all organizations
* [o2 list pipeline](o2_list_pipeline.md)	 - List pipelines
* [o2 list template](o2_list_template.md)	 - List alert templates

