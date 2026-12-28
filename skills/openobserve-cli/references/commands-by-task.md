# Commands by task

Every command below parses against the CLI's command tree (a unit test checks
it). `--help` on any command shows every flag.

## Check the connection

```bash
o2 status
o2 status --profile prod -o json
o2 list organizations
```

## Dashboards

```bash
o2 list dashboard --folder production          # IDs, titles, folder
o2 get dashboard 7417863561566760960
o2 create dashboard -f dashboard.json --folder production      # raw API JSON
o2 create dashboard -f dashboard.yaml --crd                    # operator CRD YAML
o2 update dashboard 7417863561566760960 -f dashboard.yaml --crd      # CRD YAML; keeps the ID
o2 delete dashboard 7417863561566760960
o2 delete dashboard -f dashboard.yaml          # every dashboard with that title in that folder; a --folder naming another folder is refused
```

`list dashboard` without `--folder` lists the `default` folder.

## Alerts

```bash
o2 list alert                                  # whole organization, with STATE and LAST_TRIGGERED
o2 list alert --folder team-a --enabled-only
o2 get alert high-error-rate --folder team-a
o2 create alert -f alert.json --folder team-a  # creates team-a if missing
o2 create alert -f alert.yaml --crd
o2 update alert -f alert.yaml --crd                  # name from spec.name; moves if folderName changed
o2 update alert high-error-rate -f alert.yaml --crd
o2 alert disable high-error-rate
o2 alert enable 3NdsTxWt4WZfdK4wBKxdIVXJqjt    # by ID
o2 delete alert high-error-rate --folder team-a
o2 update alert high-error-rate -f alert.json  # raw JSON: replaces the alert, keeps ID and folder
o2 alert move high-error-rate --to-folder platform
o2 alert validate-composite -f expression.json # {"expression": "{<id>} && !{<id>}"}
o2 alert references high-error-rate
```

## Templates and destinations

```bash
o2 create template -f template.json
o2 list template
o2 get template slack-template -o yaml
o2 update template -f template.yaml --crd
o2 create destination -f destination.json
o2 list destination --type http
o2 delete destination slack                    # fails while an alert uses it
o2 delete template slack-template              # fails while a destination uses it
```

## Pipelines and functions

```bash
o2 create function -f function.json
o2 function test add_environment --test-file events.json
o2 create pipeline -f pipeline.json
o2 list pipeline
o2 pipeline pause route-errors
o2 pipeline resume ROUTE-ERRORS                # names match in any case
o2 update pipeline -f pipeline.yaml --crd
o2 delete pipeline route-errors
o2 delete function add_environment             # the error names pipelines still using it
```

`events.json` is a JSON array of event objects, or one object.

## Folders

```bash
o2 list folder --type dashboards
o2 folder create Platform --type alerts --description "Platform team"
o2 get folder Platform --type alerts
o2 folder update 7123abc --type alerts --name "Platform SRE"   # takes the ID; omitted flags keep their value
o2 folder delete 7123abc --type alerts                         # must be empty, and not the default folder
```

## Organizations

```bash
o2 list organizations
o2 organization create team-a                  # prints the new identifier
o2 organization get team-a --summary
o2 list alert --org team-a
```

## Prometheus rules

```bash
o2 alert export-prometheus --prometheus-url http://prometheus:9090 -f rules.yaml
o2 alert import-prometheus -f rules.yaml --destination slack --dry-run
o2 alert import-prometheus -f rules.yaml --destination slack --folder imported --disabled
o2 alert generate-k8s -f rules.yaml --destination slack --config-ref openobserve-account
o2 promrule render -f prometheusrule.yaml --binding binding.yaml
```

`import-prometheus` reads plain rules files (`groups:`), not `PrometheusRule`
objects; `promrule render` reads both.

## Profiles

```bash
o2 configure                                   # interactive
o2 configure --profile prod
o2 configure set endpoint https://o2.example.com --profile prod
o2 configure set token "$TOKEN" --profile prod # clears the stored password
o2 configure get endpoint --profile prod
o2 configure list
```

