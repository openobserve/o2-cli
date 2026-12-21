---
page_title: "o2 service-account rotate-token"
description: |-
  Issue a new token; the old one stops working at once
---

## o2 service-account rotate-token

Issue a new token; the old one stops working at once

### Synopsis

Issue a new token for a service account. The old token stops working at once,
so the new one must go somewhere: pass --token-file, --show-token or
--secret-yaml; without one of them nothing is sent. The account the CLI signs
in with is refused unless --self is given, since rotating it cuts the CLI off.

```
o2 service-account rotate-token <email> [flags]
```

### Examples

```
  o2 service-account rotate-token ci@example.com --token-file ./ci.token --force --yes
  o2 service-account rotate-token ci@example.com --secret-yaml ./ci-secret.yaml --yes
```

### Options

```
      --force                     with --token-file: overwrite an existing file
  -h, --help                      help for rotate-token
      --secret-name string        with --secret-yaml: metadata.name of the Secret (default: from the email)
      --secret-namespace string   with --secret-yaml: metadata.namespace of the Secret
      --secret-yaml string        write a Kubernetes Secret manifest with the account's username and token to this file (mode 0600)
      --self                      allow rotating the token of the account the CLI signs in with
      --show-token                print the token on stdout; it is a credential, keep it out of logs
      --token-file string         write the token to this file with mode 0600
      --yes                       confirm rotating the token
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

