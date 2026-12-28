---
name: openobserve-cli
description: Drive the o2 command-line interface for OpenObserve to create, list, inspect, update, move, enable, disable, pause, test and delete dashboards, alerts, alert templates, destinations, pipelines, VRL functions, folders, stream settings, saved views, reports, composite alerts, SLOs, synthetic checks and organizations; list, inspect and export status pages and their custom domains (read-only in the CLI); configure profiles and OPENOBSERVE_* environment variables; choose between raw API JSON and operator CRD YAML files; import Prometheus alerting rules; and decode o2 and OpenObserve API errors. Use whenever a task mentions the o2 CLI, an `o2 ...` command, ~/.o2/config.yaml, or scripting OpenObserve from a shell or CI job.
---

# OpenObserve CLI (`o2`)

Every rule here comes from the CLI's code and tests, and the commands were run
against a live OpenObserve server. Where a rule says the server refuses
something, it is because it did.

## Before running anything

1. **Where is the server and who is calling?** Run `o2 status` first. It prints
   the resolved profile, endpoint, organization, username, the server's build
   type (`opensource`, `enterprise`, `cloud`) and version, and whether the
   credentials work, and exits 1 when they do not. Add `-o json` to parse it.
2. **Which file format?** `o2 create` and `o2 update` send raw API JSON unchanged
   by default; `--crd` reads operator CRD YAML. A raw update replaces the whole
   object. `o2 delete <resource> -f` reads CRD YAML only. Mixing them up is the
   most common cause of HTTP 400. See
   [files-and-formats](references/files-and-formats.md).

## Connection

```bash
export OPENOBSERVE_ENDPOINT=https://openobserve.example.com
export OPENOBSERVE_USERNAME=ci-bot@example.com
export OPENOBSERVE_PASSWORD="$TOKEN"     # a password, or a service account token
export OPENOBSERVE_ORG_ID=default
o2 status
```

Precedence, highest first: `--org`; `OPENOBSERVE_*`; the profile chosen by
`--profile`, else `O2_PROFILE`, else `default`, in `~/.o2/config.yaml` (or
`--config`). A profile's credentials are never sent to another endpoint: if
`OPENOBSERVE_ENDPOINT` differs from the profile's, set `OPENOBSERVE_USERNAME`
and `OPENOBSERVE_PASSWORD` too. Details in
[authentication](references/authentication.md).

Never print, log or commit a password or token. `o2 configure get password`
prints `********` by design; do not try to work around it.

## Command shape

The resources below have two equivalent forms: `o2 <verb> <resource>` and
`o2 <resource> <verb>` (`o2 list alert` = `o2 alert list`). Verbs are `list`,
`get`, `create`, `update`, `delete`. Resources and aliases: `organization`
(`org`, `orgs`; `organizations` for list; `list`, `get` and `create` only),
`dashboard` (`dash`), `alert`, `template`, `destination` (`dest`), `pipeline`
(`pipe`), `function` (`func`), `folder`. Every other resource (`stream`,
`synthetic`, `slo`, ...) has only the resource-first form (`o2 stream list`).
Extra verbs exist only in the resource-first form:

| Command | Does |
|---|---|
| `o2 alert enable NAME` / `disable NAME` | Turn an alert on or off |
| `o2 alert move NAME --to-folder F` | Move an alert to an existing folder; the ID is kept |
| `o2 alert validate-composite -f expr.json` | Ask the server to check a composite expression; saves nothing, exits 1 when invalid |
| `o2 alert references NAME` | Composite alerts that use the alert (plus a count of hidden ones) |
| `o2 rum-token get` | The signed-in user's RUM token (a credential: never log it) |
| `o2 alert import-prometheus -f rules.yaml --destination D` | Prometheus rules to PromQL alerts (`--dry-run` first) |
| `o2 alert export-prometheus --prometheus-url URL -f rules.yaml` | Save a live Prometheus's alerting rules |
| `o2 alert generate-k8s -f rules.yaml --destination D --config-ref C` | Write operator `Alert` manifests |
| `o2 export --kind alert,dashboard --dir ./crds` | Write existing objects as operator CRDs (read-only) |
| `o2 stream update-settings NAME -f settings.json` | Change a stream's retention, keys and index fields |
| `o2 saved-view list`, `o2 report list` | Saved explorer views and scheduled dashboard reports |
| `o2 alert composite create -f composite.yaml --crd` | Composite alert over child alerts (`alertRef` or `alertId`) |
| `o2 slo list`, `o2 slo enable NAME`, `o2 slo move NAME --to-folder F` | Service level objectives |
| `o2 synthetic list`, `o2 synthetic locations` | Synthetic checks and the locations they probe from |
| `o2 status-page list`, `o2 status-page domain list PAGE` | Status pages, and the custom domains of one with the DNS record each needs (read-only: the operator writes them) |
| `o2 apply -f ./crds --crd [--dry-run]` | Create or update from files in dependency order; unchanged objects are left alone |
| `o2 diff -f ./crds --crd` | Field-level comparison with the server; exit 0 same, 1 different, 2 error (an invalid query included) |
| `o2 pipeline pause NAME` / `resume NAME` | Disable or enable a pipeline |
| `o2 function test NAME --test-file events.json` | Run a saved function on sample events |
| `o2 organization get ORG --summary` | Stream, function, dashboard, alert and pipeline counts |
| `o2 promrule render -f rules.yaml [--binding b.yaml]` | Offline preview of PrometheusRuleBinding output |

