---
page_title: "o2 report"
description: |-
  Manage scheduled dashboard reports
---

## o2 report

Manage scheduled dashboard reports

### Synopsis

Create, update, delete, and show scheduled dashboard reports.

Reports are raw API JSON (the /api/v2 reports API) and live in reports folders;
there is no operator CRD for them. Saving a report needs no report server, but
running one does: the server renders it through the report server named by
ZO_REPORT_SERVER_URL. A server with that setting empty renders reports itself
and refuses to save one unless headless Chrome and the report user are set up,
and SMTP when the report has recipients; the error names what is missing.

### Options

```
  -h, --help   help for report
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
* [o2 report create](o2_report_create.md)	 - Create a report from raw API JSON
* [o2 report delete](o2_report_delete.md)	 - Delete a report
* [o2 report get](o2_report_get.md)	 - Show a report
* [o2 report list](o2_report_list.md)	 - List reports
* [o2 report update](o2_report_update.md)	 - Replace a report from raw API JSON, keeping its ID

