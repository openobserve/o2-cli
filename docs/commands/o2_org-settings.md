---
page_title: "o2 org-settings"
description: |-
  Show and change the organization's settings
---

## o2 org-settings

Show and change the organization's settings

### Synopsis

Show and change the organization's settings: the scrape interval metrics
queries align to, the trace and span ID fields, theme colors, streaming
search, the usage stream, cross links and, on Enterprise, the SSO claim parser
function. Two settings, streaming_aggregation_enabled and
min_auto_refresh_interval, come from the server's environment and are shown
as read-only.

They are also the OrgSettings kind of export, apply and diff, which is
exported only when --kind names it and applied only with --yes.

### Options

```
  -h, --help   help for org-settings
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
* [o2 org-settings get](o2_org-settings_get.md)	 - Show the organization's settings
* [o2 org-settings set](o2_org-settings_set.md)	 - Change some of the organization's settings, keeping the others

