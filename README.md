# o2: the OpenObserve CLI

[![CI](https://github.com/openobserve/o2-cli/actions/workflows/ci.yml/badge.svg)](https://github.com/openobserve/o2-cli/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/openobserve/o2-cli)](https://github.com/openobserve/o2-cli/releases/latest)
[![License](https://img.shields.io/badge/License-Apache%202.0-blue.svg)](LICENSE)

Manage [OpenObserve](https://openobserve.ai) from the command line: dashboards, alerts, alert templates,
destinations, pipelines, functions, folders, streams, saved views, reports, composite alerts, SLOs, synthetic checks and
organizations, and read status pages, which the operator writes. `o2` talks to the OpenObserve HTTP API directly, so
it suits ad-hoc work, scripts and CI jobs. For the same resources managed declaratively in Kubernetes, see the
[OpenObserve Kubernetes operator](https://github.com/openobserve/o2-k8s-operator); `o2 create <resource> --crd` reads its
resource files too.

## Requirements

| Tool | Version |
|------|---------|
| OpenObserve | open source, Enterprise or Cloud |
| OS | Linux, macOS (amd64, arm64); Windows (amd64, arm64) |
| Go | >= 1.26 (building from source only) |

A command for a feature only Enterprise has fails with `<command> requires OpenObserve Enterprise` against an open
source server; everything else works on both.

## Install

**Install script** (Linux, macOS). Downloads the archive for your platform, checks it against the release's
`checksums.txt`, and installs `o2` into `/usr/local/bin`:

```bash
curl -fsSL https://raw.githubusercontent.com/openobserve/o2-cli/main/install.sh | sh
```

Set `VERSION=v2.1.1` to pin a release and `INSTALL_DIR` to install elsewhere.

**Homebrew** (macOS, Linux):

```bash
brew install --cask openobserve/tap/o2
```

From v2, `o2` is a cask. If you installed v1.x with Homebrew, that was a formula of the same name: run
`brew uninstall o2` first. See [Upgrading to v2](docs/guides/upgrading.md#homebrew).

**Release archives.** Each [release](https://github.com/openobserve/o2-cli/releases) has `o2_<os>_<arch>.tar.gz`
(`o2_windows_<arch>.zip` on Windows) and `checksums.txt`. Releases up to v1.4.0 used `o2-<os>-<arch>.tar.gz`; see
[Upgrading to v2](docs/guides/upgrading.md). [SECURITY.md](SECURITY.md) shows how to verify an archive.

**From source** (v2.0.0 and later):

```bash
go install github.com/openobserve/o2-cli/v2/cmd/o2@latest
```

Check the result with `o2 --version`.

## Configure

Either save a profile in `~/.o2/config.yaml`:

```bash
o2 configure                    # prompts for endpoint, organization, username, and password or token
o2 configure --profile prod     # a second profile
```

or set the connection in the environment, with no config file at all:

```bash
export OPENOBSERVE_ENDPOINT=https://openobserve.example.com
export OPENOBSERVE_USERNAME=admin@example.com
export OPENOBSERVE_PASSWORD='...'        # a password, or a service account token
export OPENOBSERVE_ORG_ID=default
export OPENOBSERVE_TLS_VERIFY=true       # false skips certificate checks
export OPENOBSERVE_MAX_REQUESTS_PER_SECOND=5   # optional; or --max-rps
export OPENOBSERVE_MAX_RETRIES=5         # optional; 429 retries, 0 to 100; or --max-retries
```

The `OPENOBSERVE_*` names are the ones the OpenObserve Terraform provider reads. Settings come from, highest
priority first: command-line flags (`--org`), the environment variables, then the profile chosen with `--profile`,
else `O2_PROFILE`, else `default`.

A profile's username, password and token are sent only to that profile's endpoint. When `OPENOBSERVE_ENDPOINT`
names a different one, the profile's credentials and its `tls_verify: false` are dropped, and
`OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD` must be set. See
[Authentication and profiles](docs/guides/authentication.md).

## Quick start

```bash
o2 status                                        # endpoint, organization, server edition and version, credentials
o2 list organizations
o2 create template -f examples/alerttemplates/raw/http-alert-template.json
o2 create destination -f examples/destinations/raw/http-alert-destination.json
o2 create alert -f examples/alerts/raw/scheduled-sql-alert.json --folder team-a
o2 list alert --folder team-a -o json
o2 alert disable error-count-raw
o2 delete alert error-count-raw
```

`create` and `update` read raw OpenObserve API JSON by default and operator CRD YAML with `--crd`; see
[Working with files](docs/guides/working-with-files.md) and [examples/](examples/).

## Commands

Alerts, dashboards, templates, destinations, pipelines, functions and folders have two forms,
`o2 <verb> <resource>` and `o2 <resource> <verb>`: `o2 list dashboard` and `o2 dashboard list` are the same.
Organizations have the verb-first form for `list` (`o2 list organizations`), `get` and `create`. Every other
resource, such as `o2 stream` or `o2 synthetic`, has only the resource-first form (`o2 stream list`).

| Command | Purpose |
|---------|---------|
| `o2 configure` | Save, list, read and change profiles |
| `o2 status` | Check the connection, server edition and version, and the credentials |
| `o2 list`, `o2 get`, `o2 create`, `o2 update`, `o2 delete` | Verb-first forms for alerts, dashboards, templates, destinations, pipelines, functions, folders and organizations |
| `o2 alert` | Alerts, plus `enable`, `disable`, `move`, `validate-composite`, `references`, and Prometheus rule `import-prometheus`, `export-prometheus`, `generate-k8s` |
| `o2 dashboard` | Dashboards, addressed by ID |
| `o2 template` | Alert templates |
| `o2 destination` | Alert and pipeline destinations |
| `o2 pipeline` | Pipelines, plus `pause` and `resume` |
| `o2 function` | VRL functions, plus `test` against sample events |
| `o2 folder` | Folders of every type |
| `o2 organization` | Organizations, and their summary counts |
| `o2 export` | Existing objects as Kubernetes operator CRDs, with credentials redacted |
| `o2 apply`, `o2 diff` | Create or update from CRD or raw JSON files in dependency order, or compare them with the server |
| `o2 promrule render` | Preview the alerts a PrometheusRuleBinding would create, offline |
| `o2 rum-token get` | The signed-in user's RUM token |
| `o2 completion` | Shell completion scripts |

The [command reference](docs/index.md) has every command and flag, generated from the CLI's help text.

## Documentation

- [Command reference](docs/index.md)
- [Authentication and profiles](docs/guides/authentication.md)
- [Working with files](docs/guides/working-with-files.md)
- [Troubleshooting](docs/guides/troubleshooting.md)
- [Upgrading to v2](docs/guides/upgrading.md)
- [Support matrix](docs/guides/support-matrix.md): what o2-terraform, o2-k8s-operator and this CLI each manage
- [Examples](examples/)
- [Claude skill](skills/openobserve-cli/): teaches an AI assistant to drive `o2`

## Development

```bash
make build     # bin/o2
make test      # unit tests with the race detector, no server needed
make lint      # golangci-lint
make docs      # regenerate docs/index.md and docs/commands/ from the command tree
make e2e       # the CLI against OpenObserve in Docker
```

Until `github.com/openobserve/o2-k8s-operator/v2` is tagged, `go.mod` builds against a checkout of
[o2-k8s-operator](https://github.com/openobserve/o2-k8s-operator) next to this one (`../o2-k8s-operator`). The
release workflow refuses to release while that `replace` is there.

`make e2e` starts `public.ecr.aws/zinclabs/openobserve:latest` on a free port, creates every kind of resource from
[examples/](examples/) through the CLI, exercises it, and removes the container. It needs Docker, `curl` and `jq`.

`make e2e-remote` runs the same lifecycle against an existing Enterprise or Cloud organization, given
`O2_E2E_ENDPOINT`, `O2_E2E_ORG`, `O2_E2E_USERNAME` and `O2_E2E_PASSWORD`. It is safe on a shared organization:
every object it creates is named `o2e2e_<UTC time>_<random>...`, alerts and pipelines are created disabled and read
only the run's own streams, destinations point at example.com, it aborts if the prefix is already taken, it records
the server ID of every object it creates, its teardown deletes only those, by ID, and only while they still carry the
recorded name (it never deletes by prefix or from a listing), and it fails the run if anything else in the
organization changed. Credentials
are passed to `curl` on stdin and scrubbed from the output. See [test/e2e/remote.sh](test/e2e/remote.sh).

`docs/commands/` and `docs/index.md` are generated: change the command's help text in `internal/commands/` or
`templates/index.md.tmpl`, then run `make docs`. CI fails when they differ from the committed files. A test checks
every `o2 ...` line in the documentation against the command tree.

## Cutting a release

Every release needs a CHANGELOG entry; the release workflow stops before building anything if the tag has none.

1. Add a section to `CHANGELOG.md` and a link reference at its foot:

   ```markdown
   ## [2.1.0] - 2027-01-15

   ### Added

   - What changed, and why it matters to someone using the CLI.

   [2.1.0]: https://github.com/openobserve/o2-cli/releases/tag/v2.1.0
   ```

2. Check the release notes: `scripts/release-notes.sh v2.1.0`.
3. Commit to `main`, tag `v2.1.0`, and push the tag.

## License

Apache 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
