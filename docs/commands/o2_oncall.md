---
page_title: "o2 oncall"
description: |-
  Manage on-call teams, their members, schedules, escalation and ownership (Enterprise)
---

## o2 oncall

Manage on-call teams, their members, schedules, escalation and ownership (Enterprise)

### Synopsis

Manage on-call teams: their members, schedule of rotations, escalation policy
and channel, and the ownership rules that route issues to a team by
dimensions such as service. They need OpenObserve Enterprise or Cloud with
on-call on; an open source server answers that the feature requires
Enterprise, and nothing is changed.

Teams are given by name or ID. Members are users of the organization, by
email. Routing rules are not managed here.

### Options

```
  -h, --help   help for oncall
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
* [o2 oncall channel](o2_oncall_channel.md)	 - Show or replace the alert destinations the team's pages are posted to
* [o2 oncall member](o2_oncall_member.md)	 - Manage the members of an on-call team
* [o2 oncall ownership](o2_oncall_ownership.md)	 - Manage the rules that give teams ownership of dimension paths
* [o2 oncall policy](o2_oncall_policy.md)	 - Show or replace the team's escalation policy
* [o2 oncall routing](o2_oncall_routing.md)	 - Show and set the organization's default on-call team (Enterprise)
* [o2 oncall schedule](o2_oncall_schedule.md)	 - Show or replace the team's rotations
* [o2 oncall team](o2_oncall_team.md)	 - Manage on-call teams

