---
page_title: "o2 slo update"
description: |-
  Replace an SLO, keeping its ID
---

## o2 slo update

Replace an SLO, keeping its ID

### Synopsis

Replace an SLO from a file in the same forms as create. The SLO keeps its ID;
edits that change what it measures restart its measurement. A raw file keeps
it in its folder; a CRD with a different folder moves it there. Without an
argument the SLO is found by the file's name.

```
o2 slo update [slo-name-or-id] [flags]
```

### Examples

```
  o2 slo update checkout-availability -f slo.json
  o2 slo update -f slo.yaml --crd
```

### Options

```
      --crd             read --file as Kubernetes CRD YAML
  -f, --file string     SLO file: raw API JSON, or an SLO CRD with --crd; - reads stdin (required)
      --folder string   alerts folder (name or ID) the SLO is in, when its name is used in several
  -h, --help            help for update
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

