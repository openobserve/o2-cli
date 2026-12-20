---
page_title: "o2 resources list"
description: |-
  List the resource types a permission's OBJECT can name
---

## o2 resources list

List the resource types a permission's OBJECT can name

### Synopsis

List the resource types a custom role's permission can name, such as stream or
dashboard. A type with entities also takes one object, written type:name.

```
o2 resources list [flags]
```

### Examples

```
  o2 resources list -o json
```

### Options

```
  -h, --help   help for list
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

* [o2 resources](o2_resources.md)	 - List the resource types custom role permissions name (Enterprise)

