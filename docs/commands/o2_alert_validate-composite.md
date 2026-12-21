---
page_title: "o2 alert validate-composite"
description: |-
  Check a composite alert expression on the server without saving anything
---

## o2 alert validate-composite

Check a composite alert expression on the server without saving anything

### Synopsis

Send a composite alert condition to the server, which parses the expression
and resolves the alerts it names, and print the result. Nothing is saved.

The file is JSON: either the composite_condition object, for example
{"expression": "{<alert-id>} && !{<alert-id>}"}, or a whole composite alert
body that contains one. Operands are alert IDs in braces; the operators are
&&, || and !, and an expression names 2 to 10 distinct alerts. The command
exits 1 when the server reports the condition as not valid.

```
o2 alert validate-composite [flags]
```

### Examples

```
  o2 alert validate-composite -f expression.json
  o2 alert validate-composite -f composite-alert.json --composite-id 3NdsTxWt4WZfdK4wBKxdIVXJqjt -o json
```

### Options

```
      --composite-id string   ID of the composite being edited, so it is not reported as referring to itself
  -f, --file string           JSON file with a composite_condition (required)
  -h, --help                  help for validate-composite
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

