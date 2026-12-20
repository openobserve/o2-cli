---
page_title: "o2 fleet token create"
description: |-
  Create an enrollment token; it is shown only now
---

## o2 fleet token create

Create an enrollment token; it is shown only now

### Synopsis

Create an enrollment token. Collectors that enroll with it join --fleet. The
server shows the token only once, now: it is withheld unless --show-token
prints it or --token-file writes it to a file with mode 0600.

```
o2 fleet token create <name> [flags]
```

### Examples

```
  o2 fleet token create edge-hosts --fleet edge --token-file edge.token --yes
  o2 fleet token create edge-hosts --fleet edge --expires-in-days 30 --max-uses 100 --show-token --yes
```

### Options

```
      --expires-in-days int   days until the token expires (default: never)
      --fleet string          fleet the enrolling collectors join (name or ID) (default "default")
      --force                 with --token-file: overwrite an existing file
  -h, --help                  help for create
      --max-uses int          how many collectors may enroll with it (default: unlimited)
      --show-token            print the token on stdout; it is a credential, keep it out of logs
      --token-file string     write the token to this file with mode 0600
      --yes                   confirm creating an enrollment token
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

* [o2 fleet token](o2_fleet_token.md)	 - Manage the enrollment tokens collectors join fleets with

