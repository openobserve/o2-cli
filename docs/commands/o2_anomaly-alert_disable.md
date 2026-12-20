---
page_title: "o2 anomaly-alert disable"
description: |-
  Stop training and evaluating an anomaly alert, keeping its settings
---

## o2 anomaly-alert disable

Stop training and evaluating an anomaly alert, keeping its settings

```
o2 anomaly-alert disable <name-or-id> [flags]
```

### Examples

```
  o2 anomaly-alert disable checkout-latency
```

### Options

```
      --folder string   alerts folder (name or ID) the anomaly alert is in, when its name is used in several
  -h, --help            help for disable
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

* [o2 anomaly-alert](o2_anomaly-alert.md)	 - Manage anomaly alerts (Enterprise)

