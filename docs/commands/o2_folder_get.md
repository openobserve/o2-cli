---
page_title: "o2 folder get"
description: |-
  Get folder details
---

## o2 folder get

Get folder details

### Synopsis

Show a folder. The argument is tried as a folder ID first, then as a name;
--by-id limits it to IDs.

```
o2 folder get <folder-name-or-id> [flags]
```

### Options

```
      --by-id         only look the argument up as a folder ID (default: ID first, then name)
  -h, --help          help for get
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

* [o2 folder](o2_folder.md)	 - Manage OpenObserve folders

