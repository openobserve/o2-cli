---
page_title: "o2 synthetic delete"
description: |-
  Delete a synthetic check
---

## o2 synthetic delete

Delete a synthetic check

```
o2 synthetic delete <check-name-or-id> [flags]
```

### Examples

```
  o2 synthetic delete homepage
  o2 synthetic delete 3Nj6XD7fC4s4KuD5oKaskOrQCSj
```

### Options

```
      --folder string   synthetics folder (name or ID) the check is in, when its name is used in several
  -h, --help            help for delete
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

* [o2 synthetic](o2_synthetic.md)	 - Manage synthetic checks (HTTP, TCP, TLS, SSH and browser probes)

