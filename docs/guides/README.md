# o2 CLI

`o2` is a command-line interface for managing OpenObserve resources: dashboards, alerts, alert templates,
destinations, pipelines, functions, folders, and organizations. It talks to the OpenObserve HTTP API directly,
so it is useful for ad-hoc work, scripts, and CI jobs, alongside the declarative Kubernetes operator in this
repository.

`o2` works with OpenObserve open source, OpenObserve Enterprise, and OpenObserve Cloud. When the server refuses a
request because the feature is Enterprise-only, the command fails with `<command> requires OpenObserve Enterprise`.

- [Installation](#installation)
- [Quick start](#quick-start)
- [Configuration](#configuration)
- [Command syntax](#command-syntax)
- [Output](#output)
- [Examples](#examples)
- [More documentation](#more-documentation)

## Installation

Releases are published at [github.com/openobserve/o2-k8s-operator/releases](https://github.com/openobserve/o2-k8s-operator/releases).

### Install script (macOS, Linux)

```bash
curl -fsSL https://raw.githubusercontent.com/openobserve/o2-k8s-operator/main/install.sh | sh
```

The script downloads the archive for your OS and architecture, checks it against the release's `checksums.txt`,
and installs `o2` into `/usr/local/bin`. Set `VERSION` (for example `VERSION=v1.5.0`) to pin a release and
`INSTALL_DIR` to install elsewhere.

### Homebrew (macOS)

```bash
brew install --cask openobserve/tap/o2
```

### Release archives

Each release has one archive per platform, named `o2_<os>_<arch>.tar.gz` (`o2_windows_<arch>.zip` on Windows):

```bash
# Linux on x86_64
curl -fsSLO https://github.com/openobserve/o2-k8s-operator/releases/latest/download/o2_linux_amd64.tar.gz
tar xzf o2_linux_amd64.tar.gz o2
sudo mv o2 /usr/local/bin/
```

`os` is `linux`, `darwin`, or `windows`; `arch` is `amd64` or `arm64`. Verify downloads against `checksums.txt`
from the same release.

Check the installed version with `o2 --version`.

Releases up to v1.4.0 were published from a separate repository; see [UPGRADE.md](UPGRADE.md).

## Quick start

```bash
# Save a profile in ~/.o2/config.yaml (prompts for endpoint, organization, username, and password or token)
o2 configure

# Check the connection: endpoint, organization, server build type and version, and the credentials
o2 status

# List resources
o2 list organizations
o2 list dashboard
o2 list alert --enabled-only
```

Without a config file, the same connection can come from environment variables:

```bash
export OPENOBSERVE_ENDPOINT=https://openobserve.example.com
export OPENOBSERVE_USERNAME=root@example.com
export OPENOBSERVE_PASSWORD='...'        # password, or a service account token
export OPENOBSERVE_ORG_ID=default
o2 status
```

### OpenObserve Cloud

Cloud uses single sign-on, so use a service account:

```bash
o2 configure --profile cloud
# Endpoint:      https://api.openobserve.ai
# Organization:  your organization identifier (the display name also resolves)
# Username:      the service account email
# Account type:  2 (Service account)
# Token:         the service account token
```

The service account needs a role that grants access to the resources you manage. Without one, commands fail with
HTTP 403.

## Configuration

Settings are resolved in this order, highest priority first:

1. Command-line flags (`--org`).
2. Environment variables: `OPENOBSERVE_ENDPOINT`, `OPENOBSERVE_USERNAME`, `OPENOBSERVE_PASSWORD`,
   `OPENOBSERVE_ORG_ID`. `OPENOBSERVE_PASSWORD` holds either a password or a service account token.
3. The selected profile in the config file. `--profile` selects it; otherwise `O2_PROFILE`; otherwise `default`.

A profile's credentials are sent only to that profile's endpoint: when `OPENOBSERVE_ENDPOINT` names another one,
set `OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD` too.

The config file is `~/.o2/config.yaml`, or the path given with `--config`. `o2 configure` and `o2 configure set`
write it with mode `0600` and create `~/.o2` with mode `0700`.

```yaml
profiles:
  default:
    endpoint: https://openobserve.example.com
    organization: default
    username: user@example.com
    password: your-password
  ci:
    endpoint: https://openobserve.example.com
    organization: production
    username: ci-bot@example.com
    token: service-account-token
    tls_verify: true
```

`tls_verify` defaults to `true`. Set it to `false` only for servers with self-signed certificates.

```bash
o2 configure list                                   # all profiles
o2 configure get endpoint --profile ci              # one value; password and token are masked
o2 configure set organization staging --profile ci  # change one value
```

See [AUTHENTICATION.md](AUTHENTICATION.md) for user and service accounts.

### Global flags

| Flag | Default | Description |
|------|---------|-------------|
| `--profile` | `default` (or `O2_PROFILE`) | Profile to use |
| `--org` | From env or profile | Organization identifier or name |
| `-o`, `--output` | `table` | Output format: `table`, `wide`, `json`, `yaml` |
| `--config` | `~/.o2/config.yaml` | Config file |

## Command syntax

Two equivalent forms are available:

```bash
o2 <verb> <resource> [name] [flags]       # o2 list template, o2 get dashboard 7417863561566760960
o2 <resource> <verb> [name] [flags]       # o2 template list, o2 dashboard get 7417863561566760960
```

Verbs: `list`, `get`, `create`, `update`, `delete`. Resources: `organization`, `dashboard`, `alert`, `template`,
`destination` (alias `dest`), `pipeline`, `function`, `folder`.

`create` reads the raw OpenObserve API JSON by default (the JSON you can export from the OpenObserve UI). Add `--crd`
to read the Kubernetes CRD YAML that the operator uses. `create alert` and `create dashboard` accept
`--folder <name-or-id>`; a folder given by name is created if it does not exist. Other commands that take a folder
look it up by ID first, then by name, and never create one.

Resource-specific commands:

| Command | Purpose |
|---------|---------|
| `o2 status` | Show the endpoint, organization, server build type and version, and check the credentials |
| `o2 alert enable <name-or-id>` / `disable` | Turn an alert on or off |
| `o2 alert import-prometheus` | Create OpenObserve alerts from Prometheus rules |
| `o2 alert export-prometheus` | Save the rules of a running Prometheus to a file |
| `o2 alert generate-k8s` | Write operator `Alert` manifests from Prometheus rules |
| `o2 promrule render` | Show the alerts a PrometheusRule and binding produce, offline |
| `o2 pipeline pause <name-or-id>` / `resume` | Disable or enable a pipeline |
| `o2 function test <name> --test-file events.json` | Run a saved function against sample events |
| `o2 organization get <org> --summary` | Show stream, function, dashboard, alert, and pipeline counts |

Run `o2 <command> --help` for every flag. [COMMANDS.md](COMMANDS.md) is the full reference.

## Output

Results go to stdout; progress, warnings, success messages, and errors go to stderr. With `-o json` or `-o yaml`,
stdout is machine-readable:

```bash
o2 list dashboard -o json | jq -r '.[].dashboard_id'
```

A failed command prints one `Error:` line on stderr and exits with status 1.

## Examples

### Copy a template between environments

```bash
o2 get template MyAlert --profile dev -o json > my-alert.json
o2 create template -f my-alert.json --profile prod
```

### Dashboards

```bash
o2 create dashboard -f dashboard.json --folder production    # raw API JSON
o2 create dashboard -f dashboard.yaml --crd                  # operator CRD YAML
o2 list dashboard --folder production
o2 get dashboard 7417863561566760960
o2 update dashboard 7417863561566760960 -f dashboard.yaml    # CRD YAML
o2 delete dashboard 7417863561566760960
```

`update dashboard` updates the dashboard in place and, when the file names another folder, moves it there. The
dashboard keeps its ID.

### Alerts

```bash
o2 create alert -f alert.json --folder my-team
o2 list alert --folder my-team --enabled-only
o2 get alert my-alert
o2 update alert -f alert.yaml                                # CRD YAML
o2 alert disable my-alert --folder my-team
o2 delete alert my-alert
```

`update alert` also moves the alert when the file names another folder, keeping its ID. Alert names are unique per
folder, not per organization: when a name exists in several folders, pass `--folder` or the alert ID.

### Migrate from Prometheus

```bash
o2 alert import-prometheus -f prometheus-rules.yaml --destination my-slack --dry-run
o2 alert import-prometheus --prometheus-url http://prometheus:9090 --destination my-slack --folder imported
o2 alert export-prometheus --prometheus-url http://prometheus:9090 -f rules.yaml
o2 alert generate-k8s -f rules.yaml --destination my-slack --config-ref openobserve-account | kubectl apply -f -
```

### Work across organizations

```bash
o2 list organizations
o2 list alert --org team-a
o2 organization get team-b --summary
```

## More documentation

- [COMMANDS.md](COMMANDS.md): every command and flag
- [AUTHENTICATION.md](AUTHENTICATION.md): profiles, environment variables, user and service accounts
- [TROUBLESHOOTING.md](TROUBLESHOOTING.md): common errors
- [UPGRADE.md](UPGRADE.md): upgrading from releases up to v1.4.0
- [Example resources](../../examples): dashboards, alerts, templates, destinations, pipelines, and functions in
  operator CRD format, usable with `--crd`
