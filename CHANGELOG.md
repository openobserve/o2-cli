# Changelog

All notable changes to this project will be documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Fixed

- YAML diagnostics locate invalid explicit tags using the original decoder, distinguish type errors from duplicate keys,
  and identify out-of-range whole numbers without printing their values.
- Destination create/update recognise YAML-escaped headersFrom keys; delete retains first-document behaviour.
- Unsigned error replies are checked for completeness, and the alert credential-guard and Enterprise DNS record tests cover the deferred cases.

## [2.5.0] - 2026-12-27

### Added

- `o2 alert list` and `o2 alert get` add `STATE` (`firing`, `ok`, `error`, `disabled` or `silenced`, mapped from the
  last evaluation as the operator's status read-back does) and `LAST_TRIGGERED` (RFC 3339 UTC), from one more list of
  the organization's alerts per command, never one call per alert. `o2 stream list` and `o2 stream get` add
  `COMPRESSED_MB` and `LAST_DATA` (the newest persisted record's time); `o2 slo list` and `o2 slo get` add `ATTAINMENT`
  and `BUDGET_LEFT` from the SLO's current measurement. The new columns follow the existing ones; `-` means not
  evaluated or measured yet, or a server that does not report the field, never an error. `-o json` and `-o yaml` keep
  every existing field and add `state`, `last_triggered`, `last_data` (and `stats` on `stream get`), and
  `live_status` (`attainment`, `error_budget_remaining`) on SLOs, left out when unknown. Raw SLO files drop
  `live_status`, so `o2 slo get -o json` output can be fed to `slo create`, `slo update`, `apply` and `diff` as before.
- `o2 apply` and `o2 diff` check Alert (`queryCondition.sql`, `promql`) and SLO (dual-query SQL, count and time-slice
  PromQL) queries of CRD and raw files with OpenObserve's parse-only `result_schema` and `parse_tree` endpoints before
  any write, as the operator's admission webhook does; no search runs. A document `o2 diff` reports as unchanged, and
  a query the server holds unchanged, is not checked again, and one document's checks share 4 seconds. An empty or
  whitespace-only query, a time-slice query in any language included, is refused before any check or write, also with
  `--skip-query-validation`; a query a raw file leaves out is not refused. When the server says a query is invalid,
  `apply` refuses that document with the message under its field path (`spec.queryCondition.sql: ...`) and writes
  nothing for it, and `diff` exits 2. A timeout, a connection error, a 5xx, 401, 403 or 404, and SQL over the
  document's own stream before it has a schema only warn; when the first check of a document gets no answer (a timeout
  or a connection failure), the remaining documents of the run are not checked, each with a warning. SQL naming
  another stream the target organization lacks is refused, so copying alerts into another organization with `--org`
  needs those streams there first, or `--skip-query-validation`, which turns the checks off. DryRun documents are
  checked too; read-only mode skips the checks.

### Changed

- Builds against o2-k8s-operator v2.5.0 (replace until the release).

## [2.4.0] - 2026-12-25

### Added

- `o2 apply` honours `spec.managementPolicy: DryRun` on every CRD kind it applies: it prints that document's plan, as
  `--dry-run` does, marked `managementPolicy DryRun, nothing written`, and writes nothing for it, while the other
  documents are applied. A DryRun org-wide document needs no `--yes`, and a DryRun Destination never counts as a
  second writer of a destination with headersFrom. A DryRun IncidentIntegration is reported as not compared and never
  read, since the integration list it is matched through creates the organization's default integration. StatusPage
  and StatusPageDomain documents are still skipped, whatever their policy. `managementPolicy` is never compared or
  sent. A value the kind does not take (anything but `Enforce` and `DryRun`, plus `Observe` on the four organization
  singletons), a null, empty or non-string value, a key that is `managementPolicy` up to letter case, separators,
  spaces or one typo (`managementpolicy`, `management_policy`, `management policy`, `managmentPolicy`, or under `Spec`),
  or a `managementPolicy` outside `spec` stops the run before any request; leave the key out for `Enforce`. The plan
  `o2 apply` prints is the same one `o2 diff` shows; the operator's `status.plannedChanges` is a best-effort prediction,
  and DryRun's guarantee is that nothing is written. `o2 diff` and `o2 export` are unchanged.

### Changed

- The field comparison and redaction behind `o2 diff` and `o2 apply` moved to the operator's `pkg/plan` package, so
  the operator's DryRun `status.plannedChanges` and the CLI show the same differences; the output is unchanged.
- Builds against o2-k8s-operator v2.4.0 (replace until the release).

## [2.3.0] - 2026-12-24

### Added

- `o2 apply` and `o2 diff` resolve a Destination's `spec.headersFrom` from Kubernetes Secret documents in the same
  files, in the Destination's namespace and labelled `openobserve.ai/destination-headers=true`, as the operator does.
  A missing Secret, key or label, a value the operator would refuse (shorter than 8 bytes, not UTF-8, a control
  character, over 8 KiB, or `REDACTED_BY_O2_EXPORT`), headersFrom without `type: http`, a name repeated within
  `headersFrom` or in both `headers` and `headersFrom` in any letter case, or a Destination with headersFrom that
  cannot be read or spells headersFrom, its fields or its `metadata.namespace` any other way (`HeadersFrom`,
  `headers_from`, `nameSpace`), or has headersFrom anywhere but directly under `spec`, stops the run before any
  request; two Destination documents with headersFrom writing one server destination (by `spec.name` and resolved
  organization) stop it before any write; the server's value is never used in its place. The Secret must be in
  exactly the Destination's namespace. `o2 diff` compares the resolved headers byte for byte without showing them,
  and a Destination's date-shaped strings, such as a Secret key, keep their text. `o2 export` is unchanged.
- Each `data` and `stringData` value of a Secret document in `-f` files, for Synthetics, OncallTeam `emailFrom` and
  `headersFrom` alike, is used exactly as written and must be a YAML string. An unquoted `0123`, `1e3`, `true`, a
  date such as `2026-12-24`, or an empty value is refused before any request, naming the Secret and key; before, a
  date was turned into a timestamp and a number was refused with a message that did not name the key. A Secret's
  name, namespace and labels must be strings, its keys stored by Kubernetes as written (an unquoted `0123`, `1e3`,
  `on`, `yes` or `~` key is refused with a message to quote it; a date-shaped key is kept), its fields spelled
  exactly, and YAML merge keys are refused. A date-shaped Secret key named by a Destination, Synthetic or OncallTeam
  reference keeps its text, as Kubernetes reads it.
- `o2 destination create` and `update` refuse a file with `headersFrom` in any spelling, CRD YAML, short form or raw
  API JSON, before any request, and say to convert it to a Destination CRD with its Secret documents and run
  `o2 apply -f hook.yaml --crd`. A file whose text mentions `headersFrom` in any spelling and has a document that
  does not parse is refused too, since what follows it was not checked; a file that never mentions it is read as on
  main. Raw API JSON is checked as JSON. Header names, metadata keys, labels and annotations that merely look like `headersFrom` are kept
  as on main. `o2 apply` and `o2 diff` refuse a raw API body with `headersFrom`, also one with a destination's fields that they would
  read as another kind. Other files, and
  `o2 delete destination -f hook.yaml`, behave as before.

### Changed

- Requires `github.com/openobserve/o2-k8s-operator/v2` v2.3.0.
- Date-shaped values in Synthetic and OncallTeam manifests (for example a Secret key `2026-12-24`) now keep their
  text, as Kubernetes stores them, instead of being read as timestamps.

## [2.2.0] - 2026-12-24

### Changed

- Requires `github.com/openobserve/o2-k8s-operator/v2` v2.2.0.
- The local Enterprise e2e hook fails when a custom domain claim is refused by edition, or with any HTTP 400 or 403
  other than a reply whose whole `message` is the server's "custom domains are not enabled on this installation"; only
  that answer skips the claim checks.

### Fixed

- `o2 diff` exits 2 and prints the error when a reply was refused or cut short, instead of the silent exit 1 that
  means "differences found".
- Every write's reply is read whole, up to `O2_MAX_RESPONSE_BYTES`, and checked against its `Content-Length`, also
  past 16 MiB and for a profile without credentials, so a 2xx reply cut short or too large fails the command and says
  the write may have been applied. An error reply is read to its end within the same limit before its credentials are
  removed, so one cut short or over the limit fails the request instead of being passed on, or retried, as a whole one;
  the sanitised reply that replaces it is not held to that limit again.
- `o2 diff` and `o2 apply` report a folder lookup that failed or was cut short, instead of comparing an SLO as missing
  or an object's folder as changed. A folder ID whose lookup failed on the server (not a 4xx answer) is no longer
  looked up as a folder name in its place, so an SLO is never written to another folder of that name.
- `o2 destination update --crd` of a file that holds `REDACTED_BY_O2_EXPORT` no longer refuses an unchanged
  `skipTlsVerify: true` as a weakened TLS setting.
- A request not sent because an earlier reply of the command was refused or cut short keeps "was not sent" in the
  error.
- `o2 status-page domain list` and `domain verify` show a DNS record whose type, name or value the server left empty
  as incomplete, with the command to read it again later, instead of a record to publish; a field of only spaces
  counts as empty. `verify` keeps the claim's state and failure reason in that warning and names the claim's page in
  the command, or says why it could not find the page.
- The 2.1.0 entry on files with two documents of one kind and `metadata.name` named more commands than check them;
  it now names only those.

## [2.1.1] - 2026-12-23

### Security

- Credentials no longer reach errors or output. A YAML error names the file and the document, and the line or the
  field where it is certain, never a value from the file. `o2 configure get endpoint` hides a user, password or token
  query in the endpoint, as `configure list` does. A server reply that repeats the password, token or cookie the
  request was signed with is refused, never printed, exported or diffed. The command then sends nothing more and
  ends with an error naming the request, and so does a signed write whose 2xx reply is cut short. For a 2xx reply to
  anything but a read, the error says the request may have been applied, so check before sending it again (HTTP
  202: accepted for later processing). An organization list the server refuses with HTTP 401, 403 or 404 still
  falls back to the organization name as given; any other failure to read it stops the command, or in `apply` and
  `diff` the documents of that organization.

### Changed

- Manifests are read the way kubectl reads them: an alias may refer only to an anchor in its own document, and a
  `Secret` document may not use anchors or aliases. The size an alias expands to counts against the 64 MiB per-file
  and 256 MiB per-command limits, and every document, empty and skipped ones included, counts against the document
  limit.
- Documents of kinds o2 does not manage are named in at most 3 warnings for other API groups and 10 for
  `openobserve.ai`, followed by a total, and `apiVersion` and `kind` in those warnings are quoted. `StatusPage` and
  `StatusPageDomain` documents still get one warning each, as in 2.1.0.

### Fixed

- The release workflow failed at its last step, the Homebrew cask, as soon as `HOMEBREW_TAP_TOKEN` was set: the
  cask's repository token used a template function GoReleaser does not offer there. Releases now open the tap pull
  request themselves.

## [2.1.0] - 2026-12-22

### Added

- **Status pages, read-only.** `o2 status-page list` and `get` (every output format, `-o crd` included) show status
  pages and their components with the names of their checks, and `o2 export` writes them as `StatusPage` CRDs. Status
  pages are written through the o2-k8s-operator only: the CLI has no `status-page create`, `update` or `delete`, and
  `o2 apply` and `o2 diff` skip every `StatusPage` or `StatusPageDomain` document, and every raw status page or custom
  domain body, with one warning per document ("<file>: skipped StatusPage <name>: status pages are managed by the
  o2-k8s-operator; the o2 CLI reads them only"), write nothing for it, and apply or compare the rest, so a default
  `o2 export` directory still applies. The server never returns a page password, so `get` and `list` show only
  whether one is set. A password page is exported with `visibility: password`, never public, and
  `passwordSecretRef: {name: <page>-<hash of its ID>-password}`, with a warning to create that Secret with the label
  `openobserve.ai/status-page-password=true` before the operator applies the page; the hash keeps one page's Secret
  from unlocking another in a later export. A page whose list entry and read disagree on its visibility or password,
  or whose read's component count disagrees with its components, fails `get` and the export. A page given by name
  that a read shows renamed is refused. Pages whose names map to one metadata.name get a hash of their ID in it, and
  pages that share a name are exported with a warning. A published page's public URL never shows the endpoint's user,
  password or query, and is not shown when the server's slug is not one path segment. Status pages need OpenObserve
  v1.1.0 or later with synthetics on. Every refused status page or domain request is reported by its HTTP status and a
  fixed message, never with the server's reply.
- **Status page custom domains (Enterprise and Cloud), read-only.** `o2 status-page domain list` shows a page's claims
  with the TXT or CNAME record each needs, and `domain verify` asks the server to check a claim's DNS record now, which
  keeps an unverified claim for 7 more days and changes nothing else; a refused verify is reported as a missing claim
  only when the request was refused and no page lists the claim. `o2 export --kind status-page-domain` writes claims as
  `StatusPageDomain` (never by default, since applying a claim to another server starts a second claim), naming the
  page by `statusPageRef` when the page is exported with it and no other page has its name, else by ID. A claim that a
  page's claim list returns for another page is refused, and a domain ID must be one path segment of letters, digits,
  `_` and `-`.

### Changed

- `make e2e-remote` deletes only what the run recorded. Every object it creates goes into a run-local ledger with its
  server ID once the create succeeded; teardown deletes those by ID after a listing shows the ID still carries the
  recorded name, and never selects anything by prefix or from a listing, which now only reports leftovers. A missing
  ledger deletes nothing, and a listing that is empty, unreadable or more than one JSON document counts as failed. On a
  shared server it only lists status pages, and it keeps credentials out of process arguments and scratch files: the
  synthetic fixture's password reaches the CLI through a pipe, the RUM token is checked in a pipe, and an incident
  integration token file is read into memory and removed as soon as it is written.

- `o2 apply`, `o2 diff`, and the `create` and `update` commands that read CRD files for composite alerts, SLOs,
  synthetics, anomaly alerts, downtimes, on-call teams and regex patterns refuse files that hold two documents of one
  kind with the same `metadata.name` and namespace, which Kubernetes holds as one object, since a reference to them
  could mean either. The other `--crd` commands, such as `folder create` and `saved-view create`, do not check.
- The support matrix lists pipeline destinations as managed by `o2 destination` (Enterprise or Cloud only), as they
  have been since v2.0.0, and status pages and their domains as read-only (list, get, export) in the CLI.
- An error reply to any request, reads and bodyless deletes included, has the request's `Authorization` header, its
  token and the account password removed before the CLI reads it, and `o2 status` and `o2 configure` show an endpoint
  without its user, password or query.
- `o2 apply` checks that a synthetic check read by the ID a listing gave is that check (ID, name and folder) before it
  writes to it.
- `incident-integration create --id-file` writes the new integration's ID to a new 0600 file as soon as the create is
  confirmed, so a later failed step (such as `--disabled`) still leaves the caller the ID to clean up. An `--id-file`
  that names the `--token-file`'s file is refused before the create.
- Builds against the unreleased o2-k8s-operator `pkg/openobserve` status page client through a local `replace` in
  `go.mod`, until the operator is released.

## [2.0.3] - 2026-12-21

### Fixed

- **The macOS binaries launch.** v2.0.2's macOS binaries were signed and notarized, but macOS killed them at launch:
  the signing certificate chain lacked Apple's root certificate, so the signature's designated requirement could not
  be satisfied. v2.0.3 is signed with the full chain, and each release now downloads its published macOS binaries and
  launches them on a macOS runner. v2.0.2 is marked as a pre-release; use v2.0.3 on macOS.

## [2.0.2] - 2026-12-21

### Changed

- **The macOS binaries are signed and notarized.** The darwin archives are signed with the Developer ID Application
  certificate of OpenObserve Inc. and notarized by Apple, so macOS runs `o2` without a Gatekeeper warning however it
  was installed (Homebrew, `install.sh` or a downloaded archive). The Homebrew cask no longer needs its step that
  cleared macOS's quarantine flag.
- **Homebrew works on Linux as well as macOS** (`brew install --cask openobserve/tap/o2`), and the docs say that a
  v1.x Homebrew install (a formula) must be removed with `brew uninstall o2` first.

## [2.0.1] - 2026-12-21

### Changed

- Requires `github.com/openobserve/o2-k8s-operator/v2` v2.0.1, which brings two fixes to the client the CLI uses: raw
  dashboard and pipeline updates keep integers above 2^53 exact, and a request stops when its context is cancelled.

### Fixed

- `o2 diff` and `o2 apply` compare a null that a raw file or a dashboard sets
  with the whole stored value, so setting a populated field to null is a change
  instead of being skipped.
- `create` and `update` without `--crd` refuse a Kubernetes CRD written as JSON
  before anything is sent, as they already did for YAML.
- The `--token-file` and `--secret-yaml` checks open the path exactly as the
  write will, so a path such as `absent/../token` is refused before a token is
  minted or rotated instead of failing after.
- `o2 pipeline delete`, `o2 delete pipeline` and `o2 pipeline update --crd` use
  a pipeline's `id` when the server lists no `pipeline_id`, as pause, resume
  and raw updates did; a pipeline listed with neither is refused before any
  write.
- `o2 alert get` shows the trigger frequency and period (`-o wide`, `json`,
  `yaml`) instead of 0, the same as `o2 alert list`.
- `o2 rum-token get -o json|yaml` fails when the user has no RUM token, as the
  table output already did.
- `-o json` and `-o yaml` print integers above 2^53, such as document counts,
  exactly instead of rounding them.
- `o2 alert import-prometheus` and `generate-k8s` refuse a rule file whose
  `for:` is not a Prometheus duration (such as `5minutes` or `1m1h`) and name
  the rule, instead of reading part of it or none of it.
- A profile name with a dot, such as `dev.us`, is saved under its full name
  and listed by `o2 configure list`. Profiles that earlier versions saved as
  nested levels are still read, and are rewritten under their full names on
  the next save.
- Each run reads only the selected config file, so a missing `--config` file
  no longer reuses the profiles of a file read earlier in the same process.
- The README, the command reference and the agent skill no longer promise an
  `o2 <verb> <resource>` form for resources that have only
  `o2 <resource> <verb>`, such as `stream` and `synthetic`.

### Security

- `o2 apply` accepts only `Enforce`, `Observe` or no `managementPolicy` on
  org-settings, alert-calibration-config, oncall-routing-config and
  fleet-settings, and refuses any other value before a request. Previously a
  different spelling such as `observe` was treated as `Enforce`.
- `--token-file` and `--secret-yaml` are refused before a token is minted or
  rotated when they reach the same file through a different spelling, a
  symlink, a hard link or letter case; previously the token could replace the
  Secret manifest.

## [2.0.0] - 2026-12-21

The `o2` CLI is open source under the Apache License 2.0, works with the
open-source edition of OpenObserve as well as Enterprise and Cloud, and its
source now lives in this repository.

### Enterprise kinds

- **`o2 anomaly-alert`** (alias `anomaly`): list, get, create, update (keeps
  the ID), delete, enable and disable, from raw API JSON or an AnomalyAlert
  CRD; `--folder` takes a folder name or ID.
- **`o2 downtime`**: list, get, create, update, delete, cancel and
  `move --to-folder`. A target without folders or IDs mutes alerts across the
  organization, and the help says so.
- **`o2 regex-pattern`**: list, get, create, update and delete, plus
  `associations`, `associate` and `dissociate` for the stream fields a pattern
  applies to.
- **`o2 oncall`**: `team` (list, get, create, update, delete), `member` (list,
  add, remove), `schedule`, `policy` and `channel` (get and set), and
  `ownership` (list, create, update, delete).
- **`o2 incident-integration`**: create, update, enable, disable, delete,
  `rotate` and `senders` by ID; `list` and `get` read the list, which makes the
  server create the organization's built-in `default` integration, and say so
  on stderr. Tokens are printed only with `--show-token`, or written with mode
  0600 by `--token-file` (never over an existing file without `--force`).
- `o2 export`, `o2 apply --crd` and `o2 diff --crd` handle RegexPattern,
  StreamPatternAssociation, OncallTeam, OncallOwnershipRule,
  IncidentIntegration, AnomalyAlert and Downtime. Associations name an exported
  pattern by `patternRef` and rules an exported team by `teamRef`; Downtime
  `alertRefs` and `folderNames`, and on-call `emailFrom` Secrets in the files,
  are resolved. Incident integrations are exported only with
  `--kind incident-integration`, never with their token. Every get takes
  `-o crd`.
- On a server without the feature, each command fails with one line naming the
  edition (`... requires OpenObserve Enterprise`) or the server setting that
  switches it off, and changes nothing; a full export skips the kind.

### Identity and access commands

- **`o2 user`**: list, get, create, update, delete, `add-to-org` and `roles`
  (the built-in roles the server offers). Passwords are read only from
  `--password-file` or `--password-stdin`; `--password` is refused. A `--role`
  the server does not list is refused before anything is sent, since
  OpenObserve would make the user an Admin; `--custom-role` needs Enterprise or
  Cloud.
- **`o2 service-account`**: list, get, create, update, delete and
  `rotate-token`. The token goes only to `--show-token` or `--token-file`, or
  into a Kubernetes Secret manifest with `--secret-yaml` (keys `username` and
  `token`, as an OpenObserveConfig reads them). `rotate-token` and `delete`
  refuse the account the CLI signs in with unless `--self` is given.
- **`o2 role`** (list, get, create, update, delete, `permissions`, `users`) and
  **`o2 group`** (list, get, create, update, delete), on Enterprise and Cloud
  with OpenFGA, and **`o2 resources list`** (Enterprise). Names outside
  letters, digits and underscores are refused locally; updates read the current
  state and send only the difference.
- **`o2 ingestion-token`**: list (values masked to their last four
  characters), get (`--show-token`, `--token-file`), create, enable and disable.
  OpenObserve has no delete; disable revokes a token and its name can never be
  reused.
- Every change needs `--yes`; without it nothing is sent. List output never
  carries a token.
- `o2 export --kind ingestion-token,service-account,role,group`, `o2 apply --crd`
  and `o2 diff --crd` handle IngestionToken, OpenObserveServiceAccount,
  OpenObserveRole and OpenObserveGroup. They are exported only when named,
  never with a token, and apply creates or changes them only with `--yes`.
  Group `roleRefs` resolve from OpenObserveRole documents in the files; apply
  refuses the CLI's own service account. Every get takes `-o crd`.

### Organization and platform commands

- **`o2 organization rename <new-name>`** changes the organization's display
  name; the identifier stays.
- **`o2 org-settings`** get and set (`--set KEY=VALUE` or `-f`); set sends only
  the keys given, so every other setting is kept.
- **`o2 password-policy`** get and set (Enterprise). The policy is one per
  instance: the commands always use `_meta`, set warns that the change is
  instance-wide, lays the file over the current policy, and shows the policy
  read back with the number of users flagged for a reset.
- **`o2 alert calibration`** get and set (Enterprise); fields not given keep
  their values.
- **`o2 cipher-key`** list, get, create, update and delete (Enterprise). Key
  material comes only from `--key-file`, `--key-stdin` or a `--definition`
  file; list and get show every secret field as `[redacted]`, and a refused
  write shows the server's reply only as an allowlisted summary.
- **`o2 fleet`** (Enterprise): fleets (list, get, create, update, delete),
  `config` (list, get, create, validate, publish, versions, delete), `token`
  (list, create, revoke; the value only through `--show-token` or
  `--token-file`, and never in a list) and `settings` (get, set). Credentials
  in collector YAML (keys naming a password, token, secret, API key or
  credential, Datadog `api.key`, inline TLS keys, and Authorization or
  `-key`/`-token` headers) are shown and
  exported as `REDACTED_BY_O2_EXPORT` with a comment, unless
  `fleet config get --show-secrets`; `${env:...}` and `${file:...}` references
  stay. `o2 apply` and `o2 diff` fill placeholders in from the server's current
  version and compare YAML by content; `fleet config create` and `publish`
  refuse YAML that still holds one.
- **`o2 oncall routing`** get and set (`--team`, `--team-id` or `--clear`).
- **`o2 ratelimit`** modules, list, roles and update (Enterprise), on the
  organization's rules, a role's (`--role`) or the instance defaults
  (`--global`).
- Every write of these commands needs `--yes`. `o2 export`, `o2 apply --crd`
  and `o2 diff --crd` handle OrgSettings, AlertCalibrationConfig,
  OncallRoutingConfig, FleetSettings, FleetConfig and Fleet, exported only when
  `--kind` names them and applied only with `--yes`. Exported singletons have
  `managementPolicy: Observe`, under which apply only compares; switch to
  `Enforce` to write. Enrollment tokens, the password policy, cipher keys,
  organizations and rate limit rules are never exported.

### Extension points

- **`--read-only`** (or `OPENOBSERVE_READ_ONLY=true`) sends only GET and HEAD
  requests; any other request fails before it is sent, naming the method and
  path. POST-based reads such as `o2 function test` fail too.
- `o2 apply` creates or updates a kind that changes the whole organization only
  with `--yes`.
- For contributors: commands and CRD kinds register themselves
  (`registerCommand`, `registerCRDKind` with an apply order, whether a plain
  export includes the kind, and whether it is org-wide), and helpers confirm
  with `--yes`, emit tokens and read secrets from files or stdin. The e2e
  harness sources hook scripts from `test/e2e/cli.d`, `enterprise.d` and
  `remote.d`; `make e2e` also runs the Enterprise kinds against
  OpenObserve Enterprise in Docker.

### Fixed

- A raw API file holding the JSON `null` is refused as not a JSON object;
  `o2 alert create -f FILE --folder F` used to crash on it.
- `test/e2e/remote.sh` deletes nothing when it stops before its preflight has
  passed; before, a run that found objects with its prefix already on the
  server, and aborted to leave them alone, deleted them in its teardown. The
  preflight also aborts when `/config` or a listing fails (other than a 404, or
  a 403 saying the API is not supported or blocked), and teardown deletes only
  kinds the preflight listed; before, a failed listing was reported and the run
  went on, so teardown could delete an object of the prefix it had not seen.
- **`o2 fleet create` and `update` name the configuration with `--config-id`.**
  Their `--config` hid the global `--config` (the CLI's config file), so
  `o2 --config stage.yaml fleet create edge` used the default connection and
  tried to roll the fleet to a configuration named `stage.yaml`. `fleet create`
  now refuses `--config-version` without `--config-id`, as `update` does.
- **`o2 apply` creates same-name alerts and SLOs of different folders.** When
  the files hold an alert or SLO name more than once for one organization,
  each document matches only the object in its own folder; before, the second
  moved the first one's alert, and the second SLO moved the first or, from raw
  JSON, was reported unchanged. The organization is the one each document
  goes to, so `--org` counts: two alerts whose files name different
  organizations repeat a name under `--org stage`.
- **`o2 apply` of a raw dashboard uses its `folder_id`.** A dashboard without
  `dashboardId` is looked up by title in that folder and created there; before,
  it was looked up in `default`, so a same-titled dashboard there was
  overwritten, and created in `default`.
- **`o2 apply` and `o2 diff` of a raw pipeline whose name has capitals** find it
  unchanged; the server stores the name in lower case, which was reported, and
  written, as a change on every run.
- **`o2 alert list` includes alerts visible only through a folder** and fails
  when a folder cannot be listed. The organization-wide list is merged with
  every alert folder's, as `o2 export` and `o2 alert get` do; before, a
  successful organization-wide list hid folder-granted alerts, and after a
  refused one a folder that failed to list was silently left out.
- **`o2 pipeline pause` and `resume` refuse an empty name or ID**; before,
  `o2 pipeline pause ""` paused the first pipeline that had no alternate ID.
- **`o2 alert generate-k8s` gives every generated alert its own
  `metadata.name`.** Rules whose names map to the same resource name
  (`Disk_Full` and `disk_full`) get `-2`, `-3`, ... suffixes; before, applying
  the output kept only the last of them.
- **`o2 ratelimit update` refuses a missing threshold.** A null or blank
  threshold, or a module with no operations, fails before any request; before,
  a blank YAML value was sent as `0`, which means no limit.
- **`o2 export` includes alerts and composite alerts visible only through a
  folder.** The organization-wide list is merged with every folder's, and a
  folder that cannot be listed fails the export instead of leaving its alerts
  out.
- **References follow collision suffixes.** When two names map to the same
  `metadata.name` (`ops_a` and `ops-a`), `teamRef`, `patternRef` and
  `fleetConfigRef` name the document of the object they mean; a suffixed or
  cut name never ends in a hyphen, and stays within 63 characters.
- **Token delivery is checked before a credential is minted or rotated.**
  `--token-file` and `--secret-yaml` paths in a missing or read-only directory,
  or naming a directory or other non-regular file, are refused before any
  request.
- **`o2 export --dir DIR` makes an existing file mode 0600** when it overwrites it.
- **`o2 diff` and `o2 apply` see a changed JSON type**: two values present on
  both sides differ when their types do (`0` and `false`); a field one side
  leaves out still equals a zero value.
- **`o2 folder get --by-id -o crd`** matches only the ID, and `-o json` and
  `-o yaml` show the folder's `type`.
- **Prometheus `for:` keeps milliseconds** (`500ms`, `1s500ms`), from files and
  from the Prometheus rules API.
- **`o2 export --kind KINDS` naming exactly the default kinds** fails on a kind the
  server lacks, like any other `--kind`; only a plain export skips it. The
  help says which kinds a plain export leaves out and that listing incident
  integrations creates the default one.
- Errors print once, on stderr, without the usage text; informational messages
  go to stderr, so `-o json|yaml` output can be piped.
- Read, update and delete commands never create folders; folders are found by
  ID, then name.
- `o2 alert update` and `o2 dashboard update` update in place and keep the ID,
  moving the resource when the file names another folder; they never delete or
  re-create a resource in another organization.
- Folder updates keep the field you did not pass; `org get --summary` and
  `org create` print real values; pipeline names match case-insensitively.
- `--crd` files, `o2 update` and `o2 delete <resource> -f` read CRD YAML by its camelCase
  field names. Fields such as a pipeline's `sourceType` and `queryCondition`, a
  function's `transType` and a destination's `skipTlsVerify` used to be
  dropped, so a scheduled pipeline was created as a real-time one.
- Redirects are not followed, so a 3xx answer cannot forward credentials to
  another host.

### Security

- **`o2 synthetic list` and `o2 synthetic get -o table` withhold a target
  URL's credentials.** The target's password, lone user name and credential
  query values print as `REDACTED_BY_O2_EXPORT` in every list format and in
  the get table; before, only the get JSON and YAML bodies were redacted.
- **Updates and deletes stay in the organization and folder they name.**
  `o2 destination update --crd` and `o2 pipeline update --crd` look the
  object up only in the target organization and fail when it is not there;
  before, they deleted a same-named object in another organization and
  re-created it in the target one, restoring the original from the new file
  if that failed. `o2 delete dashboard -f FILE` and both forms of `o2 delete
  alert -f FILE` search only the file's folder (`folderName`, else `folderId`) and refuse
  a `--folder` that names another folder; before, `--folder` was ignored for a
  dashboard and the alert's folder was dropped, so a same-named object
  elsewhere was deleted. `o2 delete <resource> -f FILE` and `o2 <resource>
  delete -f FILE` use the file's `spec.org` unless `--org` is given (templates
  ignore it, as their create does), and refuse a name or ID given as well;
  before, the profile's organization was used, and a name given with `-f`
  ignored the file and its folder.
- **`o2 apply` refuses an organization-wide change it has not confirmed.** An
  organization-wide object that the check before the run found unchanged but
  that differs when it is applied is refused without `--yes`; before, it was
  written.
- **A profile's credentials stay with its endpoint.** `o2 configure set
  endpoint` with a different endpoint clears the stored password and token
  and sets `tls_verify` back to `true`, and `o2 configure` with a new endpoint
  sets `tls_verify` back to `true`. Endpoints compare their paths with case,
  so a profile for `https://host/TeamA` keeps nothing for
  `OPENOBSERVE_ENDPOINT=https://host/teama`.
- **A config file that does not parse is never overwritten.** Every command
  that reads it fails with `failed to read config file ...`; before, its
  profiles were silently ignored and `o2 configure set` replaced the file with
  the one value set. `o2 configure` saves nothing when stdin ends before every
  answer; before, it saved blank credentials over the profile.
- **References in files resolve in the referring document's namespace.** A
  Secret, Alert or other document named by a reference is taken from the
  referrer's `metadata.namespace`, else from a document without a namespace;
  one only in other namespaces is not used, and a reference without a
  namespace to a name several namespaces hold is refused. Before, the last
  document of that name in any namespace was used, so a dev Synthetic could be
  sent a prod Secret's credentials.
- `o2 diff` and `o2 apply --dry-run` hide every credential the export's
  classifiers recognise; one under a name they do not recognise is shown as it
  is. A list or object that differs as a whole (an element added or removed, a changed length, a map
  inside a list, collector YAML compared by content) is shown with every
  credential inside it replaced by `REDACTED_BY_O2_EXPORT`. Fields are
  classified by the exports' own rules, for every kind: credential key names,
  header values other than plain ones such as Content-Type, credential lists,
  URL passwords, token user names, credential query values and secret webhook
  paths; a lone `${env:...}` or `${file:...}` reference is shown, a literal next
  to one is not. A field that differs only in a credential reads `differs
  (secret, not shown)`. Synthetic targets and config auth, and fleet
  configuration YAML, are covered.
- **A refused credential-bearing write no longer prints the server's reply.**
  Writes of destinations, synthetic checks, fleet configurations, cipher keys,
  users, service accounts, ingestion tokens, incident integrations and on-call
  objects, and any write whose body has a recognised credential, report
  `server reply withheld because the request carried credentials` with only the
  HTTP status, an enumerated error code, the trace ID, a fixed OpenObserve
  message without its detail, the fixed phrases the CLI acts on (such as
  `already exists`), and the request field names the reply mentions; before, a
  reply quoting the request printed its credentials, and credentials shorter
  than four characters, or echoed JSON-escaped, URL-encoded or base64, were not
  removed. The reply is replaced as it arrives, before the client reads it, so
  the error itself never holds it. `O2_SHOW_SERVER_ERRORS=true` prints the
  reply, with the credentials removed in those forms too (a server may
  transform them in other ways). Collector YAML refused by validation is reported as a count of errors;
  `o2 fleet config validate` prints the findings with their credentials removed.
  Every message line is also cleared of URL credentials.
- **The server's credentials are never filled into another endpoint.** `o2
  apply`, `o2 destination update` and `o2 synthetic update` keep the server's
  value for `REDACTED_BY_O2_EXPORT` only while the endpoint is the server's: a
  destination URL with the same scheme, host, port and user name (and SNS topic
  and region), a synthetic with the same target, `config.port`,
  `config.username`, basic-auth user name, step URL origins and cookie domain,
  and collector YAML whose endpoint values and authenticators all keep their
  origin. Otherwise the command fails naming the placeholder fields and the
  changed endpoint, and nothing is sent; before, an edited host received the
  server's header, token or password. A destination header or metadata value the
  server does not have is now refused instead of sent empty, and a destination
  URL keeps its edited path and query while its withheld parts are filled in.
  `o2 diff` and `--dry-run` show a URL around a placeholder as changed when its
  non-secret parts differ.
- **Every document of multi-document collector YAML is redacted and compared.**
  `fleet config get`, exports and diffs read only the first document, so a
  credential in a later one was printed, and a redacted first document dropped
  the others.
- `~/.o2/config.yaml` is written with mode 0600 and `~/.o2` with 0700,
  passwords and tokens are read without echo, and `configure get` masks them.
- A password or token without a username is an error; such requests used to be
  sent without credentials.

### Changed

- **Source, releases and issues are here, at `openobserve/o2-cli`.** The Go
  module is `github.com/openobserve/o2-cli/v2`. Releases up to v1.4.0, which
  carried binaries only, stay on this repository's releases page. The
  Kubernetes operator the CLI was developed with moved to
  [`openobserve/o2-k8s-operator`](https://github.com/openobserve/o2-k8s-operator).
- **Archives are named `o2_<os>_<arch>.tar.gz`** (`.zip` on Windows) instead of
  `o2-<os>-<arch>.tar.gz`, with `checksums.txt` and build provenance.
  `install.sh` verifies the checksum before installing. The Homebrew package is
  a cask: `brew install --cask openobserve/tap/o2`. See
  [Upgrading to v2](docs/guides/upgrading.md).
- Built with Go 1.26.

### Added

- **`o2 status`** shows the endpoint, organization, server edition and version,
  and whether the credentials work.
- **The CLI reads `OPENOBSERVE_ENDPOINT`, `OPENOBSERVE_USERNAME`,
  `OPENOBSERVE_PASSWORD` and `OPENOBSERVE_ORG_ID`**, the same variables as the
  Terraform provider, plus `O2_PROFILE`, and needs no config file when they
  are set. Flags win over variables, and variables over the profile. When the
  endpoint comes from a variable and differs from the profile's, the profile's
  credentials are not sent to it, and its certificate is verified even if the
  profile sets `tls_verify: false`; `OPENOBSERVE_TLS_VERIFY=false` turns
  verification off explicitly.
- `o2 configure set`, `o2 pipeline pause|resume`, `o2 dashboard get` and
  `o2 function test` work; they used to report success without doing anything.
- `scheduled` alerts and pipelines accept `frequencyType: cron` with a cron
  expression, and destinations accept SNS (`snsTopicArn`, `awsRegion`).
- Requests refused by OpenObserve's rate limiter (HTTP 429) are retried with
  backoff, honouring `Retry-After`.
- A command reference generated from the CLI's help text (`docs/`), guides,
  raw API JSON examples for every kind next to the CRD examples, and a Claude
  skill under `skills/openobserve-cli`.
- `make e2e` runs the CLI against OpenObserve in Docker, and `make e2e-remote`
  against a shared Enterprise or Cloud organization: every object it creates
  carries a per-run prefix and is created disabled, and the run fails if
  anything else in the organization changed.
- **`o2 update` reads raw API JSON by default**, like `o2 create`, and Kubernetes
  CRD YAML with `--crd`, for alerts, templates, destinations, functions,
  pipelines and dashboards. A raw update replaces the whole object in place and
  keeps its ID; a CRD file passed without `--crd` is refused before anything is
  sent. `o2 update dashboard --folder X` also moves the dashboard.
- `o2 alert move <alert> --to-folder X` moves an alert and keeps its ID.
- `o2 alert validate-composite -f expr.json` checks a composite alert
  expression on the server without saving it, and `o2 alert references <alert>`
  lists the composite alerts that use an alert.
- `o2 rum-token get` prints the signed-in user's RUM token.
- `--max-rps` and `OPENOBSERVE_MAX_REQUESTS_PER_SECOND` bound the requests
  started per second (0 for no bound), as the Terraform provider's
  `max_requests_per_second` does.
- Clearer errors for two Enterprise and Cloud answers: a 403 "Unauthorized
  Access" for an object that may have been deleted, and Cloud's refusal of
  function test runs.
- `o2 alert import-prometheus --disabled` creates the imported alerts disabled,
  so they can be reviewed before they notify anyone.
- `--max-retries` and `OPENOBSERVE_MAX_RETRIES` set how often a request refused
  by the rate limiter is sent again, 0 (never) to 100, default 5, as the
  Terraform provider's `max_retries` does; the flag wins over the variable.
- **`o2 export`** writes existing alerts, templates, destinations, functions,
  pipelines, dashboards and folders as Kubernetes operator CRDs, to stdout or
  one file per object under `--dir`, filtered by `--kind`, `--folder` and
  `--name-prefix`; `--config-ref` and `--namespace` fill in the references.
  `o2 <kind> get NAME -o crd` does the same for one object. Redaction is
  classification-based: destination headers, secret metadata and tokens in URLs
  become `REDACTED_BY_O2_EXPORT` with a comment (a credential under a name the
  classifiers do not recognise is exported as it is, so review exports before
  sharing them), an update keeps the server's
  value while the placeholder is left, and a create refuses it.
- **`o2 apply -f FILE|DIR [--crd] [--dry-run]`** creates or updates objects in
  dependency order (templates, destinations, functions, folders, alerts,
  pipelines, dashboards), matched by name, keeping IDs and leaving objects that
  already match untouched. **`o2 diff -f ...`** compares files with the server
  field by field and exits 0 when they match, 1 when they differ and 2 on an
  error.
- `o2 folder create -f folder.yaml --crd` creates folders from `Folder` CRDs.
- **`o2 stream list|get|create|update-settings|delete`** lists streams with
  their size and retention and manages their settings (retention, partition
  keys, full-text search keys, index and bloom filter fields and the per-stream
  switches) from settings JSON or a `Stream` CRD. Only the settings a file has
  are changed, and lists are changed by adding and removing entries, as the
  operator does. `delete` also deletes the stream's data and refuses to run
  without `--yes`.
- **`o2 saved-view list|get|create|update|delete`** manages saved views of the
  logs, traces and metrics explorers, from raw API JSON or `SavedView` CRDs; an
  update keeps the view's ID and type.
- **`o2 report list|get|create|update|delete`** manages scheduled dashboard
  reports as raw API JSON (`/api/v2` reports). Saving a report needs no report
  server; running one does.
- `o2 export`, `o2 apply` and `o2 diff` handle `Stream` and `SavedView` CRDs:
  streams are applied first and saved views last, and a stream's settings that
  a file leaves out keep their value.
- **`o2 alert composite create|update|get|delete`** manages composite alerts
  from raw API JSON (expression over child alert IDs) or `CompositeAlert` CRDs,
  whose children are an `alertId` or an `alertRef` to an `Alert` document in the
  same file. `get -o crd` names the children by alert ID.
- **`o2 slo list|get|create|update|delete|enable|disable|move|groups`** manages
  service level objectives (count, time-slice and alert indicators) from raw
  API JSON or `SLO` CRDs. `get` reads the SLO from the list when the account may
  not read SLOs by ID.
- **`o2 synthetic list|get|create|update|delete|enable|disable|move|locations`**
  manages synthetic checks. Credentials come only from files or stdin: raw JSON,
  or with `--crd` the Kubernetes `Secret` documents a `Synthetic` names. `get`
  shows the credentials it recognises as `REDACTED_BY_O2_EXPORT`, and an
  update keeps the server's value for a credential that still holds the
  placeholder, or refuses when the server does not return it.
- `o2 export`, `o2 apply` and `o2 diff` handle `CompositeAlert`, `SLO` and
  `Synthetic` CRDs. Composite alerts are no longer skipped by `o2 export`; they
  are exported as `CompositeAlert`. Synthetic credentials are exported as
  placeholders. Kinds a server does not have (synthetics switched off) are
  skipped with a warning unless `--kind` names them. `Secret` documents in
  `apply`/`diff` files are only read, never applied.
- `o2 diff` prints values such as `&&` unescaped.

### Removed

- The edition check. The CLI used to refuse the open-source edition; it works
  with it now, and a feature the server does not support is reported as
  needing Enterprise.
- The `--force` flag of `o2 function delete`, which the server ignored. A refused delete now
  lists the pipelines that use the function.

[Unreleased]: https://github.com/openobserve/o2-cli/compare/v2.3.0...HEAD
[2.3.0]: https://github.com/openobserve/o2-cli/releases/tag/v2.3.0
[2.2.0]: https://github.com/openobserve/o2-cli/releases/tag/v2.2.0
[2.1.1]: https://github.com/openobserve/o2-cli/releases/tag/v2.1.1
[2.0.0]: https://github.com/openobserve/o2-cli/releases/tag/v2.0.0
