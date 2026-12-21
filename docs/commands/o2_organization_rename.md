---
page_title: "o2 organization rename"
description: |-
  Change the display name of the organization
---

## o2 organization rename

Change the display name of the organization

### Synopsis

Change the display name of the organization given by --org or the profile.
The identifier stays the same, so API paths, profiles and files that name the
organization keep working. It needs --yes, because every member sees the new
name.

```
o2 organization rename <new-name> [flags]
```

### Examples

```
  o2 organization rename "Payments team" --yes
  o2 organization rename "Staging" --org staging --yes
```

### Options

```
  -h, --help   help for rename
      --yes    confirm renaming the organization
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

* [o2 organization](o2_organization.md)	 - Manage OpenObserve organizations

