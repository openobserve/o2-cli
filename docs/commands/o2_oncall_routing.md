---
page_title: "o2 oncall routing"
description: |-
  Show and set the organization's default on-call team (Enterprise)
---

## o2 oncall routing

Show and set the organization's default on-call team (Enterprise)

### Synopsis

Show and set the organization's default on-call team, which receives every
incident no ownership rule claims. The server refuses to delete a team while
it is the default, so clear it first with 'o2 oncall routing set --clear'.

It needs OpenObserve Enterprise with on-call on. It is also the
OncallRoutingConfig kind of export, apply and diff.

### Options

```
  -h, --help   help for routing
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
* [o2 oncall routing get](o2_oncall_routing_get.md)	 - Show the default on-call team
* [o2 oncall routing set](o2_oncall_routing_set.md)	 - Make a team the default for incidents no ownership rule claims, or clear it

