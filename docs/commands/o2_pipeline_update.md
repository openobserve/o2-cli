---
page_title: "o2 pipeline update"
description: |-
  Update a pipeline (name optional if in file)
---

## o2 pipeline update

Update a pipeline (name optional if in file)

```
o2 pipeline update [pipeline-name] [flags]
```

### Options

```
      --crd           parse file as Kubernetes CRD format instead of raw API format
  -f, --file string   pipeline file: raw API JSON, or Kubernetes CRD YAML with --crd (required)
  -h, --help          help for update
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

* [o2 pipeline](o2_pipeline.md)	 - Manage OpenObserve pipelines

