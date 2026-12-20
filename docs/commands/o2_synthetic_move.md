---
page_title: "o2 synthetic move"
description: |-
  Move a synthetic check to another synthetics folder, keeping its ID
---

## o2 synthetic move

Move a synthetic check to another synthetics folder, keeping its ID

### Synopsis

Move a synthetic check to another synthetics folder; updates never move a
check. The target folder must exist (create it with 'o2 folder create NAME
--type synthetics').

```
o2 synthetic move <check-name-or-id> [flags]
```

### Examples

```
  o2 synthetic move homepage --to-folder Production
```

### Options

```
      --folder string      synthetics folder (name or ID) the check is in, when its name is used in several
  -h, --help               help for move
      --to-folder string   synthetics folder (name or ID) to move to (required)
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

