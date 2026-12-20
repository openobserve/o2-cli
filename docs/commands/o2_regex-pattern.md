---
page_title: "o2 regex-pattern"
description: |-
  Manage regex patterns and the stream fields they apply to (Enterprise)
---

## o2 regex-pattern

Manage regex patterns and the stream fields they apply to (Enterprise)

### Synopsis

Manage regex patterns and the stream fields they apply to. Patterns redact,
hash, drop or detect matching text at ingestion, at search, or both. They need
OpenObserve Enterprise or Cloud; an open source server answers that the
feature requires Enterprise, and nothing is changed.

'associations' lists the patterns a stream's fields use; 'associate' and
'dissociate' change one field's pattern. A pattern still applied to a field
cannot be deleted.

### Options

```
  -h, --help   help for regex-pattern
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
* [o2 regex-pattern associate](o2_regex-pattern_associate.md)	 - Apply a pattern to a stream field, or change how it applies
* [o2 regex-pattern associations](o2_regex-pattern_associations.md)	 - List the patterns applied to a stream's fields
* [o2 regex-pattern create](o2_regex-pattern_create.md)	 - Create regex patterns from a file
* [o2 regex-pattern delete](o2_regex-pattern_delete.md)	 - Delete a regex pattern that no stream field uses
* [o2 regex-pattern dissociate](o2_regex-pattern_dissociate.md)	 - Stop applying a pattern to a stream field
* [o2 regex-pattern get](o2_regex-pattern_get.md)	 - Show a regex pattern
* [o2 regex-pattern list](o2_regex-pattern_list.md)	 - List regex patterns
* [o2 regex-pattern update](o2_regex-pattern_update.md)	 - Change a regex pattern's expression, keeping its ID

