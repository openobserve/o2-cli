---
page_title: "o2 apply"
description: |-
  Create or update objects from files, leaving unchanged ones alone
---

## o2 apply

Create or update objects from files, leaving unchanged ones alone

### Synopsis

Create or update objects from files, so the server matches them.

-f takes files and directories (read recursively for .yaml, .yml and .json),
and - for stdin. With --crd the files are Kubernetes CRD YAML as 'o2 export'
writes it, several documents per file allowed; without it every file is one
raw API JSON object, whose kind is told from its fields.

Objects are applied in dependency order: streams, templates, destinations,
functions, folders, alerts, pipelines, dashboards, then saved views. An object
is matched by name (streams by name and type, dashboards by title in their
folder, raw dashboards by dashboardId); a missing one is created and an
existing one is updated in place, keeping its ID. A stream's settings that the
file leaves out keep their value, and its lists are changed by adding and
removing entries, as the operator does. One
that already matches is left alone, so applying twice changes nothing. An alert
whose folder differs is moved, and a missing folder is created.

--dry-run prints what would be created and updated, with the fields that would
change, and changes nothing. A failed object is reported and the others are
still applied; the command then exits 1.

```
o2 apply [flags]
```

### Examples

```
  o2 apply -f ./crds --crd
  o2 apply -f ./crds --crd --dry-run
  o2 apply -f alert.json -f dashboard.json
  o2 export --kind alert | o2 apply -f - --crd --org staging
```

### Options

```
      --crd            read Kubernetes CRD YAML (multi-document) instead of raw API JSON
      --dry-run        only print what would be created and updated, and the fields that would change
  -f, --file strings   file or directory to apply, repeatable; - reads stdin (required)
  -h, --help           help for apply
```

### Options inherited from parent commands

```
      --config string     config file (default is $HOME/.o2/config.yaml)
      --max-retries int   times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES) (default 5)
      --max-rps int       most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string        organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string     output format (table|json|yaml|wide; get commands also take crd, an operator CRD) (default "table")
      --profile string    use a specific profile (env: O2_PROFILE) (default "default")
```

### SEE ALSO

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line

