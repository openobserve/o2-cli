---
page_title: "o2 status-page domain verify"
description: |-
  Check a custom domain's DNS record now, which keeps an unverified claim for 7 more days
---

## o2 status-page domain verify

Check a custom domain's DNS record now, which keeps an unverified claim for 7 more days

### Synopsis

Ask OpenObserve to check a custom domain's DNS record now. It changes no page
or claim setting; an unverified claim is kept for 7 more days. A refused check
is reported as a missing claim only when the request was refused and no page of
the organization lists the claim.

```
o2 status-page domain verify <domain-id> [flags]
```

### Examples

```
  o2 status-page domain verify 2zM0hQ3rVb1nYk8sT5wLd9cXfAe
  o2 status-page domain verify 2zM0hQ3rVb1nYk8sT5wLd9cXfAe -o json
```

### Options

```
  -h, --help   help for verify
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

