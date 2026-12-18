---
page_title: "o2 update"
description: |-
  Update OpenObserve resources
---

## o2 update

Update OpenObserve resources

### Synopsis

Update a resource from a Kubernetes CRD YAML file.

The name argument is optional when the file names the resource (spec.name).
Templates, destinations and functions also accept a short form, with name and
the other fields at the top level instead of under spec.

### Examples

```
  o2 update template -f template.yaml
  o2 update destination -f destination.yaml
  o2 update pipeline -f pipeline.yaml
```

### Options

```
  -h, --help   help for update
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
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

