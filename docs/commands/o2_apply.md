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
functions, folders, alerts, composite alerts, SLOs, pipelines, dashboards,
saved views, then synthetics. An object
is matched by name (streams by name and type, dashboards by title in their
folder, raw dashboards by dashboardId); a missing one is created and an
existing one is updated in place, keeping its ID. A stream's settings that the
file leaves out keep their value, and its lists are changed by adding and
removing entries, as the operator does. One
that already matches is left alone, so applying twice changes nothing. An alert,
composite alert, SLO or synthetic whose folder differs is moved, and a missing
folder is created.

A composite child's or an SLO alert indicator's alertRef names an Alert
document of the same files (by metadata.name); alertId names a server alert.
Two documents of one kind with the same metadata.name in one namespace are
refused, since a reference to them could mean either.
Status pages are managed by the o2-k8s-operator; the o2 CLI reads them only
(list, get, export). A StatusPage or StatusPageDomain document, or a raw
status page or custom domain body, is skipped with one warning per document,
and nothing is written for it; the other documents of the files are applied or
compared, so a default export applies as a whole. Files that hold nothing else
fail with "nothing to apply".
Kubernetes Secret documents in the files are never applied: they only give the
values a Synthetic's secretRef and valueFrom, an OncallTeam's emailFrom, and a
Destination's headersFrom name. Each data and stringData value is used exactly as written and must be a
YAML string: an unquoted 0123, 1e3, true, a date or an empty value is refused,
so quote it, and so is a key Kubernetes would store differently, such as 0123,
1e3, on or yes (a date-shaped key and references to it keep their text); names,
namespaces and labels must be strings, and merge keys (<<) are refused. For a Synthetic, a Secret that is not in
the files, or REDACTED_BY_O2_EXPORT, keeps the server's value on an update
when the server returns it and the endpoint is the server's, and fails a create.
A Destination's headersFrom takes each header value only from a Secret
document in the files, in exactly the Destination's metadata.namespace and
labelled openobserve.ai/destination-headers=true, as the operator requires. A
missing Secret or key, a missing label, a value shorter than 8 bytes, not
UTF-8, with a control character, longer than 8 KiB or holding
REDACTED_BY_O2_EXPORT, a Destination with headersFrom that cannot be read or
spells headersFrom, its fields or its metadata otherwise (headers_from,
nameSpace), or has headersFrom anywhere but under spec, stops the whole run
before any request, as does a raw API body with headersFrom. Header names,
metadata keys, labels and annotations are the user's own and never taken for
headersFrom. 'o2 destination create' and 'update' do not resolve headersFrom
and refuse a file that has it. Two Destinations writing
one server destination, by spec.name and resolved organization, when either
has headersFrom, stop it before any write. The server's value is never used in
its place. 'o2 diff' compares the resolved headers byte for byte and never
shows them.

--dry-run prints what would be created and updated, with the fields that would
change (secret values hidden as in 'o2 diff'), and changes nothing. A CRD
document with spec.managementPolicy DryRun is treated the same way on its own:
apply prints its plan, marked "managementPolicy DryRun, nothing written", and
writes nothing for it, while the other documents are applied; it needs no
--yes and is no second writer of a Destination with headersFrom. A DryRun
IncidentIntegration is not read at all, since the list it is matched through
creates the default integration; status pages stay skipped. managementPolicy
is never compared or sent; a value other than Enforce or DryRun (or Observe on
OrgSettings, AlertCalibrationConfig, OncallRoutingConfig and FleetSettings), a
null, empty or non-string value, a key that is managementPolicy up to letter
case, separators or one typo, or one outside spec stops the run before any
request; leave the key out for Enforce. A failed
object is reported and the others are still applied; the command then exits 1.

Before any write for a document, apply asks OpenObserve to check the queries of
Alerts (queryCondition.sql and promql) and SLOs (dual-query SQL, and the count
and time-slice PromQL expressions), in CRD and raw files, DryRun documents and
--dry-run included. The checks only parse and plan (result_schema and
parse_tree): no search runs. A document 'o2 diff' reports as unchanged, and a
query the server holds unchanged, is not checked again; one document's checks
share 4 seconds. An empty or whitespace-only query, a time-slice query in any
language included, is refused before any check or write, as the operator refuses
it, also with --skip-query-validation; a query a raw file leaves out is not
refused. When the first check of a document gets no answer (a timeout or a
connection failure), the server is taken to be down: the remaining documents of
the run are not checked, each with a warning. When the server says a query is
invalid, the document is refused with the message under its field path, such as
"spec.queryCondition.sql: Schema error: No field named nope", and nothing is
written for it. A timeout, a connection error, a 5xx, 401, 403 or 404, and SQL
over the document's own stream before it has a schema only print a warning. SQL
naming any other stream the target organization lacks is refused, so copying
alerts into another organization with --org needs their streams there first, or
--skip-query-validation, which turns the checks off; read-only mode skips them.
A kind that changes the whole organization is created or updated only with
--yes; without it nothing is sent.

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
      --crd                     read Kubernetes CRD YAML (multi-document) instead of raw API JSON
      --dry-run                 only print what would be created and updated, and the fields that would change
  -f, --file strings            file or directory to apply, repeatable; - reads stdin (required)
  -h, --help                    help for apply
      --skip-query-validation   do not ask OpenObserve to check Alert and SLO queries before writing or comparing
      --yes                     confirm creating or updating kinds that change the whole organization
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

