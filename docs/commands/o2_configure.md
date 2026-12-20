---
page_title: "o2 configure"
description: |-
  Configure O2 CLI settings and credentials
---

## o2 configure

Configure O2 CLI settings and credentials

### Synopsis

Configure OpenObserve connection settings and credentials.

This command sets up a profile with endpoint, organization, and credentials,
and saves it to ~/.o2/config.yaml (or --config) readable by the owner only.

```
o2 configure [flags]
```

### Examples

```
  o2 configure                                          # Interactive setup for default profile
  o2 configure --profile dev                            # Setup dev profile
  o2 configure set endpoint https://o2.example.com --profile dev
  o2 configure get endpoint                             # Show one value (secrets are masked)
  o2 configure list                                     # List all profiles
```

### Options

```
  -h, --help   help for configure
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
* [o2 configure get](o2_configure_get.md)	 - Get a configuration value (password and token are masked)
* [o2 configure list](o2_configure_list.md)	 - List all configured profiles
* [o2 configure set](o2_configure_set.md)	 - Set a configuration value

