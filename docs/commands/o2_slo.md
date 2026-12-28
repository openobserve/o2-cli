---
page_title: "o2 slo"
description: |-
  Manage service level objectives
---

## o2 slo

Manage service level objectives

### Synopsis

Create, update, delete, show, pause and move service level objectives (SLOs).

SLOs live in alert folders. An SLO measures a count indicator (good over total
events: one query with a good expression, two SQL queries, or two PromQL
queries), a time-slice indicator (an aggregate compared with a threshold per
slice), or an alert indicator (slices where an alert fired are bad). Files are
raw API JSON ({"name", "sli_type", "config", "target", "window_secs", ...}) or,
with --crd, SLO CRD YAML.

Deleting an SLO deletes the SLO alerts that watch it. Some Enterprise and Cloud
roles may create and list SLOs but not read, update or delete one by ID; get
then reads the SLO from the list, and the other commands report the 403.

list and get show ATTAINMENT (the measured indicator over the window) and
BUDGET_LEFT (error budget left, negative once overspent), in percent, from the
server's current measurement; - means it is not measured yet, or has measured
too little of the window. -o json and -o yaml add them under live_status
({"attainment", "error_budget_remaining"}), which slo create, slo update, apply
and diff drop from a raw file, so the output can be applied again.

### Options

```
  -h, --help   help for slo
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
* [o2 slo create](o2_slo_create.md)	 - Create SLOs from a file
* [o2 slo delete](o2_slo_delete.md)	 - Delete an SLO and the SLO alerts that watch it
* [o2 slo disable](o2_slo_disable.md)	 - Pause measuring an SLO, keeping its definition
* [o2 slo enable](o2_slo_enable.md)	 - Measure an SLO
* [o2 slo get](o2_slo_get.md)	 - Show an SLO with its indicator
* [o2 slo groups](o2_slo_groups.md)	 - Show the measured status of each group of a grouped SLO
* [o2 slo list](o2_slo_list.md)	 - List SLOs with their target and measured status
* [o2 slo move](o2_slo_move.md)	 - Move an SLO to another alerts folder, keeping its ID
* [o2 slo update](o2_slo_update.md)	 - Replace an SLO, keeping its ID

