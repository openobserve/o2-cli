# Errors

Every failure is one stderr line, `❌ Error: <message>`, and exit code 1. The
message usually ends with the server's own response. When the refused request
carried credentials (destinations, synthetics, fleet configurations, cipher
keys, users, service accounts, ingestion tokens, incident integrations,
on-call, or any body with a recognised credential), the response is replaced
by `server reply withheld because the request carried credentials (HTTP <status>;
...)`, which keeps only the status, an enumerated code, the trace ID, a fixed
OpenObserve message, the fixed phrases the CLI acts on (`mentions "already
exists"`) and the request field names the reply mentions. A refused status page
or custom domain request is shown by its HTTP status only. Match on the
fragments below.

## Before any request

| Message fragment | Cause | Fix |
|---|---|---|
| `no OpenObserve endpoint configured for profile` | No endpoint in the environment or profile | Set `OPENOBSERVE_ENDPOINT` or `o2 configure` |
| `a password or token is configured without a username` | Username missing | Set `OPENOBSERVE_USERNAME` |
| `points to a different endpoint than profile` | Env endpoint differs, profile credentials dropped | Set `OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD` too |
| `must be true or false` | Bad `OPENOBSERVE_TLS_VERIFY` | `true` or `false` |
| `--file is required`, `required flag(s) "file" not set` | No `-f` | Add `-f FILE` |
| `either <kind> name or --file must be provided` | `delete` with neither | Give a name or `-f` |
| `pass either the <kind> name or --file, not both` | `delete` with both | Give one; `-f` also selects the file's organization and folder |
| `failed to parse YAML` | Not valid YAML for `--crd` or `delete -f` | Fix the file |
| `is not JSON; it looks like a Kubernetes CRD, so pass --crd` | A CRD given to `create` or `update` without `--crd` | Add `--crd` |
| `is a Kubernetes CRD, so pass --crd` | A CRD in JSON given to `create`, `update`, `apply` or `diff` without `--crd` | Add `--crd` |
| `managementPolicy "..." is not allowed` | A policy is not exactly `Enforce` or `DryRun` (or `Observe` on an org singleton) | Spell it exactly; nothing was sent |
| `spec.managementPolicy is null` or `is empty` | The key is set without a value | Leave the key out for `Enforce`, or set `Enforce` or `DryRun`; nothing was sent |
| `must be spelled managementPolicy` or `Spec must be spelled spec` | A policy key that is `managementPolicy` up to case, separators, spaces or one typo, or under `Spec` | Spell the key `spec.managementPolicy`; nothing was sent |
| `must be spec.managementPolicy` | A policy key at the document root or under another field such as `metadata` | Move it under `spec`; nothing was sent |
| `--secret-yaml and --token-file must name different files` | The two paths reach one file (spelling, symlink, hard link or letter case) | Give two different files; nothing was sent |
| `without an ID, so it cannot be changed` | The server listed a pipeline with neither `pipeline_id` nor `id` | Check the server; nothing was sent |
| `composite_invalid_expression` | Bad composite expression | Brace-wrap alert IDs; use `&&`, `||`, `!` |

## Connection and auth

| Message fragment | Cause | Fix |
|---|---|---|
| `connection refused`, `no such host`, `server unreachable` | Wrong endpoint or server down | Check scheme, host and port |
| `x509: certificate signed by unknown authority` | Self-signed certificate | Trust the CA, or `o2 configure set tls_verify false --profile P` |
| `authentication failed: the server rejected the credentials (status 401)` (`o2 status`) or `(status 401): Unauthorized Access` | Wrong username, password or token | Re-enter; check for a stale `OPENOBSERVE_PASSWORD` |
| `status 403` | The account lacks permission | Use another `--org` or `--folder`, or a role that grants it |
| `requires OpenObserve Enterprise` | Open-source server refused an Enterprise-only feature | Do not retry |
| `Unauthorized Access (status 403); Enterprise and Cloud answer this for an object that does not exist too` | Enterprise or Cloud: the object is missing, or not readable by the account | List first; a just-deleted dashboard gives this |
| `the server does not allow function test runs` | OpenObserve Cloud blocks the function test endpoint | Test on another server or in the UI |
| `the request rate must be from 0 to 10000`, `must be a whole number` | Bad `--max-rps` or `OPENOBSERVE_MAX_REQUESTS_PER_SECOND` | Fix the value |
| `organization 'x' not found. Available: [...]` | Unknown organization | Use an identifier from the list |
| `organization name 'x' is ambiguous` | Two organizations share the display name | Use the identifier |

