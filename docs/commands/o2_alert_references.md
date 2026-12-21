---
page_title: "o2 alert references"
description: |-
  List the composite alerts that use an alert as a child
---

## o2 alert references

List the composite alerts that use an alert as a child

### Synopsis

List the composite alerts whose expression refers to the alert. The server
refuses to delete an alert that a composite still uses.

Composites the account may not read are only counted, so an empty list with a
non-zero hidden count is not proof that nothing refers to the alert.

```
o2 alert references <alert-name-or-id> [flags]
```

### Examples

```
  o2 alert references high-error-rate
  o2 alert references 3NdsTxWt4WZfdK4wBKxdIVXJqjt -o json
```

### Options

```
      --folder string   folder to look for the alert in
  -h, --help            help for references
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

