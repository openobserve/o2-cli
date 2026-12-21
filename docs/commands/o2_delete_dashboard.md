---
page_title: "o2 delete dashboard"
description: |-
  Delete a dashboard (by ID or title from file)
---

## o2 delete dashboard

Delete a dashboard (by ID or title from file)

### Synopsis

Delete a dashboard by ID, or with -f every dashboard with the file's title in
the file's folder. --folder is looked up and never created.

```
o2 delete dashboard [dashboard-id] [flags]
```

### Options

```
  -f, --file string     extract dashboard title, organization and folder from file and lookup ID
      --folder string   folder name or ID (default: found by searching; with --file, the file's folder, and another folder is refused)
  -h, --help            help for dashboard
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

* [o2 delete](o2_delete.md)	 - Delete OpenObserve resources

