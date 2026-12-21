---
page_title: "o2 user update"
description: |-
  Change a user's names, role, custom roles or password
---

## o2 user update

Change a user's names, role, custom roles or password

### Synopsis

Change what the flags name and leave the rest. --custom-role replaces the
user's custom roles and --clear-custom-roles revokes them all; both send the
user's role along, so a role the server does not offer must be replaced with
--role. A new password comes from --password-file or --password-stdin.

```
o2 user update <email> [flags]
```

### Examples

```
  o2 user update jane@example.com --role editor --yes
  o2 user update jane@example.com --password-file ./jane.pw --yes
```

### Options

```
      --clear-custom-roles     revoke every custom role of the user
      --custom-role strings    custom role, repeatable; needs Enterprise or Cloud
      --first-name string      first name
  -h, --help                   help for update
      --last-name string       last name
      --password-file string   read the new password from this file
      --password-stdin         read the new password from stdin
      --role string            built-in role, one 'o2 user roles' lists
      --yes                    confirm updating the user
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

