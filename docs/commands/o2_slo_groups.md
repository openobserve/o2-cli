---
page_title: "o2 slo groups"
description: |-
  Show the measured status of each group of a grouped SLO
---

## o2 slo groups

Show the measured status of each group of a grouped SLO

### Synopsis

Show one status line per group of an SLO with groupBy columns: the indicator
value, the error budget left and the burn rate. An SLO without groupBy has no
groups.

```
o2 slo groups <slo-name-or-id> [flags]
```

### Examples

```
  o2 slo groups checkout-availability
  o2 slo groups checkout-availability -o json
```

### Options

```
      --folder string   alerts folder (name or ID) the SLO is in, when its name is used in several
  -h, --help            help for groups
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

* [o2 slo](o2_slo.md)	 - Manage service level objectives

