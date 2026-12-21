---
page_title: "o2 alert composite"
description: |-
  Create, update, show and delete composite alerts
---

## o2 alert composite

Create, update, show and delete composite alerts

### Synopsis

Create, update, show and delete composite alerts: alerts that fire when a
boolean expression over other alerts (their children) is true, for example
{errors} && ({latency} || !{traffic}).

Composites are alerts, so 'o2 alert list', enable, disable, move and
references work on them too. Raw API files give the expression over child
alert IDs ({3NdsTx...} && {3NdsTy...}); CompositeAlert CRD files name children
by key, each with an alertId or an alertRef to an Alert document in the same
file. 'o2 alert validate-composite' checks an expression without saving it.

### Options

```
  -h, --help   help for composite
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
* [o2 alert composite create](o2_alert_composite_create.md)	 - Create composite alerts from a file
* [o2 alert composite delete](o2_alert_composite_delete.md)	 - Delete a composite alert; its children are kept
* [o2 alert composite get](o2_alert_composite_get.md)	 - Show a composite alert with its expression and children
* [o2 alert composite update](o2_alert_composite_update.md)	 - Replace a composite alert, keeping its ID

