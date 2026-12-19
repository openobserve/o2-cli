---
page_title: "o2 update folder"
description: |-
  Update folder details
---

## o2 update folder

Update folder details

### Synopsis

Rename a folder or change its description. Takes the folder ID; a flag that is
not given keeps its current value.

```
o2 update folder <folder-id> [flags]
```

### Options

```
  -d, --description string   new folder description
  -h, --help                 help for folder
      --name string          new folder name
  -t, --type string          folder type (alerts, dashboards, reports, synthetics, workflows, prompts, downtimes) (default "alerts")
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

* [o2 update](o2_update.md)	 - Update OpenObserve resources

