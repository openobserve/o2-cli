---
page_title: "o2 ratelimit update"
description: |-
  Set request thresholds; operations the file leaves out keep their rules
---

## o2 ratelimit update

Set request thresholds; operations the file leaves out keep their rules

### Synopsis

Set request thresholds. The file maps API module names, as 'o2 ratelimit
modules' lists them, to operations and thresholds, for example
{"Alerts": {"create": 10, "list": 50}}; operations the file leaves out keep
their rules. Every threshold must be a whole number: a null or blank one, or
a module without operations, is refused, since 0 means no limit. With --role
the rules apply to that role and may not exceed the module-level ones.

```
o2 ratelimit update [flags]
```

### Examples

```
  o2 ratelimit update -f rules.json --yes
  o2 ratelimit update -f rules.json --role editor --yes
```

### Options

```
  -f, --file string       JSON or YAML object such as {"Alerts": {"create": 10}}; - reads stdin (required)
      --global            the instance-wide default rules instead of the organization's
  -h, --help              help for update
      --interval string   thresholds per second, minute or hour (default: the server's, second)
      --role string       update this role's rules instead of the module-level ones
      --yes               confirm changing the API rate limits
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

* [o2 ratelimit](o2_ratelimit.md)	 - Show and change the server's API rate limit rules (Enterprise)

