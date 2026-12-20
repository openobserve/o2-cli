---
page_title: "o2 group"
description: |-
  Manage user groups and the custom roles they share (Enterprise with OpenFGA)
---

## o2 group

Manage user groups and the custom roles they share (Enterprise with OpenFGA)

### Synopsis

Manage user groups: members that share custom roles. They need OpenObserve
Enterprise or Cloud with OpenFGA on (O2_OPENFGA_ENABLED=true).

Names may hold only letters, digits and underscores. A group is created empty
and members and roles are added afterwards, because OpenObserve lists a group
only when it is created without users. Every change needs --yes; update reads
the group first and sends only the difference.

### Options

```
  -h, --help   help for group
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
* [o2 group create](o2_group_create.md)	 - Create a group, optionally with members and roles
* [o2 group delete](o2_group_delete.md)	 - Delete a group; its members lose the roles it gave them
* [o2 group get](o2_group_get.md)	 - Show a group's members and roles
* [o2 group list](o2_group_list.md)	 - List user groups
* [o2 group update](o2_group_update.md)	 - Add or remove a group's members and roles

