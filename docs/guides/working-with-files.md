---
page_title: "Working with files"
description: |-
  The two file formats o2 reads, raw API JSON and operator CRD YAML, and which command reads which.
---

# Working with files

`o2 create`, `o2 update` and `o2 delete <resource> -f` read resources from files. There are two formats, and the commands do
not read them the same way.

| Command | Raw API JSON | CRD YAML |
|---------|--------------|----------|
| `o2 create <resource> -f FILE` | yes, the default | with `--crd` |
| `o2 update <resource> [name] -f FILE` | yes, the default; replaces the whole object | with `--crd` |
| `o2 delete <resource> -f FILE` | no | yes, always: only the name (or a dashboard's title) is read |

Folders and organizations have no file format: `o2 folder create Team --type dashboards`,
`o2 organization create team-a`.

## Raw API JSON

The file is sent to the OpenObserve API unchanged, so it must be JSON in the shape that API expects; YAML is not
converted. The CLI reads only the name (and, for alerts, `org_id` and `folder_id`) to report what it did. Nothing is
checked before the request, so a mistake comes back as the server's HTTP 400.

Good sources for a raw file:

- An export from the OpenObserve UI. Dashboards and alerts have an export action.
- The API's own answer for an existing object, without the server's fields (IDs, `owner`, timestamps, version
  counters). For example, `GET /api/v2/{org}/alerts/{id}` for an alert, `GET /api/{org}/dashboards/{id}` for a
  dashboard (the object under its `v8` key), or `GET /api/{org}/pipelines` for pipelines.

`o2 get <resource> <name> -o json` is not a source: it prints the summary the CLI shows in a table, not the full
object.

Each example directory has a raw file that was created with these commands against a live server:

```bash
o2 create template -f examples/alerttemplates/raw/http-alert-template.json
o2 create destination -f examples/destinations/raw/http-alert-destination.json
o2 create alert -f examples/alerts/raw/scheduled-sql-alert.json
o2 create function -f examples/functions/raw/basic-function.json
o2 create pipeline -f examples/pipelines/raw/real-time-pipeline.json
o2 create dashboard -f examples/dashboards/raw/dashboard.json
```

## CRD YAML

The same files the [OpenObserve Kubernetes operator](https://github.com/openobserve/o2-k8s-operator) applies:
`apiVersion: openobserve.ai/v1alpha1`, a `kind`, `metadata` and `spec`. The CLI reads `spec` by its camelCase field
names and converts it with the operator's own code, so a file behaves the same in both. It ignores `metadata`,
`spec.configRef` and anything the operator does at admission, such as running a function's `test` events; the
connection comes from your profile or the `OPENOBSERVE_*` variables. Only the first document of a multi-document
file is read.

```bash
o2 create alert -f examples/alerts/scheduled-sql-logs-alert.yaml --crd
o2 update alert -f examples/alerts/scheduled-sql-logs-alert.yaml --crd
o2 delete alert -f examples/alerts/scheduled-sql-logs-alert.yaml
```

`update` finds the resource by the name argument, or by the file's name when the argument is left out (`name` in
raw JSON, `spec.name` in CRD YAML). Dashboards have no name: `o2 update dashboard <id> -f FILE` takes the dashboard
ID. A raw update sends the file as the new object, so start from the full object, not only the fields to change:

```bash
o2 update template http-alert-raw -f examples/alerttemplates/raw/http-alert-template.json
o2 update dashboard 7417863561566760960 -f examples/dashboards/raw/dashboard.json --folder production
```

A file that is YAML with an `apiVersion:` line is refused before anything is sent, with a reminder to pass `--crd`.

Templates, destinations and functions also accept a short form, with `name` and the other fields at the top level
instead of under `spec`:

```yaml
name: basic_transformation
function: |
  .processed_at = now()
  .
```

## Organization and folder

`--org` always wins. Otherwise alerts, destinations, functions, pipelines and dashboards use the organization the
file names (`spec.org` in CRD YAML; `org_id` in raw JSON, except for dashboards), then `OPENOBSERVE_ORG_ID` or the
profile's. Templates always use `--org` or the profile's.

`create alert` and `create dashboard` take `--folder` with a folder name or ID, which overrides the file and creates
a missing folder by name. For a raw alert, the body's `folder_id` is set to match. Otherwise the file's folder is
used (`folderName` in CRD YAML, `folder_id` in raw JSON), or `default`. `update --crd` moves an alert or dashboard
when the file names another folder, which must already exist. A raw `update alert` leaves the alert in its folder;
move it with `o2 alert move <alert> --to-folder X`. `update dashboard --folder X` moves a dashboard in either format.

## Order

Create templates before the destinations that use them, destinations before alerts, and functions and pipeline
destinations before the pipelines that use them. Delete in the reverse order: the server refuses to delete a
template, destination or function that is still in use, and for a function the error names the pipelines.

## Moving resources between environments

Export the full object from the UI or the API of the source environment, remove the server's fields, and create it
in the target with another profile:

```bash
o2 create dashboard -f dashboard.json --profile prod --folder production
```

For resources kept in Git, CRD YAML works with both this CLI and the operator, so one file can serve ad-hoc
changes and a GitOps workflow.
