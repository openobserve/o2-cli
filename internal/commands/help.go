package commands

// Long help shared by the verb-first form (o2 update alert) and the resource-first form (o2 alert update).
const (
	longCreate = `Create a resource from a file.

By default the file is raw OpenObserve API JSON and is sent as it is: the JSON
the OpenObserve UI exports, or what the API returns for an existing object
without its IDs and timestamps. With --crd the file is the Kubernetes CRD YAML
the OpenObserve operator applies (apiVersion, kind, metadata, spec); the CLI
reads spec and ignores metadata and spec.configRef.

Create templates before the destinations that use them, destinations before
alerts, and functions before the pipelines that use them.`

	longCreateAlert = `Create an alert from raw API JSON, or from an Alert CRD with --crd.

--folder takes a folder name or ID and overrides the file's folder. A name that
does not exist is created. For a raw file, the body's folder_id is set to match.`

	longCreateDashboard = `Create a dashboard from raw API JSON, or from a Dashboard CRD with --crd.

--folder takes a folder name or ID and overrides the file's folder. A name that
does not exist is created. The new dashboard's ID is printed.`

	longUpdate = `Update a resource from a file, in place.

By default the file is raw OpenObserve API JSON, like 'o2 create': it replaces
the object as it is, so give the whole object, not only the fields to change.
With --crd the file is the Kubernetes CRD YAML the OpenObserve operator applies.

The name argument is optional when the file names the resource (name in raw
JSON, spec.name in a CRD). With --crd, templates, destinations and functions
also accept a short form, with name and the other fields at the top level.`

	longUpdateAlert = `Update an alert in place. The alert keeps its ID.

By default the file is raw API JSON (as for 'o2 alert create'); it replaces the
alert and leaves it in its folder; use 'o2 alert move' to change the folder.
With --crd the file is an Alert CRD: when its folderName (or folderId) differs
from the alert's folder, the alert is moved there first, and that folder must
already exist.

The alert must exist in the target organization (--org, the file's
organization, or the profile's); otherwise nothing is changed. Other
organizations are never searched.`

	longUpdateDashboard = `Update a dashboard in place. The dashboard keeps its ID.

By default the file is raw dashboard JSON (as for 'o2 dashboard create'). With
--crd it is a Dashboard CRD, whose folderName moves the dashboard. --folder
moves it in either case; the target folder must already exist.

The dashboard must exist in the target organization (--org, the file's org, or
the profile's); otherwise nothing is changed. Other organizations are never
searched.`

	longDelete = `Delete a resource by name, or by the name in a CRD file given with -f.

Alerts are deleted by name or ID, dashboards by ID. The server refuses to
delete a template, destination or function that is still in use.

With -f, the file's spec.org is used unless --org is given (templates ignore
it), and a name given as well is refused.`

	longDeleteDashboard = `Delete a dashboard by ID, or with -f every dashboard with the file's title in
the file's folder. --folder is looked up and never created.`

	longDeleteFunction = `Delete a function. When pipelines still use it, the server refuses and the
error names those pipelines.`

	longAlertLookup = `The alert is given by name or ID. Without --folder, the organization-wide alert
list and every alert folder the account can see are searched, because the
organization-wide list leaves out alerts a service account reaches only through
a folder grant. A name found in several folders is an error that lists them;
pass --folder or the ID.`

	longAlertGet = longAlertLookup + `

STATE and LAST_TRIGGERED are as in 'o2 alert list': the outcome of the alert's
last evaluation and when it last fired, from one list of the organization's
alerts; - when the alert has not run yet or the server does not report it.`

	longListAlert = `List alerts in the organization, or in one folder with --folder.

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
-o json and -o yaml carry them as state and last_triggered.`

	longFolder = `Manage folders of alerts, dashboards, reports and the other folder types.

Folders are namespaced by type: "Infrastructure" for alerts and
"Infrastructure" for dashboards are different folders, so pass --type for
anything but alert folders. A service account sees only the folders its role
grants. Update and delete take the folder ID; the default folder and folders
that still hold resources cannot be deleted.`

	longGetFolder = `Show a folder. The argument is tried as a folder ID first, then as a name;
--by-id limits it to IDs.`

	longCreateFolder = `Create a folder by name, or from a Folder CRD file with -f and --crd (as
'o2 export' writes it). A file may hold several folders; one that already
exists is an error, so use 'o2 apply' to create or update.`

	longUpdateFolder = `Rename a folder or change its description. Takes the folder ID; a flag that is
not given keeps its current value.`

	longPipeline = `Create, update, delete, pause and resume OpenObserve pipelines.

Pipeline names are matched without regard to case, because the server stores
them in lower case.`

	longDashboard = `Create, update, delete, and query OpenObserve dashboards.

Dashboards are addressed by their numeric ID, which create prints and list
shows.`

	longOrganizationGet = `Show an organization. With --summary, show its stream, function, dashboard,
alert and pipeline counts; with -o json or -o yaml, the summary is printed as
the server returns it.`

	longGet = `Get details of a specific resource.

With -o crd, templates, destinations, functions, pipelines, dashboards, alerts
and folders are printed as the Kubernetes CRD the OpenObserve operator applies,
like 'o2 export' does for many objects. --config-ref and --namespace fill in
spec.configRef and metadata.namespace.`

	longExport = `Export server objects as the Kubernetes CRDs the OpenObserve operator
applies, to adopt existing objects into GitOps. Export sends only reads, but
listing incident integrations makes the server create its built-in default
integration when the organization has none.

Without --kind, the kinds of its default (see --kind below) are exported;
identity kinds, organization-wide settings, fleets, incident integrations and
status page custom domains are exported only when --kind names them. Streams
are the logs, metrics and traces streams, with their settings. --folder limits
alerts, dashboards and folders to one folder; --name-prefix limits every kind
to names (dashboard titles; for a custom domain, its page's name) that start
with it. Without --dir the documents are printed to stdout as multi-document
YAML; with --dir each object is written to DIR/<kind>/<name>.yaml (mode 0600).

Settings at their server default are left out, so applying the file keeps
whatever the server holds for them. Redaction is classification-based:
destination headers, metadata values that may be keys, and passwords or tokens
in URLs are replaced by REDACTED_BY_O2_EXPORT, with a comment on the field. A
credential under a name the classifiers do not recognise, such as in a custom
collector component, is exported as it is, so review the files before sharing
them. 'o2 apply' keeps the server's value for a field that still holds the
placeholder and refuses to create a destination that does. It also refuses to keep one when
the object's endpoint changed (a URL's scheme, host, port or user name; a
synthetic's target, port, step URLs or cookie domain; any endpoint of collector
YAML; ${env:...} and ${file:...} references are compared exactly), so a
withheld credential is not filled into another host. Synthetic checks name the
Secrets of their credentials (auth, cookies, variables) as
REDACTED_BY_O2_EXPORT, and header values in their config and the password and
credential query values of their target URL are replaced by it. Composite
alerts are exported as CompositeAlert, their children named by alert ID; SLOs as SLO.
Status pages are exported as StatusPage and their custom domains as
StatusPageDomain for the o2-k8s-operator, which writes them; 'o2 apply' and
'o2 diff' skip both kinds with a warning, since the o2 CLI reads status pages
only, and apply or compare the rest of the export. A page's
components name their checks by ID, and pages whose names map to one
metadata.name get a hash of their ID in it. A password page keeps visibility
password, never public, and names a Secret <page>-<hash of its ID>-password,
with the label openobserve.ai/status-page-password=true, to create before the
operator applies it, since OpenObserve never returns the password; the hash
keeps one page's Secret from unlocking another in a later export. A page whose
list entry and read disagree on its visibility or password fails the export.
A custom domain claim names its page by statusPageRef when the page is
exported with it and no other page has its name, else by ID.
Kinds a server does not have (synthetics switched off) are skipped with a
warning unless --kind is given, and objects no CRD can express are skipped
with a warning.`

	longApply = `Create or update objects from files, so the server matches them.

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
--yes; without it nothing is sent.`

	longStream = `List streams and manage their settings: retention, partition keys, full-text
search keys, index and bloom filter fields, and the other per-stream switches.

Streams are addressed by name and type (--type, logs by default). A setting a
file leaves out keeps its value. Lists, such as full_text_search_keys, are the
whole desired list: the CLI sends the server only the entries to add and to
remove, the way the Kubernetes operator does. Deleting a stream deletes its
data, so 'o2 stream delete' needs --yes.`

	longStreamCreate = `Create an empty stream, as the OpenObserve UI does, so that settings can be
given before any data arrives. Ingestion also creates streams.

Stream names may only hold letters, digits, _ and :, which OpenObserve stores
unchanged. -f gives settings to set right after the stream is created: settings
JSON (see 'o2 stream update-settings'), or a Stream CRD with --crd, whose name
and streamType are then used. A stream that already exists is an error and is
left unchanged.`

	longStreamUpdateSettings = `Change a stream's settings to match a file.

The file is settings JSON in the server's form, for example
{"data_retention": 30, "full_text_search_keys": ["message", "log"]}, or the
whole output of 'o2 stream get NAME -o json'; with --crd it is a Stream CRD as
'o2 stream get NAME -o crd' prints it. Only the settings the file has are
changed. A list is the whole desired list, so an empty one removes every entry;
the server receives only the entries to add and to remove. Settings the server
maintains (index_updated_at and the like) are ignored; any other unknown key is
an error.`

	longComposite = `Create, update, show and delete composite alerts: alerts that fire when a
boolean expression over other alerts (their children) is true, for example
{errors} && ({latency} || !{traffic}).

Composites are alerts, so 'o2 alert list', enable, disable, move and
references work on them too. Raw API files give the expression over child
alert IDs ({3NdsTx...} && {3NdsTy...}); CompositeAlert CRD files name children
by key, each with an alertId or an alertRef to an Alert document in the same
file. 'o2 alert validate-composite' checks an expression without saving it.`

	longCompositeCreate = `Create composite alerts from raw API JSON (alert_type is set to composite),
or from the CompositeAlert documents of a CRD file with --crd. A child's
alertRef is resolved through the Alert document of that metadata.name in the
file, which must already be on the server. A name already used in the folder
is an error; use 'o2 apply' to create or update. The server refuses
real-time and composite children.`

	longCompositeUpdate = `Replace a composite alert from a file in the same forms as create. The
composite keeps its ID. A raw file keeps it in its folder; a CRD with a
different folder moves it there. Without an argument the composite is found
by the file's name.`

	longSLO = `Create, update, delete, show, pause and move service level objectives (SLOs).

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
and diff drop from a raw file, so the output can be applied again.`

	longSLOCreate = `Create SLOs from raw API JSON, or from the SLO documents of a CRD file with
--crd. An alert indicator's alertRef is resolved through the Alert document of
that metadata.name in the file. --folder takes an alerts folder name or ID and
wins over the file's; a missing folder is created. A name already used in the
folder is an error; use 'o2 apply' to create or update. The server creates its
internal stream slo_slices with an organization's first SLO.`

	longSLOUpdate = `Replace an SLO from a file in the same forms as create. The SLO keeps its ID;
edits that change what it measures restart its measurement. A raw file keeps
it in its folder; a CRD with a different folder moves it there. Without an
argument the SLO is found by the file's name.`

	longSynthetic = `Create, update, delete, show, pause and move synthetic checks: HTTP, TCP, TLS,
SSH and browser probes run on a schedule from the locations 'o2 synthetic
locations' lists. Checks live in synthetics folders; names need not be unique,
so a name several checks share needs --folder or the check ID.

Credentials are read only from files or stdin, never from flags. Get and
export show REDACTED_BY_O2_EXPORT for the credentials they recognise (auth,
cookies, variables, config header values, target URL passwords and credential
query values). Files are
raw API JSON or, with --crd, Synthetic CRD YAML whose secretRef and valueFrom
name Kubernetes Secret documents given in the same file.

Servers with ZO_SYNTHETICS_ENABLED=false have no synthetics routes; the
commands then say so.`

	longSyntheticCreate = `Create synthetic checks from raw API JSON (credentials in the file), or from
the Synthetic documents of a CRD file with --crd, whose credentials come from
the Kubernetes Secret documents of the same file. A credential that still holds
REDACTED_BY_O2_EXPORT, or names a Secret the file does not have, is refused
before any request. --folder takes a synthetics folder name or ID and wins over
the file's; a missing folder is created. A name already used is an error; use
'o2 apply' to create or update.`

	longSyntheticUpdate = `Replace a synthetic check from a file in the same forms as create; the check
keeps its ID. A credential that holds REDACTED_BY_O2_EXPORT (as 'o2 synthetic
get -o json' prints it), or names a Secret the file does not have, keeps the
server's value when the server returns it; a server that never returns
credentials, or a target, port, step URL or cookie domain that differs from the
server's, refuses the update, naming the field. A raw file keeps the check in
its folder; a CRD with a different folder moves it there.`

	longSavedView = `Create, update, delete, and show saved views of the logs, traces and metrics
explorers.

A view is given by its ID or by its name. The server keeps view names unique in
an organization ignoring case, and keeps a view's type (logs, traces or
metrics_explorer) once it is created. Files are raw API JSON
({"view_name", "view_type", "data"}) or, with --crd, SavedView CRD YAML.`

	longReport = `Create, update, delete, and show scheduled dashboard reports.

Reports are raw API JSON (the /api/v2 reports API) and live in reports folders;
there is no operator CRD for them. Saving a report needs no report server, but
running one does: the server renders it through the report server named by
ZO_REPORT_SERVER_URL. A server with that setting empty renders reports itself
and refuses to save one unless headless Chrome and the report user are set up,
and SMTP when the report has recipients; the error names what is missing.`

	longReportCreate = `Create a report from raw API JSON, as 'o2 report get -o json' prints it. The
server checks that every dashboard and tab it names exists. orgId is set to the
target organization, and the owner becomes the CLI's user. A report without
destinations only renders its dashboards; create it with "enabled": false to
keep it from running until it is ready. A name already used in the folder is an
error.`

	longDiff = `Compare objects in files with the server, field by field, without changing
anything. Takes the same files as 'o2 apply'.

A field the file does not set is compared only where an apply would clear it:
optional settings an update keeps (such as an alert's runbook or tags) and
server-filled fields of raw files and dashboards are left out; a null such a
file sets is compared with the whole stored value. Values the
export's classifiers recognise as credentials, also inside a list or object
that differs as a whole, show as REDACTED_BY_O2_EXPORT, and a field that
differs only in one reads "differs (secret, not shown)". A credential under a
name the classifiers do not recognise is shown as it is.

Alert and SLO queries are checked with OpenObserve as 'o2 apply' checks
them; a query the server says is invalid is reported as an error, and so is an
empty or whitespace-only query, also with --skip-query-validation, which turns
the server checks off.

Exits 0 when everything matches, 1 when an object differs or is missing on
the server, and 2 on an error, an invalid or empty query included.`
)
