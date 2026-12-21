---
page_title: "o2 fleet create"
description: |-
  Create a fleet, optionally running a configuration version
---

## o2 fleet create

Create a fleet, optionally running a configuration version

```
o2 fleet create <name> [flags]
```

### Examples

```
  o2 fleet create edge --yes
  o2 fleet create edge --config-id edge-otel --config-version 2 --settings-file overrides.json --yes
```

### Options

```
      --config-id string       ID of the configuration the fleet runs; setting it starts a rollout
      --config-version int     with --config-id: the version to run (default: its latest)
  -h, --help                   help for create
      --settings-file string   JSON or YAML of the fleet's overrides, replacing all of them; a field left out inherits the organization default
      --yes                    confirm creating the fleet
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

