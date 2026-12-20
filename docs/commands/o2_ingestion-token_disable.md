---
page_title: "o2 ingestion-token disable"
description: |-
  Revoke an ingestion token; the closest thing to a delete
---

## o2 ingestion-token disable

Revoke an ingestion token; the closest thing to a delete

### Synopsis

Disable an ingestion token, which revokes it: data sent with it is refused.
OpenObserve has no delete; the record and its name stay, and the name can never
be reused. 'enable' accepts the token again.

```
o2 ingestion-token disable <name> [flags]
```

### Examples

```
  o2 ingestion-token disable collectors --yes
```

### Options

```
  -h, --help   help for disable
      --yes    confirm disable the token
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

* [o2 ingestion-token](o2_ingestion-token.md)	 - Manage ingestion tokens, the credentials data is sent with

