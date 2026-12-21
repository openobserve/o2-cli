---
page_title: "o2 fleet config"
description: |-
  Manage collector configurations and their published versions
---

## o2 fleet config

Manage collector configurations and their published versions

### Options

```
  -h, --help   help for config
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
* [o2 fleet config create](o2_fleet_config_create.md)	 - Create a configuration whose draft is the file; publish makes it a version
* [o2 fleet config delete](o2_fleet_config_delete.md)	 - Delete a configuration no fleet, collector or rollout uses
* [o2 fleet config get](o2_fleet_config_get.md)	 - Show a configuration, or with --yaml the YAML of its latest version
* [o2 fleet config list](o2_fleet_config_list.md)	 - List collector configurations
* [o2 fleet config publish](o2_fleet_config_publish.md)	 - Publish collector YAML as the configuration's next immutable version
* [o2 fleet config validate](o2_fleet_config_validate.md)	 - Check collector YAML against the organization's rules without saving it
* [o2 fleet config versions](o2_fleet_config_versions.md)	 - List a configuration's published versions

