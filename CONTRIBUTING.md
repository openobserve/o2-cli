# Contributing

Thanks for helping. Bug reports and feature requests go in
[GitHub issues](https://github.com/openobserve/o2-cli/issues); security
problems go through a private
[security advisory](https://github.com/openobserve/o2-cli/security/advisories/new).

## Layout

| Path | What |
|------|------|
| `cmd/o2` | Entry point |
| `internal/commands` | The `o2` commands, one file per resource plus the verb-first forms |
| `internal/config` | Profiles, environment variables and their precedence |
| `internal/output` | Tables, JSON and YAML output, and messages on stderr |
| `internal/tools/docgen` | Writes `docs/index.md` and `docs/commands/` from the command tree |
| `templates/index.md.tmpl` | The hand-written part of `docs/index.md` |
| `docs/guides` | Hand-written guides |
| `examples/` | Files for `o2 create`, in raw API JSON and operator CRD YAML |
| `skills/openobserve-cli` | A Claude skill for driving `o2` |
| `test/e2e` | The CLI against OpenObserve in Docker (`run.sh`), or against a shared org (`remote.sh`, fixtures in `remote/`) |

The OpenObserve HTTP client and the CRD types come from
[o2-k8s-operator](https://github.com/openobserve/o2-k8s-operator)
(`pkg/openobserve`, `pkg/promrule`, `api/v1`), so a file behaves the same with
the CLI and the operator. Until that module is tagged, `go.mod` replaces it with
a checkout at `../o2-k8s-operator`:

```bash
git clone https://github.com/openobserve/o2-k8s-operator ../o2-k8s-operator
```

A fix in the client belongs in that repository.

## Before opening a pull request

```bash
make fmt lint test
make docs        # if you changed a command, a flag, or help text
make e2e         # if you changed what a command sends; needs Docker
make e2e-remote  # optional: a shared Enterprise or Cloud org, see test/e2e/remote.sh
```

CI runs the same checks, plus `go mod tidy -diff`, a check that `make docs`
leaves no diff, and a GoReleaser snapshot.
A pull request that changes only `docs/`, `templates/`, `skills/`, Markdown files,
`LICENSE`, `NOTICE` or `.github/dependabot.yml` runs only the docs check; pushes to
`main` run everything.

- Help text is documentation: `docs/commands/` is generated from it. Put
  examples in a command's `Example` field; a test runs every `o2 ...` line in
  `Example` fields and in the Markdown through the command parser.
- New behaviour needs a test. Commands are tested against `httptest` servers
  that record the exact request OpenObserve receives.
- Add a line under `## [Unreleased]` in `CHANGELOG.md` for anything a user
  would notice.
- Use [Conventional Commits](https://www.conventionalcommits.org) for pull
  request titles (`feat:`, `fix:`, `docs:`, `chore:`).

## Releasing

1. Move the `## [Unreleased]` entries under a new `## [x.y.z] - YYYY-MM-DD`
   heading and add its link at the foot of `CHANGELOG.md`. Check the result with
   `scripts/release-notes.sh vX.Y.Z`.
2. Merge to `main`, then tag: `git tag vX.Y.Z && git push origin vX.Y.Z`.

The release workflow refuses a tag that is not on `main`, has no CHANGELOG
entry, or whose `go.mod` still has the `replace` for o2-k8s-operator. It builds
the archives with GoReleaser and attests them. When the five `MACOS_*` secrets are
set, it also signs the macOS binaries with the Developer ID Application certificate and
notarizes them with Apple:

| Secret | Value |
|---|---|
| `MACOS_SIGN_P12` | the Developer ID Application `.p12` (certificate and private key), base64-encoded |
| `MACOS_SIGN_PASSWORD` | the `.p12` password |
| `MACOS_NOTARY_ISSUER_ID` | App Store Connect API key issuer ID |
| `MACOS_NOTARY_KEY_ID` | App Store Connect API key ID |
| `MACOS_NOTARY_KEY` | the API key's `.p8` file, base64-encoded (`base64 -i AuthKey_XXXX.p8`) |

Without all five, the release ships unsigned macOS binaries and the Homebrew cask keeps
its quarantine-clearing `postflight` step. When `HOMEBREW_TAP_TOKEN` is set, it
also opens a pull request on openobserve/homebrew-tap (branch `o2-X.Y.Z`) that
updates `Casks/o2.rb`; the tap's `main` is protected, so a code owner approves and
merges it. The token should be a fine-grained token or GitHub App limited to
openobserve/homebrew-tap, with read and write access to contents and pull requests
only.
