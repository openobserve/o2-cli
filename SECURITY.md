# Security

## Reporting a vulnerability

Please report security issues privately through
[GitHub security advisories](https://github.com/openobserve/o2-cli/security/advisories/new)
rather than in a public issue. Problems in the OpenObserve server itself belong
with [openobserve/openobserve](https://github.com/openobserve/openobserve/security/advisories/new).

## Verifying a release

From v2.0.0, each release publishes `checksums.txt` with the SHA-256 of every
archive, and GitHub build provenance for the archives, made by the release
workflow from the tagged commit. With `gh` installed:

```shell
gh release download v2.0.0 -R openobserve/o2-cli -p 'o2_linux_amd64.tar.gz' -p checksums.txt
sha256sum --ignore-missing -c checksums.txt          # macOS: shasum -a 256 --ignore-missing -c checksums.txt
gh attestation verify o2_linux_amd64.tar.gz -R openobserve/o2-cli
```

The checksum must match, and the attestation must name this repository and
its release workflow. `install.sh` checks the archive against `checksums.txt`
before installing it. Releases up to v1.4.0 have neither checksums nor
attestations.

## Credentials

`o2` reads OpenObserve credentials from `~/.o2/config.yaml` (or `--config`) or
from the `OPENOBSERVE_*` environment variables.

- `o2 configure` and `o2 configure set` write the config file with mode `0600`
  and its directory with mode `0700`. Passwords and tokens are stored in plain
  text in that file, so keep it out of version control and backups you share.
- Passwords and tokens typed at the `o2 configure` prompt are not echoed, and
  `o2 configure get` masks them.
- A profile's credentials are sent only to that profile's endpoint. When
  `OPENOBSERVE_ENDPOINT` names another endpoint, they are dropped, and so is the
  profile's `tls_verify: false`.
- Redirects are not followed, so a 3xx answer cannot forward credentials to
  another host.
- In CI, pass `OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD` from your secret
  store instead of writing a config file, and use a service account with the
  narrowest role that covers the resources you manage.

## How releases are built

Releases are built by GitHub Actions from a `v*` tag. The release workflow
refuses a tag whose commit is not on `main`, that has no CHANGELOG entry, or
whose `go.mod` still builds against a local checkout through a `replace`
directive. Actions are pinned to commits and GoReleaser to an exact version,
and the publishing job uses no shared build cache. Go dependencies are pinned
in `go.sum` and checked against the Go checksum database.
