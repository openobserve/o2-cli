---
page_title: "o2 stream get"
description: |-
  Show a stream's settings and size
---

## o2 stream get

Show a stream's settings and size

### Synopsis

Show a stream's settings, its stored size and the time of its newest persisted
record, as 'o2 stream list' shows them. With -o crd the stream is printed as the
Stream CRD the OpenObserve operator applies, which 'o2 stream update-settings
--crd' and 'o2 apply --crd' also read.

```
o2 stream get <stream-name> [flags]
```

### Examples

```
  o2 stream get app_logs
  o2 stream get k8s_cpu --type metrics -o json
  o2 stream get app_logs -o crd > app_logs.yaml
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
  -h, --help                help for get
      --namespace string    with -o crd: metadata.namespace of the CRD
  -t, --type string         stream type (logs, metrics, traces, metadata) (default "logs")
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

* [o2 stream](o2_stream.md)	 - List streams and manage their settings

