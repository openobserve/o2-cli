---
page_title: "o2 oncall routing set"
description: |-
  Make a team the default for incidents no ownership rule claims, or clear it
---

## o2 oncall routing set

Make a team the default for incidents no ownership rule claims, or clear it

```
o2 oncall routing set [flags]
```

### Examples

```
  o2 oncall routing set --team payments --yes
  o2 oncall routing set --team-id 3NjlKwU3F7fgMUL9IVsNGGjmdxB --yes
  o2 oncall routing set --clear --yes
```

### Options

```
      --clear            leave the organization without a default team
  -h, --help             help for set
      --team string      name of the team
      --team-id string   ID of the team
      --yes              confirm changing where unclaimed incidents of the whole organization go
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

* [o2 oncall routing](o2_oncall_routing.md)	 - Show and set the organization's default on-call team (Enterprise)

