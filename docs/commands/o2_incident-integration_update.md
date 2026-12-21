---
page_title: "o2 incident-integration update"
description: |-
  Set an incident integration's name and destinations
---

## o2 incident-integration update

Set an incident integration's name and destinations

### Synopsis

Set an incident integration's name and destinations, given by ID. Both are
replaced: --destination lists every destination it keeps, and none clears them.
The source type and settings cannot change after the create.

```
o2 incident-integration update <id> [flags]
```

### Examples

```
  o2 incident-integration update 3NjP7ba46dp6qjYfICGO2ZOLAGv --name grafana-prod --destination oncall-hook
```

### Options

```
      --destination strings   alert destination, repeatable; replaces every destination
  -h, --help                  help for update
      --name string           name to keep or set (required)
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

