---
page_title: "o2 create"
description: |-
  Create OpenObserve resources
---

## o2 create

Create OpenObserve resources

### Synopsis

Create a resource from a file.

By default the file is raw OpenObserve API JSON and is sent as it is: the JSON
the OpenObserve UI exports, or what the API returns for an existing object
without its IDs and timestamps. With --crd the file is the Kubernetes CRD YAML
the OpenObserve operator applies (apiVersion, kind, metadata, spec); the CLI
reads spec and ignores metadata and spec.configRef.

Create templates before the destinations that use them, destinations before
alerts, and functions before the pipelines that use them.

### Examples

```
  o2 create template -f template.yaml
  o2 create destination -f destination.yaml
  o2 create pipeline -f pipeline.yaml
```

### Options

```
  -h, --help   help for create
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
* [o2 create alert](o2_create_alert.md)	 - Create an alert
* [o2 create dashboard](o2_create_dashboard.md)	 - Create a dashboard
* [o2 create destination](o2_create_destination.md)	 - Create a destination
* [o2 create folder](o2_create_folder.md)	 - Create a new folder
* [o2 create function](o2_create_function.md)	 - Create a function
* [o2 create organization](o2_create_organization.md)	 - Create a new organization
* [o2 create pipeline](o2_create_pipeline.md)	 - Create a pipeline
* [o2 create template](o2_create_template.md)	 - Create a template

