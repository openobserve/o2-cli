---
page_title: "o2 create alert"
description: |-
  Create an alert
---

## o2 create alert

Create an alert

### Synopsis

Create an alert from raw API JSON, or from an Alert CRD with --crd.

--folder takes a folder name or ID and overrides the file's folder. A name that
does not exist is created. For a raw file, the body's folder_id is set to match.

```
o2 create alert [flags]
```

### Options

```
      --crd             parse file as Kubernetes CRD format instead of raw API format
  -f, --file string     alert file (required)
      --folder string   folder name or ID (overrides folder_id in file)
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

* [o2 create](o2_create.md)	 - Create OpenObserve resources

