---
page_title: "o2 get organization"
description: |-
  Get organization details or summary
---

## o2 get organization

Get organization details or summary

### Synopsis

Show an organization. With --summary, show its stream, function, dashboard,
alert and pipeline counts; with -o json or -o yaml, the summary is printed as
the server returns it.

```
o2 get organization <org-name> [flags]
```

### Options

```
  -h, --help      help for organization
      --summary   show organization summary statistics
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

* [o2 get](o2_get.md)	 - Get OpenObserve resources

