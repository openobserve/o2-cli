---
page_title: "o2 downtime"
description: |-
  Manage downtimes, which mute alerts for a window (Enterprise)
---

## o2 downtime

Manage downtimes, which mute alerts for a window (Enterprise)

### Synopsis

Manage downtimes, windows during which alerts, anomaly alerts, synthetic
checks or SLOs are muted. They need OpenObserve Enterprise or Cloud with
downtimes on; an open source server answers that the feature requires
Enterprise, and nothing is changed.

A broad target mutes alerts across the whole organization: a target with no
folders and no IDs covers every folder of its module. Name the folders or
items to cover, and check the targets before creating one.

Downtimes live in downtimes folders; --folder takes a folder name or ID.
Ended and cancelled downtimes stay listed until the server's retention removes
them.

### Options

```
  -h, --help   help for downtime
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
* [o2 downtime cancel](o2_downtime_cancel.md)	 - End an active downtime now, or call off a scheduled one
* [o2 downtime create](o2_downtime_create.md)	 - Create downtimes from a file
* [o2 downtime delete](o2_downtime_delete.md)	 - Delete a downtime, cancelling it first when it is active or scheduled
* [o2 downtime get](o2_downtime_get.md)	 - Show a downtime
* [o2 downtime list](o2_downtime_list.md)	 - List downtimes with their status and window, ended and cancelled ones included
* [o2 downtime move](o2_downtime_move.md)	 - Move a downtime to another downtimes folder, keeping its ID
* [o2 downtime update](o2_downtime_update.md)	 - Replace a downtime's definition, keeping its ID

