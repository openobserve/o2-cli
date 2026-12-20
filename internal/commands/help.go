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
delete a template, destination or function that is still in use.`

	longDeleteDashboard = `Delete a dashboard by ID, or with -f every dashboard with the file's title in
the file's folder. --folder is looked up and never created.`

	longDeleteFunction = `Delete a function. When pipelines still use it, the server refuses and the
error names those pipelines.`

	longAlertLookup = `The alert is given by name or ID. Without --folder, the organization-wide alert
list and every alert folder the account can see are searched, because the
organization-wide list leaves out alerts a service account reaches only through
a folder grant. A name found in several folders is an error that lists them;
pass --folder or the ID.`

	longListAlert = `List alerts in the organization, or in one folder with --folder.

When the organization-wide list is refused, as it can be for a service account,
the alert folders the account can see are listed instead.`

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
applies, to adopt existing objects into GitOps. Export only reads.

Every kind is exported unless --kind names some. --folder limits alerts,
dashboards and folders to one folder; --name-prefix limits every kind to names
(dashboard titles) that start with it. Without --dir the documents are printed
to stdout as multi-document YAML; with --dir each object is written to
DIR/<kind>/<name>.yaml (mode 0600).

Settings at their server default are left out, so applying the file keeps
whatever the server holds for them. Credentials are never exported: destination
headers, metadata values that may be keys, and passwords or tokens in URLs are
replaced by REDACTED_BY_O2_EXPORT, with a comment on the field. 'o2 apply'
keeps the server's value for a field that still holds the placeholder and
refuses to create a destination that does. Objects no CRD can express, such as
composite alerts, are skipped with a warning.`

	longApply = `Create or update objects from files, so the server matches them.

-f takes files and directories (read recursively for .yaml, .yml and .json),
and - for stdin. With --crd the files are Kubernetes CRD YAML as 'o2 export'
writes it, several documents per file allowed; without it every file is one
raw API JSON object, whose kind is told from its fields.

Objects are applied in dependency order: templates, destinations, functions,
folders, alerts, pipelines, then dashboards. An object is matched by name
(dashboards by title in their folder, raw dashboards by dashboardId); a missing
one is created and an existing one is updated in place, keeping its ID. One
that already matches is left alone, so applying twice changes nothing. An alert
whose folder differs is moved, and a missing folder is created.

--dry-run prints what would be created and updated, with the fields that would
change, and changes nothing. A failed object is reported and the others are
still applied; the command then exits 1.`

	longDiff = `Compare objects in files with the server, field by field, without changing
anything. Takes the same files as 'o2 apply'.

A field the file does not set is compared only where an apply would clear it:
optional settings an update keeps (such as an alert's runbook or tags) and
server-filled fields of raw files and dashboards are left out. Secret values
are never printed.

Exits 0 when everything matches, 1 when an object differs or is missing on
the server, and 2 on an error.`
)
