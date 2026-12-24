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
| `o2 apply -f FILE_OR_DIR`, `o2 diff -f FILE_OR_DIR` | yes, the default; one object per file | with `--crd`, several documents per file |
| `o2 export`, `o2 get <resource> NAME -o crd` | no | writes it |

Organizations have no file format: `o2 organization create team-a`. Folders are created by name
(`o2 folder create Team --type dashboards`), or from a `Folder` CRD with `o2 folder create -f folder.yaml --crd`.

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
object. `o2 get <resource> <name> -o crd` prints the full object as CRD YAML.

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
names and converts it with the operator's own code, so a file behaves the same in both. It does not connect by
`spec.configRef`, and ignores anything the operator does at admission, such as running a function's `test` events; the
connection comes from your profile or the `OPENOBSERVE_*` variables. `create`, `update` and `delete` read only the
first document of a multi-document file; `apply` and `diff` read them all. A file is at most 64 MiB, the files of one
command at most 256 MiB together and 10000 documents.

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

## Export, apply and diff

`o2 export` writes existing objects as CRD YAML, the starting point for keeping them in Git or for the operator.
It only reads. Settings at their server default are left out, so applying the file keeps whatever the server holds
for them, and IDs, owners and timestamps are never written.

```bash
o2 export --kind alert,template,destination,function,pipeline,dashboard,folder --dir ./crds --config-ref openobserve-prod
o2 export --kind dashboard --folder Team > team-dashboards.yaml
o2 export --kind stream,saved-view --name-prefix team_a_ --dir ./crds
o2 get alert high-error-rate -o crd
o2 stream get app_logs -o crd
o2 export --kind composite-alert,slo,synthetic --dir ./crds
```

