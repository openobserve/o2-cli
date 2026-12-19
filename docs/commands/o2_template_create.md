---
page_title: "o2 template create"
description: |-
  Create a new alert template
---

## o2 template create

Create a new alert template

```
o2 template create [flags]
```

### Options

```
      --crd           parse file as Kubernetes CRD format instead of raw API format
  -f, --file string   template file (required)
  -h, --help          help for create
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

* [o2 template](o2_template.md)	 - Manage OpenObserve alert templates

