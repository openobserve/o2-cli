# Authentication

`o2` sends HTTP Basic authentication on every request: `username:password` for
a user account, `username:token` for a service account. The token takes the
password's place, so `OPENOBSERVE_PASSWORD` holds either.

## Resolution

Highest priority first, per setting:

1. `--org` (organization only).
2. `OPENOBSERVE_ENDPOINT`, `OPENOBSERVE_USERNAME`, `OPENOBSERVE_PASSWORD`,
   `OPENOBSERVE_ORG_ID`, `OPENOBSERVE_TLS_VERIFY`.
3. The profile: `--profile NAME`, else `O2_PROFILE`, else `default`, from
   `~/.o2/config.yaml` or `--config FILE`.
4. Organization falls back to `default`; `tls_verify` to `true`.

`OPENOBSERVE_MAX_REQUESTS_PER_SECOND` (or `--max-rps`) bounds the request rate,
0 to 10000, 0 meaning no bound; the default is 10. `OPENOBSERVE_MAX_RETRIES` (or
`--max-retries`) is how often a request refused with 429 `rate_limit_exceeded`
is sent again, 0 to 100, 0 meaning never; the default is 5. Flags win over the
variables.

Each variable replaces only its own setting. `OPENOBSERVE_PASSWORD` replaces
both the profile's `password` and its `token`.

## Rules enforced before any request

| Condition | Result |
|---|---|
| No endpoint anywhere | `no OpenObserve endpoint configured for profile '<p>': set OPENOBSERVE_ENDPOINT or run 'o2 configure --profile <p>'` |
| Password or token without a username | `a password or token is configured without a username: ...` |
| `OPENOBSERVE_ENDPOINT` differs from the profile's endpoint | The profile's username, password, token and `tls_verify: false` are dropped. Without `OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD`: `OPENOBSERVE_ENDPOINT points to a different endpoint than profile '<p>', so the profile's credentials are not used: ...` |
| `OPENOBSERVE_TLS_VERIFY` not a boolean | `OPENOBSERVE_TLS_VERIFY must be true or false, got "..."` |

Endpoints are compared ignoring trailing slashes and the letter case of the scheme and host; the path keeps its case.

## Config file

```yaml
profiles:
  default:
    endpoint: https://openobserve.example.com
    organization: default
    username: user@example.com
    password: <password>
  ci:
    endpoint: https://openobserve.example.com
    organization: production
    username: ci-bot@example.com
    token: <service-account-token>
    tls_verify: true
```

`o2 configure` and `o2 configure set` write it with mode 0600 and `~/.o2` with
0700. Keys for `configure get|set`: `endpoint`, `organization`, `username`,
`password`, `token`, `tls_verify`. Setting `password` clears `token` and the
reverse. Setting `endpoint` to a different endpoint clears `password` and `token`
and sets `tls_verify: true`. `configure get password|token` prints `********`.
A config file that exists but does not parse fails every command that reads it
(`failed to read config file ...`), and nothing overwrites it.

## Service accounts

- They see only the folders their role grants. `alert get|update|enable|disable|delete`
  search the organization-wide list and every alert folder the account can see;
  `list alert` falls back to the folders when the organization-wide list is
  refused. Pass `--folder` to look in one folder.
- They may not be allowed to list organizations; the CLI then uses the
  organization value as given.
- OpenObserve Cloud signs users in through SSO, so scripts against Cloud need a
  service account (endpoint `https://api.openobserve.ai`).

## In CI

Set the four `OPENOBSERVE_*` variables from the secret store and write no
config file. `HOME` need not be writable.
