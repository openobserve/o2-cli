---
page_title: "o2 slo get"
description: |-
  Show an SLO with its indicator
---

## o2 slo get

Show an SLO with its indicator

### Synopsis

Show an SLO, given by ID or name, with its measured attainment and error budget
left as in 'o2 slo list'. With -o crd it is printed as the SLO CRD the
OpenObserve operator applies; an alert indicator names its alert by ID.

```
o2 slo get <slo-name-or-id> [flags]
```

### Examples

```
  o2 slo get checkout-availability
  o2 slo get 7540302705651089408 -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
      --folder string       alerts folder (name or ID) the SLO is in, when its name is used in several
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

* [o2 slo](o2_slo.md)	 - Manage service level objectives

