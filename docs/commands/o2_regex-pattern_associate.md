---
page_title: "o2 regex-pattern associate"
description: |-
  Apply a pattern to a stream field, or change how it applies
---

## o2 regex-pattern associate

Apply a pattern to a stream field, or change how it applies

### Synopsis

Apply a regex pattern to a field of an existing stream. --policy says what
happens to matching text (Redact, Hash, DropField or Detect) and --apply-at
when (AtIngestion, AtSearch or Both). Applying the same pattern to the same
field again changes its policy and apply-at in place.

```
o2 regex-pattern associate <pattern-name-or-id> [flags]
```

### Examples

```
  o2 regex-pattern associate emails --stream app_logs --field message --policy Redact
  o2 regex-pattern associate emails --stream app_logs --field message --policy Hash --apply-at Both
```

### Options

```
      --apply-at string   AtIngestion, AtSearch or Both (default "AtIngestion")
      --field string      stream field the pattern scans (required)
  -h, --help              help for associate
      --policy string     Redact, Hash, DropField or Detect (required)
      --stream string     stream name (required)
      --type string       stream type: logs, metrics or traces (default "logs")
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