Streams are exported with their settings: every switch, and the retention, query range, partition keys and field
lists that are set. A retention of 0 (the server's default) is left out, so applying the file keeps the target's.

Credentials the export recognises are withheld. Redaction is classification-based: every destination header value,
metadata values that may be keys (all but the server's known plain ones, such as `severity`), and passwords, tokens
and Slack or Teams webhook paths in URLs are replaced by `REDACTED_BY_O2_EXPORT`, with a comment on the field:

```yaml
headers:
  Authorization: REDACTED_BY_O2_EXPORT # secret not exported: put the real header value here; ...
```

A credential in a field or a custom collector component under a name the classifiers do not recognise is exported
as it is, so review exported files before sharing or committing them. `${env:...}` and `${file:...}` references are
exported as they are and compared exactly.

`o2 apply` keeps the server's value for a field that still holds the placeholder, so an exported file can be
changed and applied back. Creating a destination from such a file is refused until the real value is in it.

A `Destination` can take header values from Secrets with `spec.headersFrom` (o2-k8s-operator v2.3.0 and later), so
the Destination's spec holds no token; the Secret document still does, so keep that file as private as the token.
Only `o2 apply` and `o2 diff` resolve `headersFrom`. They read each value only from a Kubernetes `Secret` document in
the same files, labelled `openobserve.ai/destination-headers=true` and in exactly the Destination's
`metadata.namespace` (two documents that both leave it out match each other, and nothing else), as the operator
requires. Every `data` and `stringData` value of a Secret document is used exactly as written and must be a YAML
string: an unquoted `0123`, `1e3`, `true`, a date such as `2026-12-24`, or an empty value is refused, naming the Secret
and key, so quote such a value. A key must be one Kubernetes stores as written: an unquoted `0123`, `1e3`, `on`,
`yes` or `~` key is refused, since kubectl would store `83`, `1000`, `true`, `true` or nothing; a date-shaped key is
kept, and a reference to it keeps its text too. A Secret's `metadata.name`, `metadata.namespace` and label values must be strings,
its fields must be spelled exactly (`stringData`, not `stringdata`), and it may not use YAML merge keys (`<<`),
anchors or aliases:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: hook-auth
  namespace: team
  labels:
    openobserve.ai/destination-headers: "true"
stringData:
  token: Bearer change-me
---
apiVersion: openobserve.ai/v1alpha1
kind: Destination
metadata:
  name: hook
  namespace: team
spec:
  name: hook
  type: http
  url: https://example.com/alerts
  template: prebuilt_slack
  headersFrom:
    - name: Authorization
      valueFrom: {name: hook-auth, key: token}
```

A missing Secret or key, a Secret without the label, a value that is shorter than 8 bytes, not UTF-8, holds a
control character (CR, LF, tab), is longer than 8 KiB or holds `REDACTED_BY_O2_EXPORT`, or a Destination with
`headersFrom` that cannot be read or spells `headersFrom`, `valueFrom`, `name`, `key` or its `metadata.namespace`
any other way (another letter case, `headers_from`, `headers-from`), is refused before any request, and the whole
`apply` or `diff` stops. Two Destination documents that write one server destination (same `spec.name`, and the same
organization once names and identifiers are resolved) when either has `headersFrom` stop it before any write; that
check may list the organizations. A `headersFrom` key anywhere but directly under `spec` is refused too, since it
would be dropped; header names, `spec.metadata` keys, labels and annotations are the user's own and never taken for
it. A raw API body with `headersFrom` is refused. `o2 destination create` and `update` refuse a file with
`headersFrom` in any spelling (CRD YAML, short form or raw API JSON), or that mentions it and has a document that does
not parse, before any request, and say to convert it to a Destination CRD with its Secret documents and run
`o2 apply -f hook.yaml --crd`. `o2 delete destination -f hook.yaml` is
unchanged. The server's current value is never used in its place. headersFrom needs `type: http`; a name may not repeat within `headersFrom`, nor be in both
`headers` and `headersFrom`, in any letter case. `o2 diff` compares the resolved headers byte for byte and shows a
changed one only as `differs (secret, not shown)`. `o2 export` is unchanged: header
values are exported as `REDACTED_BY_O2_EXPORT` and no `headersFrom` is written.
Objects no CRD can express, such as Slack app destinations, are skipped with a warning.

Composite alerts are exported as `CompositeAlert`, their children named by alert ID (a comment gives each child's
name), so the file applies to the same organization; for another one, replace the IDs with `alertRef`s to the `Alert`
documents. SLOs are exported as `SLO`; an alert indicator names its alert by ID. Synthetic checks are exported as
`Synthetic`: the Secrets of their credentials (auth, cookie and variable values) are named `REDACTED_BY_O2_EXPORT`,
and header values in their config, and the password and credential query values of their target URL, are replaced
by it. A withheld target URL credential is filled in again only while the target keeps its origin. On an update, a credential whose Secret is the placeholder or
is not in the files keeps the server's value when the server returns it; a server that never returns credentials
refuses the update and names the field. To create the check, name real Secrets and add them to the files as
Kubernetes `Secret` documents (`data` or `stringData`); `o2 apply` reads them and never applies them.

Status pages are read-only in the CLI: `o2 status-page list` and `get`, `o2 status-page domain list` and `o2 export`
read them, and they are written through the o2-k8s-operator. `o2 apply` and `o2 diff` skip every `StatusPage` or
`StatusPageDomain` document, and every raw status page or custom domain body, with one warning per document
(`<file>: skipped StatusPage <name>: status pages are managed by the o2-k8s-operator; the o2 CLI reads them only`), and
write nothing for it. They apply or compare the other documents, so a default `o2 export` directory, which holds status
pages, applies as a whole; files that hold only status pages, custom domains or Secrets fail with "nothing to apply".
Status pages are exported as `StatusPage` for the operator, their components naming checks by ID (`syntheticIds`).
OpenObserve never returns a page password, so a password page keeps `visibility: password`, never public, and names a
Secret `<page>-<hash of its ID>-password` (key `password`, label `openobserve.ai/status-page-password=true`) that must
be created before the operator applies the page. A page whose list entry and read disagree on its visibility or
password fails the export. Pages that share a name are exported with a warning, since a page is matched by name when
it is applied. Custom domain claims (`StatusPageDomain`) are exported only with `--kind status-page-domain`, because
applying a claim to another server starts a second claim with a new DNS record; a claim names its page by
`statusPageRef` when the page is exported with it and no other page has its name, and by `statusPageId` otherwise.

`o2 apply` creates what is missing and updates what differs, in dependency order: streams, templates,
destinations, functions, folders, alerts, composite alerts, SLOs, pipelines, dashboards, saved views, synthetic checks.
A composite child's or SLO alert indicator's `alertRef` names an `Alert` document of the same files by
`metadata.name`. Objects are matched by name (streams by
name and type, dashboards by title in their folder); an update keeps the ID, and an object that already matches is
not written, so a second apply changes nothing. Two documents of one kind with the same `metadata.name` in one
namespace are refused, since a reference to them could mean either. A stream's settings that the file leaves out keep their value, and
its lists are changed by adding and removing entries, as the operator does.
`--dry-run` lists what would change, field by field.

```bash
o2 diff -f ./crds --crd                       # exit 0: same, 1: different or missing, 2: error
o2 apply -f ./crds --crd --dry-run
o2 apply -f ./crds --crd --profile staging    # the same objects in another environment
o2 apply -f alert.json -f dashboard.json      # raw API JSON; the kind is told from the fields
```

`o2 diff` compares the fields an apply would write. A field the file leaves out is not reported when an update keeps
the server's value for it (an alert's optional settings such as tags or runbook URL, a destination's output format)
or when the server fills it in (most of a dashboard's or pipeline node's settings). Values the export's classifiers
recognise as credentials are shown as `REDACTED_BY_O2_EXPORT`; one they do not recognise is shown as it is.

## Moving resources between environments

Export from the source environment and apply to the target with another profile:

```bash
o2 export --kind dashboard --folder production --dir ./prod --profile source
o2 apply -f ./prod --crd --profile target
```

Raw API JSON works too: take the full object from the UI or the API, remove the server's fields, and create it with
`o2 create dashboard -f dashboard.json --profile prod --folder production`.

CRD YAML works with both this CLI and the operator, so one file can serve ad-hoc changes and a GitOps workflow.
