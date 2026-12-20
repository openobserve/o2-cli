---
page_title: "o2 downtime create"
description: |-
  Create downtimes from a file
---

## o2 downtime create

Create downtimes from a file

### Synopsis

Create downtimes. The file is raw API JSON (name, targets, schedule with
starts_at and ends_at in microseconds), or Downtime CRD YAML with --crd, whose
targets may name folders by folderNames and alerts by alertRefs to Alert
documents of the same file.

A target with no folders and no IDs covers every folder of its module, which
mutes alerts across the organization. --folder takes a downtimes folder name
or ID and overrides the file's; a name that does not exist is created.

```
o2 downtime create [flags]
```

### Examples

```
  o2 downtime create -f downtime.json --folder Maintenance
  o2 downtime create -f downtime.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     raw API JSON, or Downtime CRD YAML (with the Alerts its alertRefs name) with --crd; - reads stdin (required)
      --folder string   downtimes folder (name or ID) to create in, created when missing; wins over the file's
  -h, --help            help for create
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

