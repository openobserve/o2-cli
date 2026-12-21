---
page_title: "o2 fleet"
description: |-
  Manage collector fleets, their configurations and enrollment tokens (Enterprise)
---

## o2 fleet

Manage collector fleets, their configurations and enrollment tokens (Enterprise)

### Synopsis

Manage OpenTelemetry collector fleets: fleets of collectors, the collector
configurations they run as published versions, the enrollment tokens
collectors join a fleet with, and the organization's fleet settings.

Fleet management needs OpenObserve Enterprise v1.2.0. With O2_FLEET_ENABLED
off, reads still work and writes are refused. FleetSettings, FleetConfig and
Fleet are export kinds, exported only when --kind names them; enrollment
tokens are never exported.

### Options

```
  -h, --help   help for fleet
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line
* [o2 fleet config](o2_fleet_config.md)	 - Manage collector configurations and their published versions
* [o2 fleet create](o2_fleet_create.md)	 - Create a fleet, optionally running a configuration version
* [o2 fleet delete](o2_fleet_delete.md)	 - Delete a fleet that has no collectors and no unrevoked tokens
* [o2 fleet get](o2_fleet_get.md)	 - Show a fleet
* [o2 fleet list](o2_fleet_list.md)	 - List fleets
* [o2 fleet settings](o2_fleet_settings.md)	 - Show and change the organization's fleet settings
* [o2 fleet token](o2_fleet_token.md)	 - Manage the enrollment tokens collectors join fleets with
* [o2 fleet update](o2_fleet_update.md)	 - Rename a fleet, replace its overrides, or roll it to a configuration version

