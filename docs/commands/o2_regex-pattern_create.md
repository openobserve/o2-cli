---
page_title: "o2 regex-pattern create"
description: |-
  Create regex patterns from a file
---

## o2 regex-pattern create

Create regex patterns from a file

### Synopsis

Create regex patterns. The file is raw API JSON with name, description and
pattern, or RegexPattern CRD YAML with --crd. The expression uses the Hyperscan
(Vectorscan) dialect: no backreferences or lookaround. Names are unique in the
organization and cannot contain ':'; the server cannot rename a pattern or
change its description later.

```
o2 regex-pattern create [flags]
```

### Examples

```
  o2 regex-pattern create -f pattern.json
  o2 regex-pattern create -f pattern.yaml --crd
```

### Options

```
      --crd           read --file as Kubernetes CRD YAML
  -f, --file string   raw API JSON, or RegexPattern CRD YAML with --crd; - reads stdin (required)
  -h, --help          help for create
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

