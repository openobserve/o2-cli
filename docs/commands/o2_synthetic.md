---
page_title: "o2 synthetic"
description: |-
  Manage synthetic checks (HTTP, TCP, TLS, SSH and browser probes)
---

## o2 synthetic

Manage synthetic checks (HTTP, TCP, TLS, SSH and browser probes)

### Synopsis

Create, update, delete, show, pause and move synthetic checks: HTTP, TCP, TLS,
SSH and browser probes run on a schedule from the locations 'o2 synthetic
locations' lists. Checks live in synthetics folders; names need not be unique,
so a name several checks share needs --folder or the check ID.

Credentials are read only from files or stdin, never from flags. Get and
export show REDACTED_BY_O2_EXPORT for the credentials they recognise (auth,
cookies, variables, config header values, target URL passwords and credential
query values). Files are
raw API JSON or, with --crd, Synthetic CRD YAML whose secretRef and valueFrom
name Kubernetes Secret documents given in the same file.

Servers with ZO_SYNTHETICS_ENABLED=false have no synthetics routes; the
commands then say so.

### Options

```
  -h, --help   help for synthetic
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
* [o2 synthetic create](o2_synthetic_create.md)	 - Create synthetic checks from a file
* [o2 synthetic delete](o2_synthetic_delete.md)	 - Delete a synthetic check
* [o2 synthetic disable](o2_synthetic_disable.md)	 - Pause a synthetic check, keeping its configuration
* [o2 synthetic enable](o2_synthetic_enable.md)	 - Run a synthetic check on its schedule
* [o2 synthetic get](o2_synthetic_get.md)	 - Show a synthetic check, its credentials redacted
* [o2 synthetic list](o2_synthetic_list.md)	 - List synthetic checks
* [o2 synthetic locations](o2_synthetic_locations.md)	 - List the locations checks can probe from
* [o2 synthetic move](o2_synthetic_move.md)	 - Move a synthetic check to another synthetics folder, keeping its ID
* [o2 synthetic update](o2_synthetic_update.md)	 - Replace a synthetic check, keeping its ID

