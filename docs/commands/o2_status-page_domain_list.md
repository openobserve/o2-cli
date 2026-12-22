---
page_title: "o2 status-page domain list"
description: |-
  List a status page's custom domains, with the DNS record each needs and its state
---

## o2 status-page domain list

List a status page's custom domains, with the DNS record each needs and its state

### Synopsis

List the custom domains of a status page, given by name or ID, with the DNS
record each one needs and where verification and serving stand. Claims the
server has released are left out.

```
o2 status-page domain list <page> [flags]
```

### Examples

```
  o2 status-page domain list "Acme status"
  o2 status-page domain list 2zL9uP0mTjYk2b8m3pQf1xWvR7a -o json
```

### Options

```
  -h, --help   help for list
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

* [o2 status-page domain](o2_status-page_domain.md)	 - Read the custom domains a status page is served on, and re-check their DNS (Enterprise)

