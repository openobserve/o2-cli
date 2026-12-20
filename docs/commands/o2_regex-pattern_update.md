---
page_title: "o2 regex-pattern update"
description: |-
  Change a regex pattern's expression, keeping its ID
---

## o2 regex-pattern update

Change a regex pattern's expression, keeping its ID

### Synopsis

Change a regex pattern's expression. The server keeps the pattern's name and
description; only the expression changes, and the stream fields it applies to
use the new one.

```
o2 regex-pattern update [name-or-id] [flags]
```

### Examples

```
  o2 regex-pattern update emails -f pattern.json
  o2 regex-pattern update -f pattern.yaml --crd
```

### Options

```
      --crd           read --file as Kubernetes CRD YAML
  -f, --file string   raw API JSON, or a RegexPattern CRD with --crd; - reads stdin (required)
  -h, --help          help for update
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

* [o2 regex-pattern](o2_regex-pattern.md)	 - Manage regex patterns and the stream fields they apply to (Enterprise)