## Streams, saved views and reports

```bash
o2 stream list --type logs                                 # name, type, docs, size, retention, compressed size, last data
o2 stream get app_logs -o json                             # settings in the server's form
o2 stream create app_logs -f settings.json                 # empty stream, then the file's settings
o2 stream update-settings app_logs -f settings.json        # only the keys in the file; lists are the whole list
o2 stream update-settings -f stream.yaml --crd             # from a Stream CRD
o2 stream delete old_logs --yes                            # deletes the data too; refused without --yes
o2 saved-view list --type traces
o2 saved-view create -f view.json                          # {"view_name", "view_type", "data"}
o2 saved-view update "Errors last hour" -f view.json       # keeps the ID and type
o2 report list --folder weekly
o2 report get weekly-errors -o json
o2 report create -f report.json --folder weekly            # raw /api/v2 report JSON
```

## Export, apply and diff (GitOps)

```bash
o2 export --kind alert,template,destination --dir ./crds   # read-only; one file per object
o2 export --kind dashboard --folder Team --config-ref openobserve-prod > team.yaml
o2 get alert high-error-rate -o crd                        # one object as a CRD
o2 diff -f ./crds --crd                                    # exit 0 same, 1 different, 2 error or invalid query
o2 apply -f ./crds --crd --dry-run                         # what would be created or updated
o2 apply -f ./crds --crd                                   # in dependency order: streams ... alerts, composites, SLOs ... synthetics
o2 apply -f alert.json -f dashboard.json                   # raw API JSON; the kind is told from the fields
o2 apply -f ./crds --crd --skip-query-validation           # do not ask the server to check Alert and SLO queries
```

