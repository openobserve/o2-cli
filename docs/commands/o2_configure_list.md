---
page_title: "o2 configure list"
description: |-
  List all configured profiles
---

## o2 configure list

List all configured profiles

```
o2 configure list [flags]
```

### Options

```
  -h, --help   help for list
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

* [o2 configure](o2_configure.md)	 - Configure O2 CLI settings and credentials

