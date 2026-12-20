---
page_title: "o2 report update"
description: |-
  Replace a report from raw API JSON, keeping its ID
---

## o2 report update

Replace a report from raw API JSON, keeping its ID

### Synopsis

Replace a report with the file's definition. The report keeps its ID; give the
whole report, as 'o2 report get -o json' prints it, not only the fields to
change. --to-folder moves it to another reports folder, which must exist.

```
o2 report update <report-id-or-name> [flags]
```

### Examples

```
  o2 report update weekly-errors -f report.json
  o2 report update 3NipTm7LklT8mNL4RAgBKdbRhaI -f report.json --to-folder archive
```

### Options

```
  -f, --file string        report as raw API JSON (required)
      --folder string      reports folder (name or ID) to look for the report in
  -h, --help               help for update
      --to-folder string   reports folder (name or ID) to move the report to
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

