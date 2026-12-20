---
page_title: "o2 oncall ownership"
description: |-
  Manage the rules that give teams ownership of dimension paths
---

## o2 oncall ownership

Manage the rules that give teams ownership of dimension paths

### Options

```
  -h, --help   help for ownership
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

* [o2 oncall](o2_oncall.md)	 - Manage on-call teams, their members, schedules, escalation and ownership (Enterprise)
* [o2 oncall ownership create](o2_oncall_ownership_create.md)	 - Give a team ownership of a dimension path
* [o2 oncall ownership delete](o2_oncall_ownership_delete.md)	 - Delete an ownership rule
* [o2 oncall ownership list](o2_oncall_ownership_list.md)	 - List ownership rules
* [o2 oncall ownership update](o2_oncall_ownership_update.md)	 - Change a rule's team or dimensions, keeping its ID

