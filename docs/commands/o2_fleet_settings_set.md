---
page_title: "o2 fleet settings set"
description: |-
  Change fleet settings; fields the file leaves out keep their values
---

## o2 fleet settings set

Change fleet settings; fields the file leaves out keep their values

### Synopsis

Change the organization's fleet settings: target_collector_version,
restricted_components and fleet_defaults (heartbeat, offline and rollout
timing, health gate). The server replaces the whole object, so the file is
laid over the current settings and fields it leaves out keep their values;
null restores a built-in default.

```
o2 fleet settings set [flags]
```

### Examples

```
  o2 fleet settings set -f fleet-settings.json --yes
```

### Options

```
  -f, --file string   JSON or YAML object of the settings to change; - reads stdin (required)
  -h, --help          help for set
      --yes           confirm changing the fleet settings of the whole organization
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

* [o2 fleet settings](o2_fleet_settings.md)	 - Show and change the organization's fleet settings

