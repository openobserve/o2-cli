---
page_title: "Troubleshooting"
description: |-
  Common o2 errors, what they mean, and how to fix them.
---

# Troubleshooting

Start with `o2 status`. It shows which endpoint, organization, and profile the CLI resolved, the server's build type
and version, and whether the credentials were accepted:

```bash
o2 status
o2 status --profile prod -o json
```

Every failure prints one line starting with `Error:` on stderr and exits with status 1.

## Connection and configuration

### `no OpenObserve endpoint configured for profile 'default'`

Neither `OPENOBSERVE_ENDPOINT` nor the selected profile sets an endpoint. Either configure a profile or export the
environment variables:

```bash
o2 configure                                  # or: o2 configure --profile <name>
# or
export OPENOBSERVE_ENDPOINT=https://openobserve.example.com
export OPENOBSERVE_USERNAME=user@example.com
export OPENOBSERVE_PASSWORD='...'
```

Check which profile is used: `--profile` wins, then `O2_PROFILE`, then `default`. `o2 configure list` shows the
profiles in the config file.

### `a password or token is configured without a username`

Set `OPENOBSERVE_USERNAME`, or run `o2 configure set username <email> --profile <name>`.

### `server unreachable: ... connection refused` or `no such host`

- Check the URL: `o2 configure get endpoint`, or `echo $OPENOBSERVE_ENDPOINT`. Include the scheme and port, for
  example `http://localhost:5080`.
- `o2 status` reads `GET /config`, and `GET /api/{org}/config` when the first answers with an HTTP error, so it also
  works behind proxies that forward only `/api`.

### `x509: certificate signed by unknown authority`

For a server with a self-signed certificate, either add the CA to your system trust store or turn off verification
for that profile only:

```bash
o2 configure set tls_verify false --profile dev
```

### Authentication failed (401)

The username, password, or token is wrong. Re-enter them with `o2 configure --profile <name>` or
`o2 configure set password ...`. Environment variables override the profile, so check that a stale
`OPENOBSERVE_PASSWORD` is not set.

### Access denied (403)

The account may not use that organization, folder, or resource. Service accounts see only what their role grants.
Try another organization with `--org`, or narrow the command with `--folder`.

### `... Unauthorized Access (status 403); Enterprise and Cloud answer this for an object that does not exist too ...`

OpenObserve Enterprise and Cloud answer 403 "Unauthorized Access" both for an object the account may not read and
for one that does not exist, for example a dashboard that was just deleted. Check the ID with `o2 list dashboard`
before suspecting permissions.

### `the server does not allow function test runs (OpenObserve Cloud blocks the test endpoint)`

OpenObserve Cloud refuses `o2 function test` with 403 "Access to this endpoint is blocked". Test the function against
an open-source or Enterprise server, or in the Cloud UI.

### `... is not JSON; it looks like a Kubernetes CRD, so pass --crd`

`o2 create` and `o2 update` read raw API JSON unless `--crd` is given. Add `--crd` for operator CRD YAML.

### `<command> requires OpenObserve Enterprise`

The server answered 403 "Not Supported": the feature exists only in OpenObserve Enterprise. Every resource the CLI
manages (dashboards, alerts, composite alerts, SLOs, synthetic checks, templates, destinations, pipelines, functions,
folders, streams, saved views, reports, organizations) works on the
open source edition; this error appears only for settings or features inside a file that need Enterprise.

### `organization 'x' not found` or `is ambiguous`

`--org`, `OPENOBSERVE_ORG_ID`, and the profile's `organization` accept the identifier or the display name. Display
names are not unique; when several organizations share one, use the identifier from `o2 list organizations`.

## Resources

### Not found

```bash
o2 list template                      # exact names
o2 list alert                         # alert names, IDs, and folders
o2 list dashboard --folder <folder>   # dashboard IDs
o2 list folder --type dashboards      # folder IDs and names
```

- Alert names are unique per folder. If a name exists in several folders the command lists the folders; pass
  `--folder` or the alert ID.
- Dashboards are addressed by ID.
- Pipeline names are matched without regard to case.

### `folder 'x' not found`

Only `create alert`, `create dashboard`, and `alert import-prometheus` create a missing folder. For other commands,
create it first:

```bash
o2 folder create Team --type dashboards
```

A `--folder` value is looked up as a folder ID first, then as a name.

### API error 400

The file does not match what the server expects.

- Without `--crd`, `create` sends the file as raw OpenObserve API JSON, unchanged. Pass `--crd` for operator CRD
  YAML. A YAML file without `--crd` fails, because the server expects JSON. See
  [Working with files](working-with-files.md).
- Create resources in dependency order: templates, then destinations, then alerts; functions before the
  pipelines that use them.

### `server reply withheld because the request carried credentials (HTTP ...)`

The server refused a write that carried credentials: a destination, synthetic check, fleet configuration, cipher key,
user, service account, ingestion token, incident integration or on-call object, or any request body with a field
the export's classifiers treat as a credential. A server reply can quote the request, so the CLI replaces it as it
arrives with parts that cannot hold a request value: the HTTP status, an enumerated error code, the trace ID, a fixed
OpenObserve message (such as `Destination URL blocked by SSRF guard`, without its detail), the fixed phrases the CLI
acts on (listed after `mentions`, such as `"already exists"`) and the request field names the reply mentions. Errors
of other writes keep the server's message.

To see the whole reply while debugging, set `O2_SHOW_SERVER_ERRORS=true`. Credentials the CLI recognises are still
removed from it, in the forms a server may echo them in (as sent, JSON-escaped, URL-encoded or base64), but a
server can transform a value in other ways, so keep that output out of shared logs. Collector YAML refused by
validation is reported as a count of errors; `o2 fleet config validate -f FILE` prints the findings.

### `Stream ... not found`

OpenObserve refuses an alert on a stream that has no data yet. Send some data to the stream first, or change the
alert's stream.

### `Destination URL blocked by SSRF guard`

The server resolves a destination's host when it is saved and refuses one that does not resolve, or that resolves
to an address it does not allow. Use a real, reachable URL.

### `Function 'x' is used by pipelines ...`

Remove the function from the named pipelines, then delete it.

## Installation

### `o2: command not found`

The install script puts `o2` in `/usr/local/bin` (or `INSTALL_DIR`). Make sure that directory is on your `PATH`.
With Homebrew, check `brew list --cask o2`.

### An old version runs

```bash
which -a o2
o2 --version
hash -r            # clear the shell's command cache
```

Releases up to v1.4.0 came from a separate repository, and the Homebrew formula `o2` from that time is replaced by
a cask. See [Upgrading](upgrading.md).

### macOS blocks the binary

From v2.0.3 the macOS binaries are signed with a Developer ID and notarized by Apple, so Gatekeeper accepts them
whether they come from Homebrew or a browser download. If macOS still blocks `o2`, check `o2 --version`:

- v2.0.2: macOS kills the binary at launch (`Killed: 9`). Upgrade to v2.0.3 or later.
- v2.0.1 and earlier: the binaries are not notarized. Upgrade, or clear the quarantine flag that a browser adds:

```bash
xattr -d com.apple.quarantine /usr/local/bin/o2
```

## Reporting a problem

Open an issue at [github.com/openobserve/o2-cli/issues](https://github.com/openobserve/o2-cli/issues)
with:

- `o2 --version` and your OS and architecture
- The output of `o2 status -o yaml` (it contains no secrets)
- The failing command and its error line
- The server's build type and version if `o2 status` cannot reach it
