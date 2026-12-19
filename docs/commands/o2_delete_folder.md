---
page_title: "o2 delete folder"
description: |-
  Delete a folder
---

## o2 delete folder

Delete a folder

```
o2 delete folder <folder-id> [flags]
```

### Options

```
  -h, --help          help for folder
  -t, --type string   folder type (alerts, dashboards, reports, synthetics, workflows, prompts, downtimes) (default "alerts")
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --max-rps int      most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 delete](o2_delete.md)	 - Delete OpenObserve resources

