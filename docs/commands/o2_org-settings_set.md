---
page_title: "o2 org-settings set"
description: |-
  Change some of the organization's settings, keeping the others
---

## o2 org-settings set

Change some of the organization's settings, keeping the others

### Synopsis

Change some of the organization's settings. Only the keys given are sent; the
server keeps every other setting. A key is the API name (scrape_interval) or
the OrgSettings CRD name (scrapeInterval).

--set KEY=VALUE reads the value as the setting's type; cross_links takes a
JSON list. -f takes a JSON or YAML object of the same keys. Theme colors and
max_series_per_query cannot be unset once set. It needs --yes, because the
settings apply to everyone in the organization.

```
o2 org-settings set [flags]
```

### Examples

```
  o2 org-settings set --set scrape_interval=30 --yes
  o2 org-settings set --set traceIdFieldName=traceId --set enable_streaming_search=true --yes
  o2 org-settings set -f settings.yaml --yes
```

### Options

```
  -f, --file string       JSON or YAML object of the settings to change; - reads stdin
  -h, --help              help for set
      --set stringArray   KEY=VALUE, repeatable; the key is the API or the CRD name
      --yes               confirm changing settings of the whole organization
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

* [o2 org-settings](o2_org-settings.md)	 - Show and change the organization's settings

