---
page_title: "o2 status-page domain"
description: |-
  Read the custom domains a status page is served on, and re-check their DNS (Enterprise)
---

## o2 status-page domain

Read the custom domains a status page is served on, and re-check their DNS (Enterprise)

### Synopsis

Read the custom domains a status page is served on, and ask OpenObserve to
check their DNS records again. They need OpenObserve Enterprise or Cloud with
custom domains on (ZO_STATUS_PAGE_DOMAIN_TLS); an open source server answers
that the feature requires Enterprise. Claims are made and released through the
o2-k8s-operator's StatusPageDomain resource, never by the o2 CLI.

A claim proves ownership of its hostname by a DNS record: a TXT record when
the server terminates TLS behind a proxy, or a CNAME record with built-in TLS.
list shows the record each claim needs. A claim that is never verified is
released 7 days after its last check; verify checks now and moves that out by
7 days, and changes nothing else.

### Options

```
  -h, --help   help for domain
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

* [o2 status-page](o2_status-page.md)	 - Read status pages and their custom domains; the o2-k8s-operator writes them
* [o2 status-page domain list](o2_status-page_domain_list.md)	 - List a status page's custom domains, with the DNS record each needs and its state
* [o2 status-page domain verify](o2_status-page_domain_verify.md)	 - Check a custom domain's DNS record now, which keeps an unverified claim for 7 more days

