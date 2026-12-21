---
page_title: "o2 function test"
description: |-
  Run a saved function against sample events
---

## o2 function test

Run a saved function against sample events

### Synopsis

Run a saved function against sample events and report per-event errors.

The events file holds a JSON array of event objects, or a single object.

```
o2 function test <function-name> [flags]
```

### Examples

```
  o2 function test my-function --test-file events.json
```

### Options

```
  -h, --help               help for test
      --test-file string   JSON file with test events (required)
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

* [o2 function](o2_function.md)	 - Manage OpenObserve functions

