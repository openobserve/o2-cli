---
page_title: "o2 incident-integration senders"
description: |-
  List the senders an incident integration has seen
---

## o2 incident-integration senders

List the senders an incident integration has seen

### Synopsis

List the senders that posted to an incident integration, given by ID. This
read has no side effect, so it is also the way to check an integration exists.

```
o2 incident-integration senders <id> [flags]
```

### Examples

```
  o2 incident-integration senders 3NjP7ba46dp6qjYfICGO2ZOLAGv -o json
```

### Options

```
  -h, --help   help for senders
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

