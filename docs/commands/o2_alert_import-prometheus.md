---
page_title: "o2 alert import-prometheus"
description: |-
  Import Prometheus alerting rules as OpenObserve PromQL alerts
---

## o2 alert import-prometheus

Import Prometheus alerting rules as OpenObserve PromQL alerts

### Synopsis

Import Prometheus alerting rules from a local rule file or a live Prometheus instance.

Rules are converted to OpenObserve PromQL alerts using the rule name, expression,
duration (for), labels, and annotations. At least one of --file or --prometheus-url
must be provided. Both may be combined to merge rules from multiple sources.

Recording rules are skipped, and alert names are changed to match
^[a-zA-Z0-9_-]+$. The translation is the one the operator's PrometheusRuleBinding
uses; see 'o2 promrule render'. Use --dry-run to check a rules file first.

```
o2 alert import-prometheus [flags]
```

### Examples

```
  o2 alert import-prometheus -f rules.yaml --destination my-slack
  o2 alert import-prometheus --prometheus-url http://prometheus:9090 --destination my-slack
  o2 alert import-prometheus -f rules.yaml --destination my-slack --folder imported --dry-run
```

### Options

```
      --destination stringArray   destination name for notifications (required, repeatable)
      --disabled                  create the alerts disabled, to review them before they notify anyone
      --dry-run                   print what would be created without making any changes
  -f, --file string               Prometheus rules YAML file
      --folder string             folder to place imported alerts in (default "default")
  -h, --help                      help for import-prometheus
      --prometheus-url string     Prometheus base URL (e.g. http://prometheus:9090)
      --stream string             stream name to monitor (optional for PromQL alerts)
      --stream-type string        stream type: metrics, logs, or traces (default "metrics")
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

