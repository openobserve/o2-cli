---
page_title: "o2 synthetic create"
description: |-
  Create synthetic checks from a file
---

## o2 synthetic create

Create synthetic checks from a file

### Synopsis

Create synthetic checks from raw API JSON (credentials in the file), or from
the Synthetic documents of a CRD file with --crd, whose credentials come from
the Kubernetes Secret documents of the same file. A credential that still holds
REDACTED_BY_O2_EXPORT, or names a Secret the file does not have, is refused
before any request. --folder takes a synthetics folder name or ID and wins over
the file's; a missing folder is created. A name already used is an error; use
'o2 apply' to create or update.

```
o2 synthetic create [flags]
```

### Examples

```
  o2 synthetic create -f check.json --folder Production
  o2 synthetic create -f check.yaml --crd
  cat check.json | o2 synthetic create -f -
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     check file: raw API JSON, or Synthetic CRD YAML (with its Secrets) with --crd; - reads stdin (required)
      --folder string   synthetics folder (name or ID) to create in, created when missing; wins over the file's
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

* [o2 synthetic](o2_synthetic.md)	 - Manage synthetic checks (HTTP, TCP, TLS, SSH and browser probes)

