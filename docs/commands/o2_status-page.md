---
page_title: "o2 status-page"
description: |-
  Read status pages and their custom domains; the o2-k8s-operator writes them
---

## o2 status-page

Read status pages and their custom domains; the o2-k8s-operator writes them

### Synopsis

Read status pages: public pages that show the health of synthetic checks,
grouped into components. The o2 CLI reads them only (list, get, export); they
are created, changed and deleted through the o2-k8s-operator's StatusPage and
StatusPageDomain resources, and 'o2 apply' and 'o2 diff' skip those kinds with a
warning for each document.

Status pages need OpenObserve v1.1.0 or later with synthetics on
(ZO_SYNTHETICS_ENABLED); other servers have no status page routes, and the
commands say so. Pages are given by name or ID; names need not be unique, so a
name several pages share needs the ID. Visibility is draft (not published),
public, or password. The server never returns a page password: get and list
show only whether one is set. 'o2 status-page get -o crd' and 'o2 export' print
the StatusPage CRD for the operator; a password page keeps visibility password
and names a Secret, labelled openobserve.ai/status-page-password=true, to
create before the operator applies it. A page whose list entry and read
disagree on its visibility or password is refused rather than shown or
exported. Errors from the server are shown by their HTTP status only.

### Options

```
  -h, --help   help for status-page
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

* [o2](o2.md)	 - OpenObserve CLI - Manage OpenObserve resources from the command line
* [o2 status-page domain](o2_status-page_domain.md)	 - Read the custom domains a status page is served on, and re-check their DNS (Enterprise)
* [o2 status-page get](o2_status-page_get.md)	 - Show a status page with its components and the checks behind them
* [o2 status-page list](o2_status-page_list.md)	 - List status pages, without their components

