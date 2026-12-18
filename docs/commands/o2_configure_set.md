---
page_title: "o2 configure set"
description: |-
  Set a configuration value
---

## o2 configure set

Set a configuration value

### Synopsis

Set a value in the selected profile. Keys: endpoint, organization, username, password, token, tls_verify

```
o2 configure set <key> <value> [flags]
```

### Options

```
  -h, --help   help for set
```

### Options inherited from parent commands

```
      --config string    config file (default is $HOME/.o2/config.yaml)
      --org string       organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string    output format (table|json|yaml|wide) (default "table")
      --profile string   use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2 configure](o2_configure.md)	 - Configure O2 CLI settings and credentials

