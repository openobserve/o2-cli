---
page_title: "o2 report get"
description: |-
  Show a report
---

## o2 report get

Show a report

### Synopsis

Show a report, given by ID or by name. Names are unique only within a folder,
so pass --folder when the name is used in several.

```
o2 report get <report-id-or-name> [flags]
```

### Examples

```
  o2 report get weekly-errors -o json
  o2 report get 3NipTm7LklT8mNL4RAgBKdbRhaI
```

### Options

```
      --folder string   reports folder (name or ID) to look for the report in
  -h, --help            help for get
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

* [o2 report](o2_report.md)	 - Manage scheduled dashboard reports

