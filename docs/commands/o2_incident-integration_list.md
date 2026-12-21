---
page_title: "o2 incident-integration list"
description: |-
  List incident integrations, without their tokens
---

## o2 incident-integration list

List incident integrations, without their tokens

### Synopsis

List incident integrations; tokens are never printed. The server has no read
without side effects: listing creates the organization's built-in "default"
integration when it has none, and the command says so on stderr.

```
o2 incident-integration list [flags]
```

### Examples

```
  o2 incident-integration list -o json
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

* [o2 incident-integration](o2_incident-integration.md)	 - Manage incident integrations, the endpoints external alert sources post to (Enterprise)

