---
page_title: "o2 alert delete"
description: |-
  Delete an alert (by name or from file)
---

## o2 alert delete

Delete an alert (by name or from file)

### Synopsis

The alert is given by name or ID. Without --folder, the organization-wide alert
list and every alert folder the account can see are searched, because the
organization-wide list leaves out alerts a service account reaches only through
a folder grant. A name found in several folders is an error that lists them;
pass --folder or the ID.

```
o2 alert delete [alert-name] [flags]
```

### Options

```
  -f, --file string     extract alert name, organization and folder from file
      --folder string   folder to search for the alert (service accounts may need this; with --file, default the file's folderName or folderId, and another folder is refused)
  -h, --help            help for delete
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

