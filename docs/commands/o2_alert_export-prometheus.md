---
page_title: "o2 alert export-prometheus"
description: |-
  Export Prometheus alerting rules to a local rules YAML file
---

## o2 alert export-prometheus

Export Prometheus alerting rules to a local rules YAML file

### Synopsis

Fetch alerting rules from a live Prometheus instance and write them as a
standard Prometheus rules YAML file that can be reviewed, edited, and then
imported with 'o2 alert import-prometheus -f <file>'.

Reads <url>/api/v1/rules?type=alert, without authentication.

```
o2 alert export-prometheus [flags]
```

### Examples

```
  o2 alert export-prometheus --prometheus-url http://prometheus:9090 -f rules.yaml
  o2 alert export-prometheus --prometheus-url http://prometheus:9090
```

### Options

```
  -h, --help                    help for export-prometheus
  -f, --output-file string      output file path (default "prometheus-rules.yaml")
      --prometheus-url string   Prometheus base URL (e.g. http://prometheus:9090)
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

* [o2 alert](o2_alert.md)	 - Manage OpenObserve alerts

