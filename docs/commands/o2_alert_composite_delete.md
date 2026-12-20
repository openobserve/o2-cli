---
page_title: "o2 alert composite delete"
description: |-
  Delete a composite alert; its children are kept
---

## o2 alert composite delete

Delete a composite alert; its children are kept

```
o2 alert composite delete <composite-name-or-id> [flags]
```

### Examples

```
  o2 alert composite delete checkout-down
  o2 alert composite delete 3NdsTxWt4WZfdK4wBKxdIVXJqjt
```

### Options

```
      --folder string   folder (name or ID) the composite is in, when its name is used in several
  -h, --help            help for delete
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

* [o2 alert composite](o2_alert_composite.md)	 - Create, update, show and delete composite alerts