## Lookups

| Message fragment | Cause | Fix |
|---|---|---|
| `Alert 'x' not found (if it is in a folder you can only reach through a folder grant, pass --folder)` | No such alert visible | `o2 list alert`; pass `--folder` for folder-granted alerts |
| `alert name 'x' exists in folders [...]; pass --folder or the alert ID` | Same name in several folders | `--folder` or the ID |
| `Alert 'x' not found in organization 'y' (use 'o2 alert create' to create it there)` | `update alert` target missing | Create it, or fix `--org` |
| `Dashboard 'x' not found` | Wrong ID | `o2 list dashboard --folder F` |
| `folder 'x' not found (create it with 'o2 folder create x --type T')` | Folder missing; only `create alert|dashboard` and `import-prometheus` create folders | Create it |
| `function not found`, `Pipeline 'x' not found` | Wrong name | `o2 list function`, `o2 list pipeline` |

## Server refusals on create, update, delete

| Message fragment | Cause | Fix |
|---|---|---|
| `Failed to parse the request body as JSON` | YAML sent as raw JSON | Add `--crd`, or convert to JSON |
| `Stream <name> not found` | Alert on a stream with no data | Ingest data first, or change the stream |
| `Group by column <c> not found on stream` | Unknown column in an alert | Use a column the stream has |
| `Destination URL blocked by SSRF guard` | Destination host does not resolve or is disallowed | Use a reachable URL |
| `Email destination must have SMTP configured` | No SMTP on the server | Configure SMTP, or use an HTTP destination |
| `A realtime pipeline with same source stream already exists` | One real-time pipeline per stream | Use another source stream |
| `Function 'x' is used by pipelines a, b; remove it from them before deleting` | Function in use | Change or delete those pipelines |
| `Folder contains alerts, please move/delete alerts from folder` | Non-empty folder | Move or delete its contents |
| `error[E...]` VRL compiler output | The function does not compile | Fix the VRL; `error[E103]` needs `!` or `, err =` on fallible calls |
| `(status 429)` | Rate limited | The client retries with backoff (`--max-retries`, default 5); lower `--max-rps` |
| `the retry count must be from 0 to 100` | Bad `--max-retries` or `OPENOBSERVE_MAX_RETRIES` | Fix the value |
| `server reply withheld because the request carried credentials` | A credential-bearing write was refused; its reply may quote the request | Check the named fields; `O2_SHOW_SERVER_ERRORS=true` prints the reply with recognised credentials removed, so keep that output out of logs |
| `OpenObserve refuses the yaml`, `refuses this configuration ... N errors` | Collector YAML failed validation; the findings may quote it | `o2 fleet config validate -f FILE` lists them |
| `still holds REDACTED_BY_O2_EXPORT` | Creating a destination from an export | Put the real header, metadata or URL value in the file |
| `... differs from the server's endpoint (scheme, host, port or user name)` | An exported file's URL, target or collector endpoint was edited while a placeholder was left | Put the real credential in the file; the server's is never sent to another endpoint |
| `cannot tell which kind of object this is` | `o2 apply`/`diff` on a raw JSON file of no known kind | Use `--crd` for CRD YAML, or the resource's own create command |

## Exit codes that surprise

- `o2 delete template NAME` exits 0 even when the template does not exist.
- `o2 delete dashboard ID` exits 0 with `Dashboard 'x' not found (may already be deleted)`.
- `o2 status` exits 1 whenever the credentials are refused, after printing the
  connection details.
