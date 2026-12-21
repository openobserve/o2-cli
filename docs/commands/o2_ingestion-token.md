---
page_title: "o2 ingestion-token"
description: |-
  Manage ingestion tokens, the credentials data is sent with
---

## o2 ingestion-token

Manage ingestion tokens, the credentials data is sent with

### Synopsis

Manage ingestion tokens: credentials collectors and SDKs send data with.

OpenObserve has no API to delete a token. 'disable' revokes it and is the
closest thing to a delete; the record and its name stay, so a name can never be
reused. Cycle a credential by creating a token with a new name.

Every change needs --yes; without it nothing is sent. List shows only the last
four characters of each token; 'get NAME --show-token' prints one on stdout,
and --token-file writes it with mode 0600.

### Options

```
  -h, --help   help for ingestion-token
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
* [o2 ingestion-token create](o2_ingestion-token_create.md)	 - Create an ingestion token and receive its value
* [o2 ingestion-token disable](o2_ingestion-token_disable.md)	 - Revoke an ingestion token; the closest thing to a delete
* [o2 ingestion-token enable](o2_ingestion-token_enable.md)	 - Accept data sent with an ingestion token again
* [o2 ingestion-token get](o2_ingestion-token_get.md)	 - Show an ingestion token; its value only with --show-token or --token-file
* [o2 ingestion-token list](o2_ingestion-token_list.md)	 - List ingestion tokens, each masked to its last four characters

