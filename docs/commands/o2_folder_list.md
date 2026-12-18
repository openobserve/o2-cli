---
page_title: "o2 folder list"
description: |-
  List folders
---

## o2 folder list

List folders

### Synopsis

List all folders of a specific type (alerts, dashboards, or reports)

```
o2 folder list [flags]
```

### Options

```
  -h, --help          help for list
  -t, --type string   folder type (alerts, dashboards, reports, synthetics, workflows, prompts, downtimes) (default "alerts")
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 folder](o2_folder.md)	 - Manage OpenObserve folders

