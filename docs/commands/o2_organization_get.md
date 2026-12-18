---
page_title: "o2 organization get"
description: |-
  Get organization details or summary
---

## o2 organization get

Get organization details or summary

### Synopsis

Show an organization. With --summary, show its stream, function, dashboard,
alert and pipeline counts; with -o json or -o yaml, the summary is printed as
the server returns it.

```
o2 organization get <org-name> [flags]
```

### Options

```
  -h, --help      help for get
      --summary   show organization summary statistics
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 organization](o2_organization.md)	 - Manage OpenObserve organizations

