---
page_title: "o2 downtime move"
description: |-
  Move a downtime to another downtimes folder, keeping its ID
---

## o2 downtime move

Move a downtime to another downtimes folder, keeping its ID

```
o2 downtime move <name-or-id> [flags]
```

### Examples

```
  o2 downtime move db-upgrade --to-folder Maintenance
```

### Options

```
      --folder string      downtimes folder (name or ID) the downtime is in, when its name is used in several
  -h, --help               help for move
      --to-folder string   downtimes folder (name or ID) to move to; it must exist (required)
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

* [o2 downtime](o2_downtime.md)	 - Manage downtimes, which mute alerts for a window (Enterprise)

