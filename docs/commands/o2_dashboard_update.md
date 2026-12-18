---
page_title: "o2 dashboard update"
description: |-
  Update a dashboard
---

## o2 dashboard update

Update a dashboard

### Synopsis

Update a dashboard in place from a Dashboard CRD file. The dashboard keeps its ID.

When the file's folderName names another folder, the dashboard is moved there;
that folder must already exist. The dashboard must exist in the target
organization (--org, the file's org, or the profile's); otherwise nothing is
changed. Other organizations are never searched.

```
o2 dashboard update <dashboard-id> [flags]
```

### Options

```
  -f, --file string   dashboard YAML file (required)
  -h, --help          help for update
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 dashboard](o2_dashboard.md)	 - Manage OpenObserve dashboards

