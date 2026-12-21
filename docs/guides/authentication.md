---
page_title: "Authentication and profiles"
description: |-
  Profiles, environment variables, user and service accounts, and how o2 decides which credentials to send where.
---

# Authentication and profiles

`o2` authenticates to OpenObserve with HTTP Basic authentication. It works the same way against OpenObserve open
source, Enterprise, and Cloud.

- **User accounts** send `username:password`.
- **Service accounts** send `username:token`; the token takes the place of the password.

A password or token without a username is rejected before any request is sent.

## Where settings come from

Highest priority first:

1. Command-line flags: `--org`.
2. Environment variables:

   | Variable | Meaning |
   |----------|---------|
   | `OPENOBSERVE_ENDPOINT` | Server URL, for example `https://openobserve.example.com` |
   | `OPENOBSERVE_USERNAME` | User email or service account email |
   | `OPENOBSERVE_PASSWORD` | Password, or a service account token |
   | `OPENOBSERVE_ORG_ID` | Organization identifier (a display name also resolves) |
   | `OPENOBSERVE_TLS_VERIFY` | `false` skips TLS certificate verification (default `true`) |

   The first four are the same names the OpenObserve Terraform provider uses.
3. The selected profile in the config file. `--profile <name>` selects it; without the flag, `O2_PROFILE`;
   otherwise `default`.

An environment variable replaces only its own setting; the rest still comes from the profile. When
`OPENOBSERVE_PASSWORD` is set, it replaces both the profile's password and its token.

The profile's username, password, and token are used only with the profile's own endpoint. When
`OPENOBSERVE_ENDPOINT` names a different endpoint, they are dropped so they are never sent to another host, and
`OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD` must both be set; otherwise the command fails before sending any
request. The profile's `tls_verify: false` is dropped as well, so the other endpoint's certificate is verified
unless `OPENOBSERVE_TLS_VERIFY=false` is also set. Trailing slashes and the letter case of the scheme and host are
ignored when comparing endpoints; the path keeps its case, so `https://host/TeamA` and `https://host/teama` differ.

No config file is needed when the endpoint and credentials come from the environment, which suits CI jobs:

```bash
export OPENOBSERVE_ENDPOINT=https://openobserve.example.com
export OPENOBSERVE_USERNAME=ci-bot@example.com
export OPENOBSERVE_PASSWORD="$O2_SERVICE_ACCOUNT_TOKEN"
export OPENOBSERVE_ORG_ID=production
o2 status
o2 create dashboard -f dashboard.json
```

## Config file

The config file is `~/.o2/config.yaml`, or the path given with `--config`:

```yaml
profiles:
  myuser:
    endpoint: https://openobserve.example.com
    organization: default
    username: user@example.com
    password: <password>

  ci-bot:
    endpoint: https://openobserve.example.com
    organization: default
    username: ci-bot@example.com
    token: <service-account-token>
    tls_verify: true
```

A profile holds either `password` (user account) or `token` (service account), not both. `tls_verify` defaults to
`true`; set it to `false` only for a server with a self-signed certificate.

`o2 configure` and `o2 configure set` write the file with mode `0600`. When they use the default location, they
also set `~/.o2` to mode `0700`. If you edit the file by hand, keep the same permissions:

```bash
chmod 700 ~/.o2
chmod 600 ~/.o2/config.yaml
```

## Setting up a profile

### Interactively

```bash
o2 configure                     # the default profile
o2 configure --profile production
```

The prompts ask for:

1. The endpoint URL
2. The organization (default `default`)
3. The username
4. The account type: `1` for a user account, `2` for a service account
5. The password or token. It is not echoed when you type it in a terminal.

### One value at a time

```bash
o2 configure set endpoint https://openobserve.example.com --profile production
o2 configure set organization prod --profile production
o2 configure set username ci-bot@example.com --profile production
o2 configure set token "$TOKEN" --profile production     # clears any stored password
o2 configure set tls_verify false --profile staging
```

