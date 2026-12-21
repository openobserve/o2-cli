---
page_title: "o2 oncall ownership create"
description: |-
  Give a team ownership of a dimension path
---

## o2 oncall ownership create

Give a team ownership of a dimension path

### Synopsis

Give a team ownership of a path of dimensions, such as service=checkout. Every
--dimension must match; a value ending in * claims a prefix. A path another
rule already claims is refused.

```
o2 oncall ownership create [flags]
```

### Examples

```
  o2 oncall ownership create --team payments --dimension service=checkout --dimension env=prod
```

### Options

```
      --dimension strings   KEY=VALUE that must match, repeatable (required)
  -h, --help                help for create
      --team string         team name or ID (required)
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

* [o2 oncall ownership](o2_oncall_ownership.md)	 - Manage the rules that give teams ownership of dimension paths

