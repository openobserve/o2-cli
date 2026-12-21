---
page_title: "o2 group update"
description: |-
  Add or remove a group's members and roles
---

## o2 group update

Add or remove a group's members and roles

### Synopsis

Change a group's members and roles. The group is read first and only the
difference is sent.

```
o2 group update <name> [flags]
```

### Examples

```
  o2 group update sre --add-user bob@example.com --remove-role readers --add-role writers --yes
```

### Options

```
      --add-role strings      grant this custom role to the members, repeatable
      --add-user strings      add this member email, repeatable
  -h, --help                  help for update
      --remove-role strings   take this custom role from the group, repeatable
      --remove-user strings   remove this member email, repeatable
      --yes                   confirm updating the group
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

