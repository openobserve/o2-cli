---
page_title: "o2 get"
description: |-
  Get OpenObserve resources
---

## o2 get

Get OpenObserve resources

### Synopsis

Get details of a specific resource.

With -o crd, templates, destinations, functions, pipelines, dashboards, alerts
and folders are printed as the Kubernetes CRD the OpenObserve operator applies,
like 'o2 export' does for many objects. --config-ref and --namespace fill in
spec.configRef and metadata.namespace.

### Examples

```
  o2 get template StandardAlert
  o2 get destination slack-webhook
  o2 get pipeline my-pipeline
  o2 get alert high-error-rate -o crd --config-ref openobserve-prod > alert.yaml
```

### Options

```
  -h, --help   help for get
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
* [o2 get alert](o2_get_alert.md)	 - Get an alert
* [o2 get dashboard](o2_get_dashboard.md)	 - Get a dashboard
* [o2 get destination](o2_get_destination.md)	 - Get a destination
* [o2 get folder](o2_get_folder.md)	 - Get folder details
* [o2 get function](o2_get_function.md)	 - Get a function
* [o2 get organization](o2_get_organization.md)	 - Get organization details or summary
* [o2 get pipeline](o2_get_pipeline.md)	 - Get a pipeline
* [o2 get template](o2_get_template.md)	 - Get a template

