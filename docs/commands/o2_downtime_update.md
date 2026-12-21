---
page_title: "o2 downtime update"
description: |-
  Replace a downtime's definition, keeping its ID
---

## o2 downtime update

Replace a downtime's definition, keeping its ID

### Synopsis

Replace a downtime's definition. It keeps its ID. Once a downtime has started
the server lets only its end change.

A raw file is sent with the stored version and folder unless it gives a
version. With --crd a folderName or folderId that differs moves the downtime.

```
o2 downtime update [name-or-id] [flags]
```

### Examples

```
  o2 downtime update db-upgrade -f downtime.json
  o2 downtime update -f downtime.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     raw API JSON, or a Downtime CRD with --crd; - reads stdin (required)
      --folder string   downtimes folder (name or ID) the downtime is in, when its name is used in several
  -h, --help            help for update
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

