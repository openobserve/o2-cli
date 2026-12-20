---
page_title: "o2 alert create"
description: |-
  Create a new alert
---

## o2 alert create

Create a new alert

### Synopsis

Create an alert from raw API JSON, or from an Alert CRD with --crd.

--folder takes a folder name or ID and overrides the file's folder. A name that
does not exist is created. For a raw file, the body's folder_id is set to match.

```
o2 alert create [flags]
```

### Options

```
      --crd             parse file as Kubernetes CRD format instead of raw API format
  -f, --file string     alert file (required)
      --folder string   folder name or ID (overrides folder_id in file)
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

* [o2 alert](o2_alert.md)	 - Manage OpenObserve alerts

