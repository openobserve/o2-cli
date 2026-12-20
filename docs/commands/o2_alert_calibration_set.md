---
page_title: "o2 alert calibration set"
description: |-
  Change the alert calibration config; fields not given keep their values
---

## o2 alert calibration set

Change the alert calibration config; fields not given keep their values

```
o2 alert calibration set [flags]
```

### Examples

```
  o2 alert calibration set --frequency-minutes 720 --yes
  o2 alert calibration set --enabled=false --yes
```

### Options

```
      --enabled                 run alert calibration for the organization (default true)
      --frequency-minutes int   how often a run starts, 60 to 43200 minutes
  -h, --help                    help for set
      --window-minutes int      how much alert history a run reads, 1 to 129600 minutes
      --yes                     confirm changing the alert calibration of the whole organization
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

* [o2 alert calibration](o2_alert_calibration.md)	 - Show and change the organization's alert calibration config (Enterprise)

