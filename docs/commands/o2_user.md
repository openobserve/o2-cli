---
page_title: "o2 user"
description: |-
  Manage the organization's users and their roles
---

## o2 user

Manage the organization's users and their roles

### Synopsis

Manage the users of an organization: who can sign in and with which role.

Every change needs --yes; without it nothing is sent. A password is read only
from a file (--password-file) or from stdin (--password-stdin), never from a
flag, so it stays out of shell history and process lists.

--role is a built-in role the server offers ('o2 user roles' lists them). The
open source edition offers only admin; Enterprise without OpenFGA also only
admin; with OpenFGA it offers more. The CLI refuses a role the server does not
list, because OpenObserve turns an unknown role into Admin. --custom-role names
custom roles ('o2 role list') and needs OpenObserve Enterprise or Cloud.

List and get never print a token the server sends with a user.

### Options

```
  -h, --help   help for user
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
* [o2 user add-to-org](o2_user_add-to-org.md)	 - Make an existing user a member of another organization
* [o2 user create](o2_user_create.md)	 - Create a user with a password read from a file or stdin
* [o2 user delete](o2_user_delete.md)	 - Remove a user from the organization
* [o2 user get](o2_user_get.md)	 - Show a user, without a token
* [o2 user list](o2_user_list.md)	 - List the organization's users, without tokens
* [o2 user roles](o2_user_roles.md)	 - List the built-in roles the server offers for users
* [o2 user update](o2_user_update.md)	 - Change a user's names, role, custom roles or password

