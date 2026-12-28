---
page_title: "o2 alert get"
description: |-
  Get an alert by name
---

## o2 alert get

Get an alert by name

### Synopsis

The alert is given by name or ID. Without --folder, the organization-wide alert
list and every alert folder the account can see are searched, because the
organization-wide list leaves out alerts a service account reaches only through
a folder grant. A name found in several folders is an error that lists them;
pass --folder or the ID.

STATE and LAST_TRIGGERED are as in 'o2 alert list': the outcome of the alert's
last evaluation and when it last fired, from one list of the organization's
alerts; - when the alert has not run yet or the server does not report it.

```
o2 alert get <alert-name> [flags]
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
      --folder string       folder to search for the alert (service accounts may need this)
  -h, --help                help for get
      --namespace string    with -o crd: metadata.namespace of the CRD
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

* [o2 alert](o2_alert.md)	 - Manage OpenObserve alerts

