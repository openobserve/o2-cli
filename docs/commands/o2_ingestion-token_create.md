---
page_title: "o2 ingestion-token create"
description: |-
  Create an ingestion token and receive its value
---

## o2 ingestion-token create

Create an ingestion token and receive its value

### Synopsis

Create an ingestion token. Its value is withheld unless --show-token prints it
or --token-file writes it (mode 0600); 'get --token-file' reads it later. The
name can never be reused, because OpenObserve cannot delete a token, and the
description cannot change after the create.

```
o2 ingestion-token create [flags]
```

### Examples

```
  o2 ingestion-token create --name collectors --description "OTel collectors" --token-file ./collectors.token --yes
```

### Options

```
      --description string   description, fixed at create
      --disabled             create it disabled, refusing data until enabled
      --force                with --token-file: overwrite an existing file
  -h, --help                 help for create
      --name string          token name: letters, digits, _ and -; it can never be reused (required)
      --show-token           print the token on stdout; it is a credential, keep it out of logs
      --token-file string    write the token to this file with mode 0600
      --yes                  confirm creating the token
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

