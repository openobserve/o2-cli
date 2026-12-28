---
page_title: "o2 alert list"
description: |-
  List alerts
---

## o2 alert list

List alerts

### Synopsis

List alerts in the organization, or in one folder with --folder.

The organization-wide list is merged with the list of every alert folder the
account can see, so alerts reachable only through a folder grant are included;
a refused organization-wide list, as a service account can get, leaves the
folder lists. A folder that cannot be listed fails the command instead of
printing a partial list.

STATE is the outcome of each alert's last evaluation, as the OpenObserve
operator reads it back: firing, ok, error, disabled, or silenced while a
downtime mutes it (Enterprise). LAST_TRIGGERED is when it last fired, in RFC
3339 UTC. Both come from one more list of the organization's alerts, however
many alerts there are; - means the alert has not run yet, or the server does
not report it (before v0.92.0, or an account that cannot list every alert).
-o json and -o yaml carry them as state and last_triggered.

```
o2 alert list [flags]
```

### Options

```
      --enabled-only    show only enabled alerts
      --folder string   filter by folder (if not specified, shows all)
  -h, --help            help for list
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

