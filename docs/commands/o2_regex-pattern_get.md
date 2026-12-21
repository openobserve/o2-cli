---
page_title: "o2 regex-pattern get"
description: |-
  Show a regex pattern
---

## o2 regex-pattern get

Show a regex pattern

### Synopsis

Show a regex pattern, given by ID or name. With -o crd it is printed as the
RegexPattern CRD the OpenObserve operator applies.

```
o2 regex-pattern get <name-or-id> [flags]
```

### Examples

```
  o2 regex-pattern get emails
  o2 regex-pattern get emails -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
  -h, --help                help for get
      --namespace string    with -o crd: metadata.namespace of the CRD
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

