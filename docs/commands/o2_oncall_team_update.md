---
page_title: "o2 oncall team update"
description: |-
  Change an on-call team, keeping its ID
---

## o2 oncall team update

Change an on-call team, keeping its ID

### Synopsis

Change an on-call team's name, timezone or description; flags not given keep
their value. With -f and --crd the team is made to match an OncallTeam CRD as
the operator does it: members not listed are removed, and the schedule,
escalation policy and channel are replaced when the file sets them.

```
o2 oncall team update [team-name-or-id] [flags]
```

### Examples

```
  o2 oncall team update payments --description "Payments on-call"
  o2 oncall team update -f team.yaml --crd
```

### Options

```
      --crd                  update from --file
      --description string   new description; empty clears it
  -f, --file string          with --crd: OncallTeam CRD YAML; - reads stdin
  -h, --help                 help for update
      --name string          new name
      --timezone string      new IANA timezone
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

* [o2 oncall team](o2_oncall_team.md)	 - Manage on-call teams

