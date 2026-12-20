---
page_title: "o2 service-account create"
description: |-
  Create a service account and receive its token
---

## o2 service-account create

Create a service account and receive its token

### Synopsis

Create a service account. Its token is withheld unless --show-token prints it,
--token-file writes it (mode 0600), or --secret-yaml writes a Kubernetes Secret
manifest an OpenObserveConfig can use. --custom-role needs Enterprise or Cloud.

```
o2 service-account create [flags]
```

### Examples

```
  o2 service-account create --email ci@example.com --first-name CI --token-file ./ci.token --yes
  o2 service-account create --email ci@example.com --secret-yaml ./ci-secret.yaml --secret-namespace observability --yes
```

### Options

```
      --custom-role strings       custom role, repeatable; needs Enterprise or Cloud
      --email string              the account's email; OpenObserve stores it lowercased (required)
      --first-name string         first name
      --force                     with --token-file: overwrite an existing file
  -h, --help                      help for create
      --last-name string          last name
      --secret-name string        with --secret-yaml: metadata.name of the Secret (default: from the email)
      --secret-namespace string   with --secret-yaml: metadata.namespace of the Secret
      --secret-yaml string        write a Kubernetes Secret manifest with the account's username and token to this file (mode 0600)
      --show-token                print the token on stdout; it is a credential, keep it out of logs
      --token-file string         write the token to this file with mode 0600
      --yes                       confirm creating the service account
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

