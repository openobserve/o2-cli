---
page_title: "o2 list alert"
description: |-
  List alerts
---

## o2 list alert

List alerts

### Synopsis

List alerts in the organization, or in one folder with --folder.

When the organization-wide list is refused, as it can be for a service account,
the alert folders the account can see are listed instead.

```
o2 list alert [flags]
```

### Options

```
      --enabled-only    show only enabled alerts
      --folder string   filter by folder
  -h, --help            help for alert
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

* [o2 list](o2_list.md)	 - List OpenObserve resources

