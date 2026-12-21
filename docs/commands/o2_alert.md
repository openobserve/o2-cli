---
page_title: "o2 alert"
description: |-
  Manage OpenObserve alerts
---

## o2 alert

Manage OpenObserve alerts

### Synopsis

Create, update, delete, and query OpenObserve alerts.

### Examples

```
  o2 alert list                      # List all alerts
  o2 alert create -f alert.yaml      # Create from file
  o2 alert get my-alert              # Get specific alert
  o2 alert enable my-alert           # Enable alert
  o2 alert disable my-alert          # Disable alert
  o2 alert delete my-alert           # Delete alert
```

### Options

```
  -h, --help   help for alert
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
* [o2 alert calibration](o2_alert_calibration.md)	 - Show and change the organization's alert calibration config (Enterprise)
* [o2 alert composite](o2_alert_composite.md)	 - Create, update, show and delete composite alerts
* [o2 alert create](o2_alert_create.md)	 - Create a new alert
* [o2 alert delete](o2_alert_delete.md)	 - Delete an alert (by name or from file)
* [o2 alert disable](o2_alert_disable.md)	 - Disable an alert
* [o2 alert enable](o2_alert_enable.md)	 - Enable an alert
* [o2 alert export-prometheus](o2_alert_export-prometheus.md)	 - Export Prometheus alerting rules to a local rules YAML file
* [o2 alert generate-k8s](o2_alert_generate-k8s.md)	 - Generate OpenObserveAlert CRD manifests from Prometheus alerting rules
* [o2 alert get](o2_alert_get.md)	 - Get an alert by name
* [o2 alert import-prometheus](o2_alert_import-prometheus.md)	 - Import Prometheus alerting rules as OpenObserve PromQL alerts
* [o2 alert list](o2_alert_list.md)	 - List alerts
* [o2 alert move](o2_alert_move.md)	 - Move an alert to another folder, keeping its ID
* [o2 alert references](o2_alert_references.md)	 - List the composite alerts that use an alert as a child
* [o2 alert update](o2_alert_update.md)	 - Update an alert by name or ID (optional if name is in file)
* [o2 alert validate-composite](o2_alert_validate-composite.md)	 - Check a composite alert expression on the server without saving anything

