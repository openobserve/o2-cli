---
page_title: "o2 delete dashboard"
description: |-
  Delete a dashboard (by ID or title from file)
---

## o2 delete dashboard

Delete a dashboard (by ID or title from file)

### Synopsis

Delete a dashboard by ID, or with -f every dashboard with the file's title in
the file's folder. --folder is looked up and never created.

```
o2 delete dashboard [dashboard-id] [flags]
```

### Options

```
  -f, --file string     extract dashboard title from file and lookup ID
      --folder string   folder name or ID (default: found by searching; with --file, the file's folder)
  -h, --help            help for dashboard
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

