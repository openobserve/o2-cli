---
page_title: "o2 rum-token get"
description: |-
  Print the signed-in user's RUM token for the organization
---

## o2 rum-token get

Print the signed-in user's RUM token for the organization

### Synopsis

Print the RUM token that browser Real User Monitoring sends to the
organization. The server returns only the token of the user the CLI signs in
as, never another user's. The token is a credential: keep it out of logs.

```
o2 rum-token get [flags]
```

### Examples

```
  o2 rum-token get
  o2 rum-token get --org team-a -o json
```

### Options

```
  -h, --help   help for get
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

* [o2 rum-token](o2_rum-token.md)	 - Read the RUM token of the signed-in user

