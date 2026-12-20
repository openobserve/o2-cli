---
page_title: "o2 service-account"
description: |-
  Manage service accounts and their API tokens
---

## o2 service-account

Manage service accounts and their API tokens

### Synopsis

Manage service accounts: non-human accounts that call the API with a token.

Every change needs --yes; without it nothing is sent. A token is shown only
with --show-token (stdout) or --token-file (written with mode 0600; an existing
file is replaced only with --force), and --secret-yaml writes it into a
Kubernetes Secret manifest with the keys an OpenObserveConfig reads (username
and token; use credentialsSecretRef.key: token). List and get never print it.

--custom-role needs OpenObserve Enterprise or Cloud; an open source server would
turn a role update into Admin, so the CLI sends nothing there. rotate-token and
delete refuse the account the CLI itself signs in with unless --self is given.

### Options

```
  -h, --help   help for service-account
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
* [o2 service-account create](o2_service-account_create.md)	 - Create a service account and receive its token
* [o2 service-account delete](o2_service-account_delete.md)	 - Delete a service account; its token stops working
* [o2 service-account get](o2_service-account_get.md)	 - Show a service account; its token only with --show-token or --token-file
* [o2 service-account list](o2_service-account_list.md)	 - List service accounts, without tokens
* [o2 service-account rotate-token](o2_service-account_rotate-token.md)	 - Issue a new token; the old one stops working at once
* [o2 service-account update](o2_service-account_update.md)	 - Change a service account's names or custom roles

