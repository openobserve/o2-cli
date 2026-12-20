---
page_title: "o2 report create"
description: |-
  Create a report from raw API JSON
---

## o2 report create

Create a report from raw API JSON

### Synopsis

Create a report from raw API JSON, as 'o2 report get -o json' prints it. The
server checks that every dashboard and tab it names exists. orgId is set to the
target organization, and the owner becomes the CLI's user. A report without
destinations only renders its dashboards; create it with "enabled": false to
keep it from running until it is ready. A name already used in the folder is an
error.

```
o2 report create [flags]
```

### Examples

```
  o2 report create -f report.json
  o2 report create -f report.json --folder weekly
```

### Options

```
  -f, --file string     report as raw API JSON (required)
      --folder string   reports folder (name or ID) to create it in, created when missing; default: default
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

* [o2 report](o2_report.md)	 - Manage scheduled dashboard reports

