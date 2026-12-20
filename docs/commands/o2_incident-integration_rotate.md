---
page_title: "o2 incident-integration rotate"
description: |-
  Issue a new token; the old one stops working at once
---

## o2 incident-integration rotate

Issue a new token; the old one stops working at once

### Synopsis

Issue a new token for an incident integration, given by ID. The old token stops
working at once, so the new one must go somewhere: pass --token-file (written
with mode 0600) or --show-token; without either nothing is sent.

```
o2 incident-integration rotate <id> [flags]
```

### Examples

```
  o2 incident-integration rotate 3NjP7ba46dp6qjYfICGO2ZOLAGv --token-file ./grafana.token
  o2 incident-integration rotate 3NjP7ba46dp6qjYfICGO2ZOLAGv --token-file ./grafana.token --force
```

### Options

```
      --force               with --token-file: overwrite an existing file
  -h, --help                help for rotate
      --show-token          print the token on stdout; it is a credential, keep it out of logs
      --token-file string   write the token to this file with mode 0600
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

