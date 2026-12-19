---
page_title: "o2 organization"
description: |-
  Manage OpenObserve organizations
---

## o2 organization

Manage OpenObserve organizations

### Synopsis

Manage organizations - list, create, and get summary.

### Examples

```
  o2 organization list
  o2 organization create myorg --identifier myorg
  o2 organization get myorg --summary
```

### Options

```
  -h, --help   help for organization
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line
* [o2 organization create](o2_organization_create.md)	 - Create a new organization
* [o2 organization get](o2_organization_get.md)	 - Get organization details or summary
* [o2 organization list](o2_organization_list.md)	 - List all organizations

