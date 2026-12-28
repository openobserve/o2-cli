---
page_title: "o2 stream"
description: |-
  List streams and manage their settings
---

## o2 stream

List streams and manage their settings

### Synopsis

List streams and manage their settings: retention, partition keys, full-text
search keys, index and bloom filter fields, and the other per-stream switches.

Streams are addressed by name and type (--type, logs by default). A setting a
file leaves out keeps its value. Lists, such as full_text_search_keys, are the
whole desired list: the CLI sends the server only the entries to add and to
remove, the way the Kubernetes operator does. Deleting a stream deletes its
data, so 'o2 stream delete' needs --yes.

### Options

```
  -h, --help   help for stream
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
* [o2 stream create](o2_stream_create.md)	 - Create an empty stream, optionally with settings
* [o2 stream delete](o2_stream_delete.md)	 - Delete a stream and all of its data
* [o2 stream get](o2_stream_get.md)	 - Show a stream's settings and size
* [o2 stream list](o2_stream_list.md)	 - List streams with their size and retention
* [o2 stream update-settings](o2_stream_update-settings.md)	 - Change a stream's settings to match a file

