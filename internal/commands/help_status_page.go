package commands

// Long help of the status page commands and their custom domains.
const (
	longStatusPage = `Read status pages: public pages that show the health of synthetic checks,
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
exported. Errors from the server are shown by their HTTP status only.`

	longStatusPageDomain = `Read the custom domains a status page is served on, and ask OpenObserve to
check their DNS records again. They need OpenObserve Enterprise or Cloud with
custom domains on (ZO_STATUS_PAGE_DOMAIN_TLS); an open source server answers
that the feature requires Enterprise. Claims are made and released through the
o2-k8s-operator's StatusPageDomain resource, never by the o2 CLI.

A claim proves ownership of its hostname by a DNS record: a TXT record when
the server terminates TLS behind a proxy, or a CNAME record with built-in TLS.
list shows the record each claim needs. A claim that is never verified is
released 7 days after its last check; verify checks now and moves that out by
7 days, and changes nothing else.`
)
