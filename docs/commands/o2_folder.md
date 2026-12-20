---
page_title: "o2 folder"
description: |-
  Manage OpenObserve folders
---

## o2 folder

Manage OpenObserve folders

### Synopsis

Manage folders of alerts, dashboards, reports and the other folder types.

Folders are namespaced by type: "Infrastructure" for alerts and
"Infrastructure" for dashboards are different folders, so pass --type for
anything but alert folders. A service account sees only the folders its role
grants. Update and delete take the folder ID; the default folder and folders
that still hold resources cannot be deleted.

### Options

```
  -h, --help   help for folder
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
* [o2 folder create](o2_folder_create.md)	 - Create a new folder
* [o2 folder delete](o2_folder_delete.md)	 - Delete a folder
* [o2 folder get](o2_folder_get.md)	 - Get folder details
* [o2 folder list](o2_folder_list.md)	 - List folders
* [o2 folder update](o2_folder_update.md)	 - Update folder details

