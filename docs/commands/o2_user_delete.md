---
page_title: "o2 user delete"
description: |-
  Remove a user from the organization
---

## o2 user delete

Remove a user from the organization

### Synopsis

Remove a user from the organization. The account the CLI signs in with is refused unless --self is given.

```
o2 user delete <email> [flags]
```

### Examples

```
  o2 user delete jane@example.com --yes
```

### Options

```
  -h, --help   help for delete
      --self   allow removing the account the CLI signs in with
      --yes    confirm removing the user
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

* [o2 user](o2_user.md)	 - Manage the organization's users and their roles

