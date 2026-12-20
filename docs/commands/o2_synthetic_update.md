---
page_title: "o2 synthetic update"
description: |-
  Replace a synthetic check, keeping its ID
---

## o2 synthetic update

Replace a synthetic check, keeping its ID

### Synopsis

Replace a synthetic check from a file in the same forms as create; the check
keeps its ID. A credential that holds REDACTED_BY_O2_EXPORT (as 'o2 synthetic
get -o json' prints it), or names a Secret the file does not have, keeps the
server's value when the server returns it; a server that never returns
credentials, or a target, port, step URL or cookie domain that differs from the
server's, refuses the update, naming the field. A raw file keeps the check in
its folder; a CRD with a different folder moves it there.

```
o2 synthetic update [check-name-or-id] [flags]
```

### Examples

```
  o2 synthetic update homepage -f check.json
  o2 synthetic update -f check.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     check file: raw API JSON, or a Synthetic CRD with --crd; - reads stdin (required)
      --folder string   synthetics folder (name or ID) the check is in, when its name is used in several
  -h, --help            help for update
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

