---
page_title: "o2 stream update-settings"
description: |-
  Change a stream's settings to match a file
---

## o2 stream update-settings

Change a stream's settings to match a file

### Synopsis

Change a stream's settings to match a file.

The file is settings JSON in the server's form, for example
{"data_retention": 30, "full_text_search_keys": ["message", "log"]}, or the
whole output of 'o2 stream get NAME -o json'; with --crd it is a Stream CRD as
'o2 stream get NAME -o crd' prints it. Only the settings the file has are
changed. A list is the whole desired list, so an empty one removes every entry;
the server receives only the entries to add and to remove. Settings the server
maintains (index_updated_at and the like) are ignored; any other unknown key is
an error.

```
o2 stream update-settings [stream-name] [flags]
```

### Examples

```
  o2 stream update-settings app_logs -f settings.json
  o2 stream update-settings -f stream.yaml --crd
```

### Options

```
      --crd           read --file as a Stream CRD (YAML)
  -f, --file string   settings file (required): settings JSON, or a Stream CRD with --crd
  -h, --help          help for update-settings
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