Before writing a document, `apply` (and `diff`) ask the server to parse new or
changed Alert and SLO queries, without running a search. A query the server
calls invalid is refused under its field path, such as
`spec.queryCondition.sql: Schema error: No field named nope`, and nothing is
written for that document; an unreachable server or a 5xx, 401, 403 or 404
only warns. Copying alerts into another organization with `--org` refuses SQL
over a stream that organization lacks (other than the alert's own stream):
create the streams there first, or pass `--skip-query-validation`.

Exported destinations hold `REDACTED_BY_O2_EXPORT` instead of header values,
secret metadata and URL credentials. Redaction is classification-based; review
exports before sharing them. Apply keeps the server's value for those
on update; put real values in the file before creating the destination
elsewhere.

A Destination's `headersFrom` values come only from Kubernetes Secret
documents in the same files, in exactly the Destination's `metadata.namespace`
(both left out also match) and labelled `openobserve.ai/destination-headers=true`;
a missing Secret, key or label, a value under 8 bytes, multi-line or over
8 KiB, no `type: http`, or a Destination with headersFrom that cannot be read,
stops
`apply` and `diff` before any request. Only `apply` and `diff` resolve
headersFrom: `destination create|update` refuse such a file, raw JSON
included, so convert it to a Destination CRD with its Secret documents and use
`o2 apply -f hook.yaml --crd`. The server's value is never used in its place.
The Secret file still holds the value, so keep it private.

## Composite alerts, SLOs and synthetic checks

```bash
o2 alert composite create -f composite.yaml --crd   # children: alertRef to an Alert in the file, or alertId
o2 alert composite get checkout-down -o crd         # children named by alert ID
o2 alert composite delete checkout-down             # the children are kept
o2 slo list                                         # adds ATTAINMENT and BUDGET_LEFT, - until measured
o2 slo create -f slo.json --folder Production       # raw API JSON; --crd for SLO CRDs
o2 slo disable checkout-availability                # stop measuring, keep the definition
o2 slo move checkout-availability --to-folder Team
o2 slo groups checkout-availability                 # per-group status of a grouped SLO
o2 synthetic locations                              # IDs for a check's locations
o2 synthetic create -f check.yaml --crd             # credentials from Secret documents in the file
o2 synthetic get homepage -o json > homepage.json   # credentials print as REDACTED_BY_O2_EXPORT
o2 synthetic update homepage -f homepage.json       # placeholders keep the server's values
o2 synthetic disable homepage
```

Synthetic credentials are never given as flags. Exported checks name their
Secrets as `REDACTED_BY_O2_EXPORT`, and withhold the password and credential
query values of the target URL, filled in again only while the target keeps its
origin; give the real Secret names (and the Secret
documents, for `o2 apply`) before creating the check elsewhere.

## Status pages and custom domains (read-only)

```bash
o2 status-page list                                         # visibility and whether a password is set, never the password
o2 status-page get "Acme status"                            # components with their check names
o2 status-page get "Acme status" -o crd                     # the StatusPage CRD for the operator
o2 status-page domain list "Acme status"                    # the TXT or CNAME record each claim needs (Enterprise)
o2 status-page domain verify 2zM0hQ3rVb1nYk8sT5wLd9cXfAe    # DNS re-check now; keeps an unverified claim 7 more days
o2 export --kind status-page,status-page-domain --dir ./crds  # domains only when named
```

The CLI never writes status pages or claims: create, change and delete them
through the o2-k8s-operator's `StatusPage` and `StatusPageDomain` resources.
`o2 apply` and `o2 diff` skip each document of those kinds, or a raw status page
or custom domain body, with the warning "<file>: skipped StatusPage <name>:
status pages are managed by the o2-k8s-operator; the o2 CLI reads them only",
and apply or compare the rest of the files. A password page is exported
with `visibility: password` and `passwordSecretRef: {name: <page>-<ID hash>-password}`,
a Secret of its own whatever the export's order or filter; create that Secret,
labelled `openobserve.ai/status-page-password=true`, before the operator applies
the page. A page whose list entry and read disagree on its visibility or password
fails the export and `get`.

## Enterprise kinds: anomaly alerts, downtimes, regex patterns, on-call, incident integrations

```bash
o2 anomaly-alert create -f anomaly.json --folder Production   # raw API JSON; --crd for AnomalyAlert CRDs
o2 anomaly-alert disable checkout-latency                      # stop training and evaluating, keep the settings
o2 anomaly-alert get checkout-latency -o crd
o2 downtime create -f downtime.yaml --crd                      # targets by folderNames and alertRefs
o2 downtime cancel db-upgrade                                  # end it now, or call off a scheduled one
o2 downtime move db-upgrade --to-folder Maintenance
o2 regex-pattern create -f pattern.json
o2 regex-pattern associate emails --stream app_logs --field message --policy Redact
o2 regex-pattern associations --stream app_logs
o2 regex-pattern dissociate emails --stream app_logs --field message
o2 oncall team create payments --member alice@example.com
o2 oncall schedule set --team payments -f schedule.json        # raw API JSON body, also policy and channel
o2 oncall ownership create --team payments --dimension service=checkout
o2 incident-integration create --name grafana-prod --source-type grafana --token-file ./grafana.token
o2 incident-integration rotate 3NjP7ba46dp6qjYfICGO2ZOLAGv --token-file ./grafana.token --force
o2 incident-integration senders 3NjP7ba46dp6qjYfICGO2ZOLAGv    # no side effect, unlike list and get
o2 export --kind anomaly-alert,downtime,regex-pattern,oncall-team --dir ./crds
o2 export --kind incident-integration --dir ./crds             # only when named; never with a token
```

Every get takes `-o crd`. `o2 export` writes stream pattern associations and
on-call ownership rules too, naming an exported pattern or team by
`patternRef` or `teamRef`; `o2 apply` and `o2 diff` read these kinds only with
`--crd`. A finished (ended or cancelled) downtime is not exported.

## Identity and access: users, service accounts, roles, groups, ingestion tokens

Every change needs `--yes`; without it nothing is sent.

```bash
o2 user roles                                                  # built-in roles --role accepts on this server
o2 user create --email jane@example.com --role admin --password-file ./jane.pw --yes
o2 user update jane@example.com --password-file ./new.pw --yes
o2 user add-to-org jane@example.com staging --role admin --yes
o2 service-account create --email ci@example.com --token-file ./ci.token --yes
o2 service-account rotate-token ci@example.com --secret-yaml ./ci-secret.yaml --yes   # Secret with username and token
o2 role create readers --permission stream=AllowList --permission stream:app_logs=AllowGet --yes   # Enterprise with OpenFGA
o2 role update readers --add-user jane@example.com --remove-permission stream:app_logs=AllowGet --yes
o2 group create sre --user jane@example.com --role readers --yes
o2 resources list                                              # resource types a permission can name
o2 ingestion-token create --name collectors --token-file ./collectors.token --yes
o2 ingestion-token disable collectors --yes                    # no delete API; the name can never be reused
o2 export --kind ingestion-token,service-account,role,group --dir ./crds   # only when named; never with a token
```

List output never carries a token; `o2 ingestion-token list` masks each to its
last four characters. `o2 apply` creates or changes these kinds only with
`--yes`, resolves group `roleRefs` from the files, and refuses the CLI's own
service account.

## Read-only mode

```bash
o2 export --dir ./crds --read-only                             # or OPENOBSERVE_READ_ONLY=true
```

## RUM token and request rate

```bash
o2 rum-token get                               # prints a credential; keep it out of logs
o2 list alert --max-rps 2                      # or OPENOBSERVE_MAX_REQUESTS_PER_SECOND=2
o2 list alert --max-retries 0                  # or OPENOBSERVE_MAX_RETRIES=0: fail on the first 429
```

## Shell completion

```bash
o2 completion zsh > "${fpath[1]}/_o2"
o2 completion bash > /etc/bash_completion.d/o2
```

## Organization and platform admin

```bash
o2 organization rename "Payments team" --yes
o2 org-settings get -o crd
o2 org-settings set --set scrape_interval=30 --yes            # only the keys given are sent
o2 password-policy get                                         # instance-wide, on _meta
o2 password-policy set -f policy.json --yes                    # the file is laid over the current policy
o2 alert calibration set --frequency-minutes 720 --yes
o2 oncall routing set --team payments --yes                    # --clear before deleting that team
o2 cipher-key create app_key --key-file key.b64 --yes          # material from a file or --key-stdin
o2 cipher-key list -o json                                     # secrets shown as [redacted]
o2 fleet config validate -f collector.yaml                     # exit 1 on an error finding
o2 fleet config create edge-otel -f collector.yaml --yes
o2 fleet config publish edge-otel -f collector.yaml --message v1 --yes
o2 fleet config get edge-otel --yaml                          # recognised credentials shown as REDACTED_BY_O2_EXPORT; review before sharing
o2 fleet create edge --config-id edge-otel --yes
o2 fleet token create edge-hosts --fleet edge --token-file edge.token --yes
o2 fleet token revoke 3NjlOvysWViGy1IJKOy24U35wPO --yes
o2 fleet settings set -f fleet-settings.json --yes
o2 ratelimit list --global
o2 ratelimit update -f rules.json --role editor --yes
o2 export --kind org-settings,alert-calibration-config,fleet-settings,fleet-config,fleet,oncall-routing-config --dir ./org
```

The org kinds are exported only when `--kind` names them, singletons with
`managementPolicy: Observe`, and `o2 apply` writes them only with `--yes` and
`Enforce` (or no policy, which means `Enforce`); `DryRun` only previews, and any
other spelling is refused. On every CRD kind `o2 apply` applies,
`managementPolicy: DryRun` makes it print the document's plan and write nothing
for it (no `--yes` needed); a DryRun IncidentIntegration is not read at all, and
status pages stay skipped. `o2 diff` ignores the field.

