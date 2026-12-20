---
page_title: "o2 user roles"
description: |-
  List the built-in roles the server offers for users
---

## o2 user roles

List the built-in roles the server offers for users

### Synopsis

List the built-in roles --role accepts on this server. Custom roles, on
Enterprise and Cloud with OpenFGA, are listed by 'o2 role list'.

```
o2 user roles [flags]
```

### Examples

```
  o2 user roles -o json
```

### Options

```
  -h, --help   help for roles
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

