---
page_title: "o2 oncall team create"
description: |-
  Create an on-call team
---

## o2 oncall team create

Create an on-call team

### Synopsis

Create an on-call team. --member adds users of the organization by email and
defaults to none; newer servers refuse a team created without members, so give
at least one there. The server gives every new team a default escalation
policy.

With -f and --crd the team is created from an OncallTeam CRD with its members,
schedule, escalation policy and channel; emailFrom reads an email from a
Secret document of the same file.

```
o2 oncall team create [name] [flags]
```

### Examples

```
  o2 oncall team create payments --timezone Europe/Berlin --member alice@example.com
  o2 oncall team create -f team.yaml --crd
```

### Options

```
      --crd                  create from --file, with members, schedule, escalation policy and channel
      --description string   free text about the team
  -f, --file string          with --crd: OncallTeam CRD YAML, with the Secrets its emailFrom names; - reads stdin
  -h, --help                 help for create
      --member strings       email of a user of the organization to add, repeatable; none by default
      --timezone string      IANA timezone the team's schedule is read in (default "UTC")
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

