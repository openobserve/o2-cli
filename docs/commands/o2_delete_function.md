---
page_title: "o2 delete function"
description: |-
  Delete a function
---

## o2 delete function

Delete a function

### Synopsis

Delete a function. When pipelines still use it, the server refuses and the
error names those pipelines.

```
o2 delete function [function-name] [flags]
```

### Options

```
  -f, --file string   extract function name and organization from file
  -h, --help          help for function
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

* [o2 delete](o2_delete.md)	 - Delete OpenObserve resources

