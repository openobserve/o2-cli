---
page_title: "o2 fleet list"
description: |-
  List fleets
---

## o2 fleet list

List fleets

### Synopsis

List the organization's fleets with the configuration version each runs.
The server creates the built-in fleet named default on the first list of an
organization that has none.

```
o2 fleet list [flags]
```

### Examples

```
  o2 fleet list -o json
```

### Options

```
  -h, --help   help for list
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

* [o2 fleet](o2_fleet.md)	 - Manage collector fleets, their configurations and enrollment tokens (Enterprise)

