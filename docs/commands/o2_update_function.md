---
page_title: "o2 update function"
description: |-
  Update a function
---

## o2 update function

Update a function

```
o2 update function [function-name] [flags]
```

### Options

```
      --crd           parse file as Kubernetes CRD format instead of raw API format
  -f, --file string   function file: raw API JSON, or Kubernetes CRD YAML with --crd (required)
  -h, --help          help for function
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

