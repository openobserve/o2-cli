---
page_title: "o2 update"
description: |-
  Update OpenObserve resources
---

## o2 update

Update OpenObserve resources

### Synopsis

Update a resource from a file, in place.

By default the file is raw OpenObserve API JSON, like 'o2 create': it replaces
the object as it is, so give the whole object, not only the fields to change.
With --crd the file is the Kubernetes CRD YAML the OpenObserve operator applies.

The name argument is optional when the file names the resource (name in raw
JSON, spec.name in a CRD). With --crd, templates, destinations and functions
also accept a short form, with name and the other fields at the top level.

### Examples

```
  o2 update template -f template.json
  o2 update alert high-error-rate -f alert.json
  o2 update dashboard 7417863561566760960 -f dashboard.json --folder production
  o2 update pipeline -f pipeline.yaml --crd
```

### Options

```
  -h, --help   help for update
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
* [o2 update alert](o2_update_alert.md)	 - Update an alert
* [o2 update dashboard](o2_update_dashboard.md)	 - Update a dashboard
* [o2 update destination](o2_update_destination.md)	 - Update a destination
* [o2 update folder](o2_update_folder.md)	 - Update folder details
* [o2 update function](o2_update_function.md)	 - Update a function
* [o2 update pipeline](o2_update_pipeline.md)	 - Update a pipeline
* [o2 update template](o2_update_template.md)	 - Update a template

