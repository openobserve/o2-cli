---
page_title: "o2 role"
description: |-
  Manage custom roles and their permissions (Enterprise with OpenFGA)
---

## o2 role

Manage custom roles and their permissions (Enterprise with OpenFGA)

### Synopsis

Manage custom roles: named sets of permissions on resources, granted to users
and groups. They need OpenObserve Enterprise or Cloud with OpenFGA on
(O2_OPENFGA_ENABLED=true); open source answers that the feature requires
Enterprise, and Enterprise without OpenFGA that it is switched off.

Names may hold only letters, digits and underscores; the server would rewrite
any other character, so the CLI refuses such names. A permission is written
OBJECT=PERMISSION, where OBJECT is a resource type such as stream (every
stream of the organization) or one object such as stream:app_logs, and
PERMISSION is AllowAll, AllowGet, AllowList, AllowPost, AllowPut or
AllowDelete. 'o2 resources list' shows the resource types.

Every change needs --yes. update reads the role first and sends only the
difference: grants and users it lacks are added, and only those it holds are
removed.

### Options

```
  -h, --help   help for role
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line
* [o2 role create](o2_role_create.md)	 - Create a custom role, optionally with permissions and users
* [o2 role delete](o2_role_delete.md)	 - Delete a custom role; its users and groups lose its permissions
* [o2 role get](o2_role_get.md)	 - Show a custom role with its permissions and users
* [o2 role list](o2_role_list.md)	 - List custom roles
* [o2 role permissions](o2_role_permissions.md)	 - List the permissions a custom role grants
* [o2 role update](o2_role_update.md)	 - Add or remove a role's permissions and users
* [o2 role users](o2_role_users.md)	 - List the users a custom role is assigned to directly

