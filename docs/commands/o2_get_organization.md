---
page_title: "o2 get organization"
description: |-
  Get organization details or summary
---

## o2 get organization

Get organization details or summary

### Synopsis

Show an organization. With --summary, show its stream, function, dashboard,
alert and pipeline counts; with -o json or -o yaml, the summary is printed as
the server returns it.

```
o2 get organization <org-name> [flags]
```

### Options

```
  -h, --help      help for organization
      --summary   show organization summary statistics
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

* [o2 get](o2_get.md)	 - Get OpenObserve resources

