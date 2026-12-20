---
page_title: "o2 role get"
description: |-
  Show a custom role with its permissions and users
---

## o2 role get

Show a custom role with its permissions and users

### Synopsis

Show a custom role with its permissions and directly assigned users. With
-o crd it is printed as the OpenObserveRole CRD the operator applies.

```
o2 role get <name> [flags]
```

### Examples

```
  o2 role get readers
  o2 role get readers -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
  -h, --help                help for get
      --namespace string    with -o crd: metadata.namespace of the CRD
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

* [o2 role](o2_role.md)	 - Manage custom roles and their permissions (Enterprise with OpenFGA)

