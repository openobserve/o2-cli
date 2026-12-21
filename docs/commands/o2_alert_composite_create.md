---
page_title: "o2 alert composite create"
description: |-
  Create composite alerts from a file
---

## o2 alert composite create

Create composite alerts from a file

### Synopsis

Create composite alerts from raw API JSON (alert_type is set to composite),
or from the CompositeAlert documents of a CRD file with --crd. A child's
alertRef is resolved through the Alert document of that metadata.name in the
file, which must already be on the server. A name already used in the folder
is an error; use 'o2 apply' to create or update. The server refuses
real-time and composite children.

```
o2 alert composite create [flags]
```

### Examples

```
  o2 alert composite create -f composite.json --folder Production
  o2 alert composite create -f composite.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     composite file: raw API JSON, or CompositeAlert CRD YAML with --crd; - reads stdin (required)
      --folder string   alerts folder (name or ID) to create in, created when missing; wins over the file's
  -h, --help            help for create
```

### Options inherited from parent commands

```
      --config string     config file (default is $HOME/.o2/config.yaml)
      --max-retries int   times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES) (default 5)
      --max-rps int       most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string        organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string     output format (table|json|yaml|wide; get commands also take crd, an operator CRD) (default "table")
      --profile string    use a specific profile (env: O2_PROFILE) (default "default")
      --read-only         send only GET and HEAD requests; any other fails before it is sent, including POST-based reads such as function test (env: OPENOBSERVE_READ_ONLY)
```

### SEE ALSO

* [o2 alert composite](o2_alert_composite.md)	 - Create, update, show and delete composite alerts

