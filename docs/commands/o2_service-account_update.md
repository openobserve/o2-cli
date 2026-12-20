---
page_title: "o2 service-account update"
description: |-
  Change a service account's names or custom roles
---

## o2 service-account update

Change a service account's names or custom roles

### Synopsis

Change what the flags name and leave the rest. --custom-role replaces the
account's custom roles and --clear-custom-roles revokes them all; both need
Enterprise or Cloud.

```
o2 service-account update <email> [flags]
```

### Examples

```
  o2 service-account update ci@example.com --first-name Pipeline --yes
```

### Options

```
      --clear-custom-roles    revoke every custom role of the account
      --custom-role strings   custom role, repeatable; replaces the account's custom roles
      --first-name string     first name
  -h, --help                  help for update
      --last-name string      last name
      --yes                   confirm updating the service account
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

* [o2 service-account](o2_service-account.md)	 - Manage service accounts and their API tokens

