---
page_title: "o2 oncall team"
description: |-
  Manage on-call teams
---

## o2 oncall team

Manage on-call teams

### Options

```
  -h, --help   help for team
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
* [o2 oncall team create](o2_oncall_team_create.md)	 - Create an on-call team
* [o2 oncall team delete](o2_oncall_team_delete.md)	 - Delete an on-call team with its members, schedule, policy and ownership rules
* [o2 oncall team get](o2_oncall_team_get.md)	 - Show an on-call team with its members
* [o2 oncall team list](o2_oncall_team_list.md)	 - List on-call teams
* [o2 oncall team update](o2_oncall_team_update.md)	 - Change an on-call team, keeping its ID

