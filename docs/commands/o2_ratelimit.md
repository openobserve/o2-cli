---
page_title: "o2 ratelimit"
description: |-
  Show and change the server's API rate limit rules (Enterprise)
---

## o2 ratelimit

Show and change the server's API rate limit rules (Enterprise)

### Synopsis

Show and change the API rate limit rules: how many requests per second (or
--interval minute or hour) an organization, or a role in it, may send to each
API module operation; 0 means no limit. --global works on the defaults of
organizations without their own rules.

The routes live under the _meta organization, so only root or an admin of
_meta may use them. OpenObserve Enterprise stores rules whatever its
O2_RATE_LIMIT_ENABLED setting, but enforces them only when it is on, which
needs a NATS queue. Rate limit rules are never exported.

### Options

```
  -h, --help   help for ratelimit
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
* [o2 ratelimit list](o2_ratelimit_list.md)	 - List the module-level rules of the organization, or the instance defaults
* [o2 ratelimit modules](o2_ratelimit_modules.md)	 - List the API modules rules can name
* [o2 ratelimit roles](o2_ratelimit_roles.md)	 - List the rules of one role
* [o2 ratelimit update](o2_ratelimit_update.md)	 - Set request thresholds; operations the file leaves out keep their rules