Task-by-task recipes: [commands-by-task](references/commands-by-task.md).

## Output and exit codes

- Results go to stdout. Progress, warnings and success lines (prefixed `✅`,
  `⚠️`, `ℹ️`) go to stderr, so `-o json` or `-o yaml` on stdout can be piped to
  `jq` or `yq`.
- A failure prints one line, `❌ Error: <message>`, on stderr and exits 1. No
  usage text follows.
- `-o json` from `get` and `list` is the CLI's summary (name, ID, folder,
  enabled...), **not** an object `create` accepts. Never round-trip it into
  `o2 create`.
- An empty list prints **nothing** on stdout, even with `-o json`, plus a
  `⚠️  Warning: No ... found` line on stderr, and exits 0. In scripts, treat
  empty stdout as `[]`: `out=$(o2 list alert -o json); echo "${out:-[]}" | jq ...`.
- `-o wide` adds columns to tables.
- Live state, read in one list call per command: `o2 alert list` and `get` add
  `STATE` (`firing`, `ok`, `error`, `disabled`, `silenced`: the last
  evaluation's outcome) and `LAST_TRIGGERED` (RFC 3339 UTC); `o2 stream list`
  and `get` add `COMPRESSED_MB` and `LAST_DATA` (newest persisted record);
  `o2 slo list` and `get` add `ATTAINMENT` and `BUDGET_LEFT` (percent). `-`
  means not evaluated or measured yet, or a server that does not report it.
  JSON keys: `state`, `last_triggered`, `last_data`, and on SLOs
  `live_status.attainment` and `live_status.error_budget_remaining`, left out
  when unknown (raw SLO files drop `live_status`, so get output still applies).

## Identifiers

- **Alerts**: name or ID. Names are unique per folder, not per organization. A
  name in several folders fails with `alert name 'x' exists in folders [...];
  pass --folder or the alert ID`. Get IDs from `o2 list alert -o json`.
- **Dashboards**: numeric ID only. `create` prints it; `list --folder F` shows it.
- **Pipelines**: name (any case; the server stores lower case) or ID.
- **Templates, destinations, functions**: exact name.
- **Folders**: `--folder` takes an ID, then a name, within one folder type.
  `folder update` and `folder delete` need the ID. Pass `--type dashboards` for
  anything but alert folders.
- **Organizations**: identifier or display name; a display name shared by two
  organizations is an error, so prefer identifiers.

## Rules that save a round trip

- Create in dependency order: template, then destination, then alert; function
  and pipeline destination, then pipeline. Delete in reverse: a template,
  destination or function in use cannot be deleted.
- Only `create alert --folder`, `create dashboard --folder` and
  `alert import-prometheus --folder` create a missing folder. Every other
  command fails with `... folder 'x' not found (create it with 'o2 folder create
  x --type ...')`.
- `update alert` and `update dashboard` update in place and keep the ID. With
  `--crd`, a different `folderName` in the file moves the resource; the target
  folder must exist. A raw alert update keeps the folder: use
  `o2 alert move NAME --to-folder X`. `update dashboard --folder X` moves a
  dashboard. They, and `update destination|pipeline --crd`, never touch
  another organization: a name missing from the target organization fails.
- `delete alert|dashboard -f FILE` searches only the file's folder
  (`folderName`, else `folderId`); a `--folder` naming another folder is
  refused.
- `--max-rps N` (or `OPENOBSERVE_MAX_REQUESTS_PER_SECOND`) bounds the request
  rate on a rate-limited organization; 0 means no bound, the default is 10.
  `--max-retries N` (or `OPENOBSERVE_MAX_RETRIES`, 0 to 100, default 5) is how
  often a request refused with 429 is retried; 0 turns retries off.
- `o2 export` and `get ... -o crd` write operator CRDs. Credentials the
  classifiers recognise (destination headers, secret metadata, tokens in URLs)
  become `REDACTED_BY_O2_EXPORT` with a comment; never try to recover them.
  Redaction is classification-based, so review exports before sharing them. `o2 apply` keeps the server's value for a
  field that still holds the placeholder and refuses to create one that does. It
  refuses to keep it when the URL's scheme, host, port or user name changed (or a
  synthetic's target, port, step URL or cookie domain, or any collector
  endpoint); then put the real credential in the file.
