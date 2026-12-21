# Examples

Files for `o2 create`, `o2 update` and `o2 delete <resource> -f`, one directory per kind. Every file here was created against a
live OpenObserve server with the command shown in its directory's README.

| Directory | Kind | CRD files | Raw API file |
|-----------|------|-----------|--------------|
| [alerttemplates](alerttemplates/) | Alert templates | `*.yaml` | `raw/http-alert-template.json` |
| [destinations](destinations/) | Alert and pipeline destinations | `*.yaml` | `raw/http-alert-destination.json` |
| [alerts](alerts/) | Alerts | `*.yaml` | `raw/scheduled-sql-alert.json` |
| [functions](functions/) | VRL functions | `*.yaml` | `raw/basic-function.json` |
| [pipelines](pipelines/) | Pipelines | `*.yaml` | `raw/real-time-pipeline.json` |
| [dashboards](dashboards/) | Dashboards | `*.yaml` | `raw/dashboard.json` |
| [prometheusrules](prometheusrules/) | Prometheus rules for `o2 alert import-prometheus` and `o2 promrule render` | | |

Folders and organizations have no file format; create them with flags:
`o2 folder create Team --type dashboards`, `o2 organization create team-a`.

## Two file formats

`o2 create` reads one of two formats.

**Raw API JSON**, the default. The file is sent to the OpenObserve API as it is, so it must be JSON in the shape the
API expects: the shape the OpenObserve UI exports, or what the API returns for an existing object without its server
fields (IDs, owner, timestamps). Nothing is validated before the request.

```bash
o2 create template -f examples/alerttemplates/raw/http-alert-template.json
o2 create alert -f examples/alerts/raw/scheduled-sql-alert.json --folder team-a
```

**Operator CRD YAML**, with `--crd`. The same files the
[OpenObserve Kubernetes operator](https://github.com/openobserve/o2-k8s-operator) applies: `apiVersion`, `kind`,
`metadata` and `spec`. The CLI reads `spec`, converts it the way the operator does, and ignores `metadata` and
`spec.configRef`; the connection comes from your profile or the `OPENOBSERVE_*` variables. Only the first document
of a multi-document file is read.

```bash
o2 create template -f examples/alerttemplates/http-alert-template.yaml --crd
o2 create alert -f examples/alerts/scheduled-sql-logs-alert.yaml --crd
```

`o2 update` reads the same two formats: raw API JSON by default, CRD YAML with `--crd`. A raw update replaces the
whole object, so give all of it. `o2 delete <resource> -f` always reads CRD YAML. With `--crd`, and for
`delete -f`, templates, destinations and functions also accept a short form, with `name` and the other fields at the
top level instead of under `spec`.

Organization: `--org` wins. Otherwise alerts, destinations, functions, pipelines and dashboards use the file's
organization when it names one (`spec.org` in CRD YAML; `org_id` in raw JSON, except for dashboards), and then
`OPENOBSERVE_ORG_ID` or the profile's. Templates always use `--org` or the profile's.

## Order

Create templates before the destinations that use them, destinations before alerts, and functions and pipeline
destinations before the pipelines that use them. Delete in the reverse order: the server refuses to delete a
template, destination or function that is still in use.

A quick tour against a server with a logs stream named `default`:

```bash
o2 create template -f examples/alerttemplates/raw/http-alert-template.json
o2 create destination -f examples/destinations/raw/http-alert-destination.json
o2 create alert -f examples/alerts/raw/scheduled-sql-alert.json
o2 alert disable error-count-raw
o2 delete alert error-count-raw
o2 delete destination webhook-raw
o2 delete template http-alert-raw
```
