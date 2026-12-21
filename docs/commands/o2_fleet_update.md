---
page_title: "o2 fleet update"
description: |-
  Rename a fleet, replace its overrides, or roll it to a configuration version
---

## o2 fleet update

Rename a fleet, replace its overrides, or roll it to a configuration version

### Synopsis

Change a fleet. --name renames it. --settings-file replaces all of its
overrides; a field left out inherits the organization default again.
--config-id, with --config-version or the configuration's latest version, sets
what the fleet runs, and the server starts a rollout to it.

```
o2 fleet update <name-or-id> [flags]
```

### Examples

```
  o2 fleet update edge --name edge-eu --yes
  o2 fleet update edge --config-id edge-otel --yes
```

### Options

```
      --config-id string       ID of the configuration the fleet runs; setting it starts a rollout
      --config-version int     with --config-id: the version to run (default: its latest)
  -h, --help                   help for update
      --name string            new name of the fleet
      --settings-file string   JSON or YAML of the fleet's overrides, replacing all of them; a field left out inherits the organization default
      --yes                    confirm changing the fleet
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