- Run `o2 diff` or `o2 apply --dry-run` before `o2 apply`. `o2 diff` exits 0
  when everything matches, 1 when something differs or is missing, 2 on error.
- `o2 apply` and `o2 diff` ask OpenObserve to check new or changed Alert and SLO
  queries (SQL and PromQL, time-slice PromQL included) with parse-only endpoints
  before any write; no search runs. An empty or whitespace-only query
  (time-slice queries in any language included) is refused, even with
  `--skip-query-validation`; a query a raw file leaves out is not. A query the
  server calls invalid refuses that document with
  `spec.queryCondition.sql: <server message>` (apply writes nothing for it and
  exits 1; diff exits 2). An unreachable server, a 5xx, 401, 403 or 404, or SQL
  over the document's own stream before it has a schema only warns. Fix the
  query rather than passing `--skip-query-validation`, which turns the checks
  off. SQL naming another stream the target organization lacks is refused, so
  an `o2 export --kind alert | o2 apply -f - --crd --org other` copy needs those
  streams in `other` first; `--skip-query-validation` is the way to copy without
  them. When the first check of a document times out or cannot connect, the
  rest of the run is not checked, with a warning per document.
- Composite expressions use brace-wrapped alert IDs and `&&`, `||`, `!`:
  `{3Nd...} && !{3Ne...}`, with 2 to 10 distinct children.
- `o2 stream delete` deletes the stream's data and needs `--yes`; never pass it
  without the user asking for that stream to be deleted.
- Synthetic credentials go in files or stdin, never in flags. `o2 synthetic get`
  shows them (auth, cookies, variables, config headers, target URL passwords
  and credential query values) as `REDACTED_BY_O2_EXPORT`, and `o2 synthetic list` withholds the
  same target URL parts in every format; an update keeps the server's value for
  a placeholder, or fails naming the field when the server does not return it.
- Status pages and their custom domains are read-only in the CLI: `o2 status-page
  list`, `get`, `domain list`, `domain verify` (a DNS re-check) and `o2 export`.
  They are written through the o2-k8s-operator's `StatusPage` and
  `StatusPageDomain` resources; `o2 apply` and `o2 diff` skip those documents
  with one warning each, write nothing for them, and do the rest of the files. The server never returns a page password: `get`
  shows only whether one is set, and an export keeps `visibility: password` and
  names a Secret `<page>-<ID hash>-password`, labelled
  `openobserve.ai/status-page-password=true`, to create for the operator. Status
  pages need synthetics on and OpenObserve v1.1.0 or later; custom domains need
  Enterprise or Cloud with `ZO_STATUS_PAGE_DOMAIN_TLS`.
- Deleting an SLO deletes the SLO alerts that watch it; an alert a composite or
  an SLO uses cannot be deleted first.
- An alert on a stream with no data fails: `Stream <name> not found`. Ingest
  first.
- A destination URL must resolve from the server (`Destination URL blocked by
  SSRF guard`). `*.example.com` placeholders fail.
- Email destinations need SMTP on the server.
- OpenObserve allows one real-time pipeline per source stream.
- `o2 delete template` and `o2 delete dashboard` exit 0 for a name or ID that
  does not exist (the dashboard one prints a warning); the other deletes exit 1.
  Check with `get` first when it matters.
- `<command> requires OpenObserve Enterprise` means the server is open source
  and refused an Enterprise-only feature. Do not retry.
- Anomaly alerts, downtimes, regex patterns, on-call and incident integrations
  are Enterprise and Cloud only. `... is switched off on this OpenObserve
  server (SETTING)` names the server setting that turns the feature off.
- A downtime target with no folders and no IDs mutes every alert of its module
  in the organization; name the folders or alerts it covers.
