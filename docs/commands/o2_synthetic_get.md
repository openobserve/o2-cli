---
page_title: "o2 synthetic get"
description: |-
  Show a synthetic check, its credentials redacted
---

## o2 synthetic get

Show a synthetic check, its credentials redacted

### Synopsis

Show a synthetic check, given by ID or name. Credentials (auth password or
token, cookie and variable values, header values in config, the target URL's
password and credential query values) are printed as REDACTED_BY_O2_EXPORT, so the output can be saved and edited: an update keeps
the server's value for a field that still holds the placeholder. With -o crd
the check is printed as the Synthetic CRD the OpenObserve operator applies.

```
o2 synthetic get <check-name-or-id> [flags]
```

### Examples

```
  o2 synthetic get homepage -o json > homepage.json
  o2 synthetic get homepage -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
      --folder string       synthetics folder (name or ID) the check is in, when its name is used in several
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

* [o2 synthetic](o2_synthetic.md)	 - Manage synthetic checks (HTTP, TCP, TLS, SSH and browser probes)

