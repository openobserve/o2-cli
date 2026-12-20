---
page_title: "o2 oncall member remove"
description: |-
  Take a user off a team
---

## o2 oncall member remove

Take a user off a team

### Synopsis

Take a user off an on-call team. OpenObserve Enterprise deletes a team whose
last member leaves, with its schedule, policy and ownership rules, so removing
the last member needs --yes.

```
o2 oncall member remove <email> [flags]
```

### Examples

```
  o2 oncall member remove alice@example.com --team payments
```

### Options

```
  -h, --help          help for remove
      --team string   team name or ID (required)
      --yes           confirm removing the team's last member, which deletes the team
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

* [o2 oncall member](o2_oncall_member.md)	 - Manage the members of an on-call team

