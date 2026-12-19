---
page_title: "o2 status"
description: |-
  Show the connection, server edition and version, and whether the credentials work
---

## o2 status

Show the connection, server edition and version, and whether the credentials work

### Synopsis

Show the resolved endpoint and organization, the server's build type
(opensource, enterprise, or cloud) and version, and check the credentials.

Exits with status 1 when the server is unreachable or rejects the credentials.

```
o2 status [flags]
```

### Options

```
  -h, --help   help for status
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line

