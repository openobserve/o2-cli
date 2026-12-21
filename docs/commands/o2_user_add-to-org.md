---
page_title: "o2 user add-to-org"
description: |-
  Make an existing user a member of another organization
---

## o2 user add-to-org

Make an existing user a member of another organization

### Synopsis

Make an existing user a member of the organization <org> (name or identifier)
with --role, and optionally custom roles there. A user who is already a member
is reported, not changed.

```
o2 user add-to-org <email> <org> [flags]
```

### Examples

```
  o2 user add-to-org jane@example.com staging --role admin --yes
```

### Options

```
      --custom-role strings   custom role in that organization, repeatable (Enterprise)
  -h, --help                  help for add-to-org
      --role string           built-in role in that organization (required)
      --yes                   confirm adding the user to the organization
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

