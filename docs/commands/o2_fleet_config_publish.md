---
page_title: "o2 fleet config publish"
description: |-
  Publish collector YAML as the configuration's next immutable version
---

## o2 fleet config publish

Publish collector YAML as the configuration's next immutable version

```
o2 fleet config publish <id> [flags]
```

### Examples

```
  o2 fleet config publish edge-otel -f collector.yaml --message 'raise batch size' --yes
```

### Options

```
  -f, --file string      OpenTelemetry collector YAML; - reads stdin (required)
  -h, --help             help for publish
      --message string   note recorded on the version
      --yes              confirm publishing a version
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

