---
page_title: "o2 fleet token revoke"
description: |-
  Revoke an enrollment token and disconnect the collectors that enrolled with it
---

## o2 fleet token revoke

Revoke an enrollment token and disconnect the collectors that enrolled with it

### Synopsis

Revoke an enrollment token. OpenObserve has no delete for tokens: a revoked
token stays listed, with its name taken, until its fleet is deleted. Revoking
also disconnects the collectors that enrolled with it.

```
o2 fleet token revoke <id> [flags]
```

### Examples

```
  o2 fleet token revoke 3NjlOvysWViGy1IJKOy24U35wPO --yes
```

### Options

```
  -h, --help   help for revoke
      --yes    confirm revoking the token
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

* [o2 fleet token](o2_fleet_token.md)	 - Manage the enrollment tokens collectors join fleets with

