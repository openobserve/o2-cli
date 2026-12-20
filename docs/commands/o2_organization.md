---
page_title: "o2 organization"
description: |-
  Manage OpenObserve organizations
---

## o2 organization

Manage OpenObserve organizations

### Synopsis

Manage organizations - list, create, and get summary.

### Examples

```
  o2 organization list
  o2 organization create myorg --identifier myorg
  o2 organization get myorg --summary
```

### Options

```
  -h, --help   help for organization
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
* [o2 organization create](o2_organization_create.md)	 - Create a new organization
* [o2 organization get](o2_organization_get.md)	 - Get organization details or summary
* [o2 organization list](o2_organization_list.md)	 - List all organizations
* [o2 organization rename](o2_organization_rename.md)	 - Change the display name of the organization

