---
page_title: "o2 alert update"
description: |-
  Update an alert by name or ID (optional if name is in file)
---

## o2 alert update

Update an alert by name or ID (optional if name is in file)

### Synopsis

Update an alert in place from an Alert CRD file. The alert keeps its ID.

When the file's folderName (or folderId) differs from the alert's folder, the
alert is moved there first; that folder must already exist. The alert must
exist in the target organization (--org, the file's org, or the profile's);
otherwise nothing is changed. Other organizations are never searched.

```
o2 alert update [alert-name-or-id] [flags]
```

### Options

```
  -f, --file string   alert YAML file (required)
  -h, --help          help for update
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 alert](o2_alert.md)	 - Manage OpenObserve alerts

