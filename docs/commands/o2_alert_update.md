---
page_title: "o2 alert update"
description: |-
  Update an alert by name or ID (optional if name is in file)
---

## o2 alert update

Update an alert by name or ID (optional if name is in file)

### Synopsis

Update an alert in place. The alert keeps its ID.

By default the file is raw API JSON (as for 'o2 alert create'); it replaces the
alert and leaves it in its folder; use 'o2 alert move' to change the folder.
With --crd the file is an Alert CRD: when its folderName (or folderId) differs
from the alert's folder, the alert is moved there first, and that folder must
already exist.

The alert must exist in the target organization (--org, the file's
organization, or the profile's); otherwise nothing is changed. Other
organizations are never searched.

```
o2 alert update [alert-name-or-id] [flags]
```

### Options

```
      --crd           parse file as Kubernetes CRD format instead of raw API format
  -f, --file string   alert file: raw API JSON, or Kubernetes CRD YAML with --crd (required)
  -h, --help          help for update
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

