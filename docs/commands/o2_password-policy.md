---
page_title: "o2 password-policy"
description: |-
  Show and change the instance-wide password policy (Enterprise)
---

## o2 password-policy

Show and change the instance-wide password policy (Enterprise)

### Synopsis

Show and change the password policy of native users: length and character
rules, rotation, reuse prevention, lockout and session length. It is one
policy for the whole OpenObserve instance, not per organization, so these
commands always use the _meta organization whatever --org says, and only root
or an admin of _meta may manage it; anyone else gets 403.

It is an OpenObserve Enterprise feature from v1.2.0; an open source server
answers that the feature requires Enterprise.

### Options

```
  -h, --help   help for password-policy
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
* [o2 password-policy get](o2_password-policy_get.md)	 - Show the password policy
* [o2 password-policy set](o2_password-policy_set.md)	 - Change the password policy of the whole instance

