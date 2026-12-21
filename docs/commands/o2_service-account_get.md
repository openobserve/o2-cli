---
page_title: "o2 service-account get"
description: |-
  Show a service account; its token only with --show-token or --token-file
---

## o2 service-account get

Show a service account; its token only with --show-token or --token-file

### Synopsis

Show a service account, given by email. Its token is not shown; --show-token
prints only the token on stdout and --token-file writes it with mode 0600.
Newer servers list only a masked token; then both refuse, and rotate-token
issues a token you can keep. With -o crd it is printed as the OpenObserveServiceAccount CRD the operator
applies, without a token.

```
o2 service-account get <email> [flags]
```

### Examples

```
  o2 service-account get ci@example.com
  o2 service-account get ci@example.com --token-file ./ci.token
  o2 service-account get ci@example.com -o crd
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

* [o2 service-account](o2_service-account.md)	 - Manage service accounts and their API tokens

