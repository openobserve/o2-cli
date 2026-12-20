---
page_title: "o2 alert move"
description: |-
  Move an alert to another folder, keeping its ID
---

## o2 alert move

Move an alert to another folder, keeping its ID

### Synopsis

Move an alert to another alert folder. The alert keeps its ID, history and
settings; only its folder changes.

--to-folder takes a folder name or ID and must already exist. The alert is
found by name or ID like 'o2 alert get'; pass --folder when the name exists in
several folders.

```
o2 alert move <alert-name-or-id> [flags]
```

### Examples

```
  o2 alert move high-error-rate --to-folder platform
  o2 alert move 3NdsTxWt4WZfdK4wBKxdIVXJqjt --to-folder 7123abc
```

### Options

```
      --folder string      folder to look for the alert in
  -h, --help               help for move
      --to-folder string   destination folder name or ID (required)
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

* [o2 alert](o2_alert.md)	 - Manage OpenObserve alerts

