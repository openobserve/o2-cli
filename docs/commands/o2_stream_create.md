---
page_title: "o2 stream create"
description: |-
  Create an empty stream, optionally with settings
---

## o2 stream create

Create an empty stream, optionally with settings

### Synopsis

Create an empty stream, as the OpenObserve UI does, so that settings can be
given before any data arrives. Ingestion also creates streams.

Stream names may only hold letters, digits, _ and :, which OpenObserve stores
unchanged. -f gives settings to set right after the stream is created: settings
JSON (see 'o2 stream update-settings'), or a Stream CRD with --crd, whose name
and streamType are then used. A stream that already exists is an error and is
left unchanged.

```
o2 stream create [stream-name] [flags]
```

### Examples

```
  o2 stream create app_logs
  o2 stream create k8s_events --type logs -f settings.json
  o2 stream create -f stream.yaml --crd
```

### Options

```
      --crd           read --file as a Stream CRD (YAML)
  -f, --file string   settings to give the new stream: settings JSON, or a Stream CRD with --crd
  -h, --help          help for create
  -t, --type string   stream type (logs, metrics, traces, metadata) (default "logs")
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

