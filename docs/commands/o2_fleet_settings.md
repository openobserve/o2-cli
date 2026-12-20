---
page_title: "o2 fleet settings"
description: |-
  Show and change the organization's fleet settings
---

## o2 fleet settings

Show and change the organization's fleet settings

### Options

```
  -h, --help   help for settings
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
* [o2 fleet settings get](o2_fleet_settings_get.md)	 - Show the fleet settings
* [o2 fleet settings set](o2_fleet_settings_set.md)	 - Change fleet settings; fields the file leaves out keep their values

