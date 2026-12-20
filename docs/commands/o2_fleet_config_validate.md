---
page_title: "o2 fleet config validate"
description: |-
  Check collector YAML against the organization's rules without saving it
---

## o2 fleet config validate

Check collector YAML against the organization's rules without saving it

### Synopsis

Check collector YAML against the organization's rules, such as restricted
components, without saving anything. Findings are printed one per line; the
command exits 1 when any is an error. A finding may quote the YAML: the
credentials the classifiers recognise are removed from it, in the forms a
server echoes them in. Create, publish and apply report only the number of
error findings. It is a POST, so it fails under --read-only.

```
o2 fleet config validate [flags]
```

### Examples

```
  o2 fleet config validate -f collector.yaml
```

### Options

```
  -f, --file string   OpenTelemetry collector YAML; - reads stdin (required)
  -h, --help          help for validate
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

