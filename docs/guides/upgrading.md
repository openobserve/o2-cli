---
page_title: "Upgrading to v2"
description: |-
  Upgrading the o2 CLI from v1.x: installation, archive names, the Homebrew cask, and behaviour changes.
---

# Upgrading to v2

Every `o2` release, v1.x and v2, is published at
[github.com/openobserve/o2-cli/releases](https://github.com/openobserve/o2-cli/releases). Up to v1.4.0 the
releases carried binaries only; from v2.0.0 the source lives in this repository too. Between the two, the CLI was
developed alongside the [OpenObserve Kubernetes operator](https://github.com/openobserve/o2-k8s-operator), and its
v2.0.0 changes come from there.

Your profiles in `~/.o2/config.yaml` keep working; no change to the file is needed.

## Upgrading

### Install script

Re-run the script; it replaces the binary in `/usr/local/bin` (or `INSTALL_DIR`):

```bash
curl -fsSL https://raw.githubusercontent.com/openobserve/o2-cli/main/install.sh | sh

# A specific release
curl -fsSL https://raw.githubusercontent.com/openobserve/o2-cli/main/install.sh | VERSION=v2.1.1 sh
```

### Homebrew

From v2.0.0, `o2` is a Homebrew cask instead of a formula. If you installed an earlier release with
`brew install o2`, remove the formula first:

```bash
brew uninstall o2
brew update
brew install --cask openobserve/tap/o2
```

Later upgrades:

```bash
brew update
brew upgrade --cask o2
```

### Release archives

Archive names changed from `o2-<os>-<arch>.tar.gz` (v1.x) to `o2_<os>_<arch>.tar.gz` (`o2_windows_<arch>.zip` on
Windows). Scripts that download a release by name need the new name. Each release also has `checksums.txt`:

```bash
VERSION=v2.1.1
curl -fsSLO "https://github.com/openobserve/o2-cli/releases/download/${VERSION}/o2_linux_amd64.tar.gz"
curl -fsSLO "https://github.com/openobserve/o2-cli/releases/download/${VERSION}/checksums.txt"
grep ' o2_linux_amd64.tar.gz$' checksums.txt | sha256sum -c -
tar xzf o2_linux_amd64.tar.gz o2
sudo mv o2 /usr/local/bin/o2
```

On macOS, use `shasum -a 256 -c` instead of `sha256sum -c`.

### Pinning a version in CI

```bash
curl -fsSL https://raw.githubusercontent.com/openobserve/o2-cli/main/install.sh | VERSION=v2.1.1 INSTALL_DIR="$HOME/bin" sh
```

## Checking the upgrade

```bash
o2 --version          # o2 2.0.3 (commit ..., built ...)
o2 configure list     # your profiles are still there
o2 status             # connects, shows the server build type and version, checks the credentials
```

## Behaviour changes in v2.0.0

- **Open source servers are supported.** Earlier releases refused to run unless `GET /config` reported an Enterprise
  or Cloud build. Now no edition check is made; a feature the server does not offer fails with
  `<command> requires OpenObserve Enterprise`.
- **Environment variables.** `OPENOBSERVE_ENDPOINT`, `OPENOBSERVE_USERNAME`, `OPENOBSERVE_PASSWORD`, and
  `OPENOBSERVE_ORG_ID` override the profile, and `O2_PROFILE` selects the profile. A config file is no longer
  required. See [Authentication and profiles](authentication.md).
- **A password or token without a username is an error.** Earlier releases sent such requests without credentials.
- **Output.** Progress, warnings, and success messages go to stderr, so `-o json` and `-o yaml` output on stdout can
  be piped. A failed command prints one error line, without the usage text, and exits with status 1.
- **Config file permissions.** `o2 configure` writes `~/.o2/config.yaml` with mode `0600` and `~/.o2` with mode
  `0700`, and no longer echoes the password or token you type. `o2 configure get` masks `password` and `token`.
  `o2 configure set <key> <value>` is new.
- **Updates keep IDs.** `update dashboard` and `update alert` update in place and use the server's move endpoints
  when the folder changes, instead of deleting and re-creating the resource. The target folder must exist.
- **Folders.** A `--folder` value is looked up as a folder ID first, then as a name. Only `create alert`,
  `create dashboard`, and `alert import-prometheus` create a missing folder; `delete` and `list` never do.
  `create alert --folder` also sets `folder_id` in a raw alert body so it matches the target folder.
- **New and completed commands.** `o2 status`, `o2 dashboard get`, `o2 pipeline pause` and `resume`, and
  `o2 function test` now work. The `--force` flag of `o2 function delete` was removed (the server ignored it); when
  pipelines still use a function, the error names them.
- **CRD files keep every field.** `--crd`, `o2 update` and `o2 delete <resource> -f` read CRD YAML by its camelCase field
  names, so fields such as a pipeline's `sourceType` and `queryCondition` or a destination's `skipTlsVerify` are no
  longer dropped.
- **Matching.** Pipeline names are matched without regard to case. An alert name that exists in more than one folder
  is reported as ambiguous; pass `--folder` or the alert ID.
- **`update alert`, `update dashboard`, `update destination --crd` and `update pipeline --crd` stay in one
  organization.** They no longer search other organizations, re-create the resource in the target organization, and
  delete the original; a resource missing from the target organization is an error.
- **Profile credentials stay with the profile's endpoint.** When `OPENOBSERVE_ENDPOINT` names another endpoint, the
  profile's username, password, and token are not sent; set `OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD`.
- `o2 organization create` prints the new organization's identifier, and `o2 organization get --summary` shows the
  counts the server reports, including pipelines.

## Rolling back

Download a v1.x archive (`o2-<os>-<arch>.tar.gz`) from the releases page and replace the binary. The install script
looks for the v2 archive names, so it cannot install a v1.x release. Those releases work only with OpenObserve
Enterprise and Cloud.

## Related documentation

- [Authentication and profiles](authentication.md)
- [Working with files](working-with-files.md)
- [Troubleshooting](troubleshooting.md)
- [Command reference](../index.md)
