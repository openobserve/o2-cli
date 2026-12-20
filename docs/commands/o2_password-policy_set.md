---
page_title: "o2 password-policy set"
description: |-
  Change the password policy of the whole instance
---

## o2 password-policy set

Change the password policy of the whole instance

### Synopsis

Change the password policy of the whole instance. The file is a JSON or YAML
object of policy fields; fields it leaves out keep their current values, and
lockout fields merge one by one. The command needs --yes, prints a one-line
warning that the change is instance-wide, then reads the policy back and shows
it.

A policy stricter than before (longer minimum, a newly required character
class) flags every native user except root for a password reset, and the
command says how many. Keep apply_to_root false and the lockout threshold
reachable only by real attacks, or root can be locked out too.

```
o2 password-policy set [flags]
```

### Examples

```
  o2 password-policy set -f policy.json --yes
```

### Options

```
  -f, --file string   JSON or YAML object of the policy fields to change; - reads stdin (required)
  -h, --help          help for set
      --yes           confirm changing the password policy of every user of the instance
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

* [o2 password-policy](o2_password-policy.md)	 - Show and change the instance-wide password policy (Enterprise)

