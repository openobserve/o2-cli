---
page_title: "o2 configure get"
description: |-
  Get a configuration value (password and token are masked)
---

## o2 configure get

Get a configuration value (password and token are masked)

### Synopsis

Get a value from the selected profile. Keys: endpoint, organization, username, password, token, tls_verify

```
o2 configure get <key> [flags]
```

### Options

```
  -h, --help   help for get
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

