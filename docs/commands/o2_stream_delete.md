---
page_title: "o2 stream delete"
description: |-
  Delete a stream and all of its data
---

## o2 stream delete

Delete a stream and all of its data

### Synopsis

Delete a stream together with all of its data. This cannot be undone, so the
command refuses to run without --yes. The server removes the data in the
background, so the stream can still be listed for a short while.

```
o2 stream delete <stream-name> [flags]
```

### Examples

```
  o2 stream delete old_logs --yes
  o2 stream delete old_cpu --type metrics --yes
```

### Options

```
  -h, --help          help for delete
  -t, --type string   stream type (logs, metrics, traces, metadata) (default "logs")
      --yes           confirm that the stream and its data are to be deleted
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

