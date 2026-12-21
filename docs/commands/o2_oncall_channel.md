---
page_title: "o2 oncall channel"
description: |-
  Show or replace the alert destinations the team's pages are posted to
---

## o2 oncall channel

Show or replace the alert destinations the team's pages are posted to

### Options

```
  -h, --help   help for channel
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
* [o2 oncall channel get](o2_oncall_channel_get.md)	 - Show the alert destinations the team's pages are posted to as the API returns it
* [o2 oncall channel set](o2_oncall_channel_set.md)	 - Replace the alert destinations the team's pages are posted to with a raw API JSON body

