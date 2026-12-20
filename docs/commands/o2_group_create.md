---
page_title: "o2 group create"
description: |-
  Create a group, optionally with members and roles
---

## o2 group create

Create a group, optionally with members and roles

### Synopsis

Create a group. It is created empty and --user and --role are added
afterwards, because OpenObserve lists a group only when it is created without
users. A name that already exists is refused.

```
o2 group create <name> [flags]
```

### Examples

```
  o2 group create sre --user jane@example.com --role readers --yes
```

### Options

```
  -h, --help           help for create
      --role strings   custom role the members share, repeatable
      --user strings   member email, repeatable
      --yes            confirm creating the group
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

* [o2 group](o2_group.md)	 - Manage user groups and the custom roles they share (Enterprise with OpenFGA)

