---
page_title: "o2 export"
description: |-
  Export server objects as Kubernetes operator CRDs
---

## o2 export

Export server objects as Kubernetes operator CRDs

### Synopsis

Export server objects as the Kubernetes CRDs the OpenObserve operator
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
with a warning.

```
o2 export [flags]
```

### Examples

```
  o2 export --kind alert,template,destination --dir ./crds
  o2 export --kind dashboard,alert --folder Production --dir ./crds --config-ref openobserve-prod
  o2 export --kind function > functions.yaml
  o2 export --kind pipeline --name-prefix team_a_ --namespace observability
```

### Options

```
      --config-ref string    name of the OpenObserveConfig the CRDs refer to (default "openobserve-account")
      --dir string           write one file per object under DIR/<kind>/ instead of printing to stdout
      --folder string        only alerts, dashboards and folders in this folder (name or ID)
  -h, --help                 help for export
      --kind strings         kinds to export: stream, org-settings, ingestion-token, service-account, role, group, regex-pattern, stream-pattern-association, template, destination, function, folder, oncall-team, oncall-ownership-rule, incident-integration, alert-calibration-config, oncall-routing-config, alert, composite-alert, slo, anomaly-alert, pipeline, dashboard, saved-view, synthetic, status-page, status-page-domain, downtime, fleet-settings, fleet-config, fleet; org-settings, ingestion-token, service-account, role, group, incident-integration, alert-calibration-config, oncall-routing-config, status-page-domain, fleet-settings, fleet-config, fleet only when named (default [stream,regex-pattern,stream-pattern-association,template,destination,function,folder,oncall-team,oncall-ownership-rule,alert,composite-alert,slo,anomaly-alert,pipeline,dashboard,saved-view,synthetic,status-page,downtime])
      --name-prefix string   only objects whose name (dashboards: title) starts with this
      --namespace string     metadata.namespace of the CRDs (default: none)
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

