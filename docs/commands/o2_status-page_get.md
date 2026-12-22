---
page_title: "o2 status-page get"
description: |-
  Show a status page with its components and the checks behind them
---

## o2 status-page get

Show a status page with its components and the checks behind them

### Synopsis

Show a status page, given by name or ID, with its components and the names of
their synthetic checks. The password is never shown, only whether one is set.
With -o crd it is printed as the StatusPage CRD for the o2-k8s-operator, which
writes status pages; the o2 CLI does not apply it. Its components name their
checks by ID, and a password page keeps visibility password and names a Secret
<page>-<hash of its ID>-password, labelled
openobserve.ai/status-page-password=true, to create before the operator applies
it. A page whose list entry and read disagree on its visibility or password is
refused, as is a page given by name that is renamed while it is read.

```
o2 status-page get <name-or-id> [flags]
```

### Examples

```
  o2 status-page get "Acme status"
  o2 status-page get 2zL9uP0mTjYk2b8m3pQf1xWvR7a -o crd
```

### Options

```
      --config-ref string   with -o crd: name of the OpenObserveConfig the CRD refers to (default "openobserve-account")
  -h, --help                help for get
      --namespace string    with -o crd: metadata.namespace of the CRD
```

### Options inherited from parent commands

```
      --config string     config file (default is $HOME/.o2/config.yaml)
      --max-retries int   times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES) (default 5)
      --max-rps int       most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
      --org string        organization identifier or name (env: OPENOBSERVE_ORG_ID)
  -o, --output string     output format (table|json|yaml|wide; get commands also take crd, an operator CRD) (default "table")
      --profile string    use a specific profile (env: O2_PROFILE) (default "default")
      --read-only         send only GET and HEAD requests; any other fails before it is sent, including POST-based reads such as function test (env: OPENOBSERVE_READ_ONLY)
```

### SEE ALSO

* [o2 status-page](o2_status-page.md)	 - Read status pages and their custom domains; the o2-k8s-operator writes them

