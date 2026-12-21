---
page_title: "o2 oncall channel set"
description: |-
  Replace the alert destinations the team's pages are posted to with a raw API JSON body
---

## o2 oncall channel set

Replace the alert destinations the team's pages are posted to with a raw API JSON body

### Synopsis

Replace one part of a team with a raw API JSON body, the form 'get -o json'
prints.

schedule: {"timezone": "UTC", "rotations": [...]}; each rotation has id, name
and shift_rules with members, shift_micros and anchor_micros.
policy: {"rungs": [...], "destinations": [...], "l0": {...}}; l0 left out takes
the server's defaults.
channel: {"destinations": [...]}; an empty list means the team has no channel,
and leaving destinations out puts the team back on its policy's.

```
o2 oncall channel set [flags]
```

### Examples

```
  o2 oncall channel set --team payments -f channel.json
```

### Options

```
  -f, --file string   raw API JSON body; - reads stdin (required)
  -h, --help          help for set
      --team string   team name or ID (required)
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

* [o2 oncall channel](o2_oncall_channel.md)	 - Show or replace the alert destinations the team's pages are posted to

