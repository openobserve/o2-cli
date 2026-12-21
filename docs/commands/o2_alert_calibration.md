---
page_title: "o2 alert calibration"
description: |-
  Show and change the organization's alert calibration config (Enterprise)
---

## o2 alert calibration

Show and change the organization's alert calibration config (Enterprise)

### Synopsis

Show and change the organization's alert calibration config: whether
calibration runs, how often (frequency_minutes, 60 to 43200) and over how much
alert history (window_minutes, 1 to 129600). The server creates the config with
its defaults on the first read.

It needs OpenObserve Enterprise v1.2.0 with O2_ALERT_CALIBRATION_ENABLED on.
It is also the AlertCalibrationConfig kind of export, apply and diff.

### Options

```
  -h, --help   help for calibration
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
* [o2 alert calibration get](o2_alert_calibration_get.md)	 - Show the alert calibration config
* [o2 alert calibration set](o2_alert_calibration_set.md)	 - Change the alert calibration config; fields not given keep their values