Keys: `endpoint`, `organization`, `username`, `password`, `token`, `tls_verify`. Setting `password` clears `token`,
and setting `token` clears `password`. Setting `endpoint` to a different endpoint clears `password` and `token` and
sets `tls_verify` back to `true`, so set them again for the new host; `o2 configure` with a new endpoint also sets
`tls_verify` back to `true`. If stdin ends before every answer of `o2 configure` is given, nothing is saved.

A config file that exists but cannot be read or parsed is an error for every command that uses it, and `o2
configure` refuses to overwrite it; fix the file or pass `--config` with another one. A missing file is fine.

### Global flags

| Flag | Default | Description |
|------|---------|-------------|
| `--profile` | `default` (or `O2_PROFILE`) | Profile to use |
| `--org` | From `OPENOBSERVE_ORG_ID` or the profile | Organization identifier or name |
| `-o`, `--output` | `table` | Output format: `table`, `wide`, `json`, `yaml`; get commands also take `crd` |
| `--config` | `~/.o2/config.yaml` | Config file |
| `--max-rps` | `OPENOBSERVE_MAX_REQUESTS_PER_SECOND`, else 10 | Most API requests started per second, 0 to 10000; 0 means no bound |
| `--max-retries` | `OPENOBSERVE_MAX_RETRIES`, else 5 | Times a request refused by the rate limit is sent again, 0 to 100; 0 means never |

`--max-rps` and `OPENOBSERVE_MAX_REQUESTS_PER_SECOND` match the Terraform provider's `max_requests_per_second`, and
`--max-retries` and `OPENOBSERVE_MAX_RETRIES` its `max_retries`; the flag wins over the variable. Set them when the
server rate limits the organization (HTTP 429 `rate_limit_exceeded`). A refused request is sent again after about a
second, doubling up to 30 seconds, or after the server's `Retry-After` when that is a minute or less. Other 429
answers, such as a login lockout, are never retried.

### Checking a profile

```bash
o2 configure list                          # every profile, with its account type
o2 configure get endpoint --profile ci-bot # one value
o2 configure get token --profile ci-bot    # prints ******** : secrets are never shown
o2 status --profile ci-bot                 # connects and checks the credentials
```

`o2 status` prints the endpoint, organization, the server's build type (`opensource`, `enterprise`, or `cloud`) and
version, and whether the credentials were accepted. It exits with status 1 when the server is unreachable or
refuses the credentials.

## Using a profile

```bash
o2 alert list --profile ci-bot
O2_PROFILE=production o2 alert list
```

## Service accounts and folders

A service account sees only the folders its role grants. `o2 alert get`, `update`, `enable`, `disable`, and
`delete` look an alert up in the organization-wide list and in every alert folder the account can see, because the
organization-wide list leaves out alerts reachable only through a folder grant. `o2 alert list` falls back to the
folders when the organization-wide list is refused. Pass `--folder <name-or-id>` to look in one folder only.

## OpenObserve Cloud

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

## Errors

| Error | Meaning |
|-------|---------|
| `no OpenObserve endpoint configured for profile ...` | Neither `OPENOBSERVE_ENDPOINT` nor the profile sets an endpoint |
| `a password or token is configured without a username` | Set `OPENOBSERVE_USERNAME` or the profile's `username` |
| `OPENOBSERVE_ENDPOINT points to a different endpoint than profile ...` | Set `OPENOBSERVE_USERNAME` and `OPENOBSERVE_PASSWORD` for that endpoint, or unset `OPENOBSERVE_ENDPOINT` |
| `authentication failed ... (status 401)` | Wrong username, password, or token |
| HTTP 403 | The account lacks permission for the organization, folder, or resource |
| `<command> requires OpenObserve Enterprise` | The server refused an Enterprise-only feature |

## Good practice

1. Never commit `config.yaml` to version control.
2. In CI, pass credentials through `OPENOBSERVE_*` environment variables from your secret store instead of
   writing a config file.
3. Use service accounts for automation, with the narrowest role that works.
