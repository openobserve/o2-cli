---
page_title: "o2 user create"
description: |-
  Create a user with a password read from a file or stdin
---

## o2 user create

Create a user with a password read from a file or stdin

### Synopsis

Create a user in the organization. The password comes from --password-file or
--password-stdin. --role must be a built-in role the server offers ('o2 user
roles'); --custom-role needs Enterprise or Cloud. An email that already has an
account elsewhere is refused; add it with 'o2 user add-to-org'.

```
o2 user create [flags]
```

### Examples

```
  o2 user create --email jane@example.com --role admin --password-file ./jane.pw --yes
  printf '%s' "$PW" | o2 user create --email ci@example.com --role editor --custom-role readers --password-stdin --yes
```

### Options

```
      --custom-role strings    custom role, repeatable; needs Enterprise or Cloud
      --email string           the user's email, used to sign in (required)
      --first-name string      first name
  -h, --help                   help for create
      --last-name string       last name
      --password-file string   read the password from this file
      --password-stdin         read the password from stdin
      --role string            built-in role, one 'o2 user roles' lists
      --yes                    confirm creating the user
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

