---
page_title: "o2 delete"
description: |-
  Delete OpenObserve resources
---

## o2 delete

Delete OpenObserve resources

### Synopsis

Delete a resource by name, or by the name in a CRD file given with -f.

Alerts are deleted by name or ID, dashboards by ID. The server refuses to
delete a template, destination or function that is still in use.

With -f, the file's spec.org is used unless --org is given (templates ignore
it), and a name given as well is refused.

### Examples

```
  o2 delete template MyTemplate
  o2 delete template -f template.yaml
  o2 delete destination slack-webhook
  o2 delete pipeline my-pipeline
```

### Options

```
  -h, --help   help for delete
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
* [o2 delete alert](o2_delete_alert.md)	 - Delete an alert
* [o2 delete dashboard](o2_delete_dashboard.md)	 - Delete a dashboard (by ID or title from file)
* [o2 delete destination](o2_delete_destination.md)	 - Delete a destination
* [o2 delete folder](o2_delete_folder.md)	 - Delete a folder
* [o2 delete function](o2_delete_function.md)	 - Delete a function
* [o2 delete pipeline](o2_delete_pipeline.md)	 - Delete a pipeline
* [o2 delete template](o2_delete_template.md)	 - Delete a template

