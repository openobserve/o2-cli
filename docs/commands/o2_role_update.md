---
page_title: "o2 role update"
description: |-
  Add or remove a role's permissions and users
---

## o2 role update

Add or remove a role's permissions and users

### Synopsis

Change a role's permissions and users. The role is read first and only the
difference is sent: a permission or user it already has is not added again, and
one it lacks is not removed.

```
o2 role update <name> [flags]
```

### Examples

```
  o2 role update readers --add-permission dashboard=AllowGet --remove-permission stream:app_logs=AllowGet --yes
  o2 role update readers --add-user bob@example.com --remove-user jane@example.com --yes
```

### Options

```
      --add-permission strings      grant OBJECT=PERMISSION, repeatable
      --add-user strings            assign the role to this email, repeatable
  -h, --help                        help for update
      --remove-permission strings   revoke OBJECT=PERMISSION, repeatable
      --remove-user strings         take the role from this email, repeatable
      --yes                         confirm updating the role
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

