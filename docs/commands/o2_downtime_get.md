---
page_title: "o2 downtime get"
description: |-
  Show a downtime
---

## o2 downtime get

Show a downtime

### Synopsis

Show a downtime, given by ID or name. With -o crd it is printed as the
Downtime CRD the OpenObserve operator applies; its targets name folders and
items by ID.

```
o2 downtime get <name-or-id> [flags]
```

### Examples

```
  o2 downtime get db-upgrade
  o2 downtime get 3NjOycdWFLtAZuHC2T8K0OO0FiR -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
      --folder string       downtimes folder (name or ID) the downtime is in, when its name is used in several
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

* [o2 downtime](o2_downtime.md)	 - Manage downtimes, which mute alerts for a window (Enterprise)

