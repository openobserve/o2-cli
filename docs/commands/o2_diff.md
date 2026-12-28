---
page_title: "o2 diff"
description: |-
  Compare objects in files with the server, field by field
---

## o2 diff

Compare objects in files with the server, field by field

### Synopsis

Compare objects in files with the server, field by field, without changing
anything. Takes the same files as 'o2 apply'.

A field the file does not set is compared only where an apply would clear it:
optional settings an update keeps (such as an alert's runbook or tags) and
server-filled fields of raw files and dashboards are left out; a null such a
file sets is compared with the whole stored value. Values the
export's classifiers recognise as credentials, also inside a list or object
that differs as a whole, show as REDACTED_BY_O2_EXPORT, and a field that
differs only in one reads "differs (secret, not shown)". A credential under a
name the classifiers do not recognise is shown as it is.

Alert and SLO queries are checked with OpenObserve as 'o2 apply' checks
them; a query the server says is invalid is reported as an error, and so is an
empty or whitespace-only query, also with --skip-query-validation, which turns
the server checks off.

Exits 0 when everything matches, 1 when an object differs or is missing on
the server, and 2 on an error, an invalid or empty query included.

```
o2 diff [flags]
```

### Examples

```
  o2 diff -f ./crds --crd
  o2 diff -f alert.json
  o2 export --kind dashboard --folder Team | o2 diff -f - --crd --org staging
```

### Options

```
      --crd                     read Kubernetes CRD YAML (multi-document) instead of raw API JSON
  -f, --file strings            file or directory to compare, repeatable; - reads stdin (required)
  -h, --help                    help for diff
      --skip-query-validation   do not ask OpenObserve to check Alert and SLO queries before writing or comparing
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

