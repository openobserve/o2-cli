# Config examples

A `Config` holds the endpoint, organization and credentials for one OpenObserve
organization. Every other resource names a `Config` in `spec.configRef`.

| File | `Config` name | Credentials |
|------|---------------|-------------|
| `service-account-example.yaml` | `openobserve-account` | Service account: Secret `o2-service-account` with `username` and `token` |
| `user-account-example.yaml` | `openobserve-account` | User account: Secret `o2-user-account` with `username` and `password` |
| `cloud-service-account-example.yaml` | `openobserve-cloud` | OpenObserve Cloud service account, organization identifier |

The other examples in this repository expect a `Config` named
`openobserve-account` in namespace `o2operator`, for organization `default`.
Apply one of the first two files, after editing `endpoint` and the Secret:

```bash
kubectl apply -f examples/configs/service-account-example.yaml
kubectl -n o2operator get configs.openobserve.ai
```

`READY` turns `True` once the operator has reached OpenObserve and the
credentials are accepted.

## Credentials

Both kinds of account use HTTP Basic authentication. `credentialsSecretRef.key`
selects which Secret keys are read:

| `key` | Account | Secret keys |
|-------|---------|-------------|
| `token` | Service account | `username` (the service account email) and `token` |
| `password`, `username` or empty | User account | `username` and `password` |

The webhook rejects any other `key`, and a Secret that is missing the keys it
needs. The Secret must be in the same namespace as the `Config`.

Creating the Secret from the command line:

```bash
kubectl -n o2operator create secret generic o2-service-account \
  --from-literal=username='operator-bot@example.com' \
  --from-literal=token='<service-account-token>'
```

Service accounts are preferable for automation. What either account can do is
decided by its role in OpenObserve; it needs access to the objects you manage
(alerts, templates, destinations, functions, pipelines, dashboards and folders).

## Other fields

| Field | Default | Meaning |
|-------|---------|---------|
| `endpoint` | required | Base URL. Must match the operator's `O2_ALLOWED_ENDPOINTS` (no allowlist refuses every endpoint); `https://` unless the operator runs with `O2_ALLOW_INSECURE_ENDPOINTS=true`; redirects are not followed, so use the final URL |
| `organization` | required | Organization name or identifier; resources use it unless they set `org` |
| `tlsVerify` | `true` | `false` is refused unless the operator runs with `O2_ALLOW_INSECURE_ENDPOINTS=true`; prefer `caBundleSecretRef` |
| `caBundleSecretRef` | unset | `name` (and optional `key`, default `ca.crt`) of a Secret in this namespace holding PEM CA certificates for a private CA |
| `allowedNamespaces` | unset (this namespace only) | Other namespaces whose resources may reference this `Config`; `"*"` allows all |

Writing a `Config` is privileged: it decides where the credentials Secret in
its namespace is sent.

### Sharing a Config with other namespaces

By default only resources in the `Config`'s own namespace can use it. Grant
others explicitly:

```yaml
spec:
  allowedNamespaces:
    - team-a
    - team-b
```

A resource in a namespace that is not listed is rejected by the webhook and
reported as `ConfigNotPermitted`. The credentials Secret always stays in the
`Config`'s namespace and is never readable through the grant.

### Private CA

```bash
kubectl -n o2operator create secret generic openobserve-ca --from-file=ca.crt=./ca.pem
```

```yaml
spec:
  endpoint: https://openobserve.internal.example.com
  caBundleSecretRef:
    name: openobserve-ca
```

On OpenObserve Cloud, use `https://api.openobserve.ai`, the organization
identifier, and a service account with a role. Without a role every request
returns 403.

## Troubleshooting

```bash
kubectl -n o2operator describe configs.openobserve.ai openobserve-account
```

- `failed to get credentials secret`: the Secret is missing or in another namespace.
- `endpoint refused by operator policy`: the endpoint uses `http://`, sets
  `tlsVerify: false`, or is not in `O2_ALLOWED_ENDPOINTS`; "the operator has no
  endpoint allowlist" means the administrator has not set `O2_ALLOWED_ENDPOINTS`.
- `OpenObserve answered with a redirect`: set `endpoint` to the URL the
  redirect points at.
- `config not permitted for this namespace`: the resource is in a namespace the
  `Config` does not list in `allowedNamespaces`.
- `authentication failed: invalid credentials`: OpenObserve returned 401 or 403.
- A `Config` cannot be deleted while alerts or pipelines reference it.

See [Troubleshooting](../../docs/operator/TROUBLESHOOTING.md#the-config-is-not-ready).