- Incident integration tokens are credentials: `create` and `rotate` withhold
  them unless `--show-token` or `--token-file` (mode 0600) is given, and
  `rotate` refuses to run without one. `incident-integration list` and `get`
  make the server create its built-in `default` integration when the
  organization has none; `senders <id>` reads one without that side effect.
- `--read-only` (or `OPENOBSERVE_READ_ONLY=true`) sends only GET and HEAD
  requests; anything else fails before it is sent, including POST-based reads
  such as `o2 function test`.
- User, service account, role, group and ingestion token changes need `--yes`;
  without it nothing is sent. Never pass `--yes` unless the user asked for
  that change. Passwords come only from `--password-file` or
  `--password-stdin`; tokens are shown only with `--show-token` or
  `--token-file`, and list output never carries one.
- `o2 user create` takes only a `--role` that `o2 user roles` lists (open
  source and Enterprise without OpenFGA offer only `admin`); the CLI refuses
  any other, because OpenObserve would make the user an Admin.
- Roles and groups need Enterprise or Cloud with OpenFGA; without it they fail
  with `... switched off ... (O2_OPENFGA_ENABLED is not true)`. Role and group
  names hold only letters, digits and underscores.
- Ingestion tokens cannot be deleted: `o2 ingestion-token disable` revokes one,
  and its name can never be reused.
- `o2 service-account rotate-token` and `delete` refuse the account the CLI
  signs in with unless `--self` is given; rotating it cuts the CLI off.

Error strings, with causes and fixes: [errors](references/errors.md).

## Working in a script or CI job

```bash
set -euo pipefail
o2 status -o json | jq -e '.authenticated' >/dev/null
o2 create template -f templates/slack.json
o2 create destination -f destinations/slack.json
o2 create alert -f alerts/errors.json --folder platform
id=$(o2 list alert --folder platform -o json | jq -r '.[] | select(.name=="errors") | .alert_id')
o2 alert disable "$id"
```

Use a service account with the narrowest role that works; its token goes in
`OPENOBSERVE_PASSWORD`.

## Organization and platform admin

- Every write of `organization rename`, `org-settings`, `password-policy`,
  `alert calibration`, `cipher-key`, `fleet`, `oncall routing` and `ratelimit`
  needs `--yes`; pass it only when the user asked for that change.
- `o2 password-policy` is one policy for the whole instance on `_meta`, managed
  by root or an admin of `_meta` (anyone else gets 401 or 403). A stricter
  policy flags every native user but root for a password reset.
- `o2 org-settings set` sends only the keys given. `o2 password-policy set`
  and `o2 fleet settings set` lay the file over the current values.
- Cipher key material goes in a file or stdin (`--key-file`, `--key-stdin`);
  list and get show `[redacted]`. Fleet enrollment tokens are shown only at
  create, with `--show-token` or `--token-file`.
- Collector YAML credentials the classifiers recognise show as
  `REDACTED_BY_O2_EXPORT` in `fleet config get` and exports; `--show-secrets`
  prints them. A custom component's credential under an unrecognised name is
  shown as it is: review exported YAML before sharing it. `o2 apply`
  keeps the server's value for a placeholder, but `fleet config create` and
  `publish` refuse a file that still holds one.
- `o2 export --kind org-settings` (and the other org kinds) writes
  `managementPolicy: Observe`; apply then only compares. Change it to `Enforce`
  to write and apply with `--yes`, or to `DryRun` to only preview. Any other
  spelling of the value or the key stops the run before a request.
- `managementPolicy: DryRun`, on any CRD kind `o2 apply` applies, makes it print
  that document's plan, marked `managementPolicy DryRun, nothing written`, and
  write nothing for it; the operator records a best-effort plan in
  `status.plannedChanges` (DryRun guarantees only that nothing is written). A DryRun IncidentIntegration is not read at all
  (the list creates the `default` integration); StatusPage and StatusPageDomain
  stay skipped. A value a kind does not take (anything but `Enforce` and
  `DryRun`, plus `Observe` on the org singletons), a null or empty value, or a
  near-miss key (`management policy`, `managmentPolicy`, one outside `spec`)
  stops the run before a request; leave the key out for `Enforce`. A plain `o2 export` leaves out identity,
  org-wide, fleet, incident-integration and status-page-domain kinds; name them with `--kind`, and
  note that listing incident integrations creates the `default` one.
- `o2 fleet create` and `update` take the configuration as `--config-id`; the
  global `--config` is always the CLI's config file.
- `fleet list` makes the server create the built-in `default` fleet, and
  `alert calibration get` creates the config with defaults, on first use.

