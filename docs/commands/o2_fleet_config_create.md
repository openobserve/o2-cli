---
page_title: "o2 fleet config create"
description: |-
  Create a configuration whose draft is the file; publish makes it a version
---

## o2 fleet config create

Create a configuration whose draft is the file; publish makes it a version

### Synopsis

Create a collector configuration. The file becomes its draft, which the
server validates first; 'o2 fleet config publish' then makes it version 1. The
ID is lowercase letters, digits and dashes, and the description is fixed at
creation. YAML that still holds REDACTED_BY_O2_EXPORT is refused, here and by
publish, before anything is sent.

```
o2 fleet config create <id> [flags]
```

### Examples

```
  o2 fleet config create edge-otel -f collector.yaml --description 'edge collectors' --yes
```

### Options

```
      --description string   description, fixed at creation
  -f, --file string          OpenTelemetry collector YAML; - reads stdin (required)
  -h, --help                 help for create
      --yes                  confirm creating the configuration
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

* [o2 fleet config](o2_fleet_config.md)	 - Manage collector configurations and their published versions

