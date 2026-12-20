---
page_title: "o2 ingestion-token get"
description: |-
  Show an ingestion token; its value only with --show-token or --token-file
---

## o2 ingestion-token get

Show an ingestion token; its value only with --show-token or --token-file

### Synopsis

Show an ingestion token with its value masked. --show-token prints only the
token on stdout and --token-file writes it with mode 0600. With -o crd it is
printed as the IngestionToken CRD the operator applies, without the value.

```
o2 ingestion-token get <name> [flags]
```

### Examples

```
  o2 ingestion-token get collectors
  o2 ingestion-token get collectors --show-token
  o2 ingestion-token get collectors -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
      --force               with --token-file: overwrite an existing file
  -h, --help                help for get
      --namespace string    with -o crd: metadata.namespace of the CRD
      --show-token          print the token on stdout; it is a credential, keep it out of logs
      --token-file string   write the token to this file with mode 0600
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

* [o2 ingestion-token](o2_ingestion-token.md)	 - Manage ingestion tokens, the credentials data is sent with

