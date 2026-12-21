---
page_title: "o2 role create"
description: |-
  Create a custom role, optionally with permissions and users
---

## o2 role create

Create a custom role, optionally with permissions and users

### Synopsis

Create a custom role. --permission grants OBJECT=PERMISSION and --user assigns
the role to a user by email; both are repeatable. A name that already exists is
refused.

```
o2 role create <name> [flags]
```

### Examples

```
  o2 role create readers --permission stream=AllowList --permission stream:app_logs=AllowGet --user jane@example.com --yes
```

### Options

```
  -h, --help                 help for create
      --permission strings   grant OBJECT=PERMISSION, repeatable
      --user strings         assign the role to this user's email, repeatable
      --yes                  confirm creating the role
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

* [o2 role](o2_role.md)	 - Manage custom roles and their permissions (Enterprise with OpenFGA)

