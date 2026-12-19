---
page_title: "o2 delete destination"
description: |-
  Delete a destination
---

## o2 delete destination

Delete a destination

```
o2 delete destination [destination-name] [flags]
```

### Options

```
  -f, --file string   extract destination name from file
  -h, --help          help for destination
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --max-rps int      most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 delete](o2_delete.md)	 - Delete OpenObserve resources

