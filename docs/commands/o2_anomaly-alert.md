---
page_title: "o2 anomaly-alert"
description: |-
  Manage anomaly alerts (Enterprise)
---

## o2 anomaly-alert

Manage anomaly alerts (Enterprise)

### Synopsis

Manage anomaly alerts, which learn a stream's usual pattern and alert when it
departs from it. They need OpenObserve Enterprise or Cloud with anomaly
detection on; an open source server answers that the feature requires
Enterprise, and nothing is changed.

Anomaly alerts live in alert folders; --folder takes a folder name or ID.
Names are not unique, so commands take a name or an ID.

### Options

```
  -h, --help   help for anomaly-alert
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line
* [o2 anomaly-alert create](o2_anomaly-alert_create.md)	 - Create anomaly alerts from a file
* [o2 anomaly-alert delete](o2_anomaly-alert_delete.md)	 - Delete an anomaly alert and its trained model
* [o2 anomaly-alert disable](o2_anomaly-alert_disable.md)	 - Stop training and evaluating an anomaly alert, keeping its settings
* [o2 anomaly-alert enable](o2_anomaly-alert_enable.md)	 - Train and evaluate an anomaly alert
* [o2 anomaly-alert get](o2_anomaly-alert_get.md)	 - Show an anomaly alert
* [o2 anomaly-alert list](o2_anomaly-alert_list.md)	 - List anomaly alerts with their stream and training status
* [o2 anomaly-alert update](o2_anomaly-alert_update.md)	 - Replace an anomaly alert's settings, keeping its ID

