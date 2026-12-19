# Destination examples

A destination is either an alert destination, where alert notifications are
sent, or a pipeline destination, where a pipeline sends data.

## Before you create one

- The alert destinations use OpenObserve's built-in templates `prebuilt_slack`
  and `prebuilt_email`. To use your own, apply a template from
  [alerttemplates](../alerttemplates/) and set `template` to its `spec.name`.
- `email-alert-destination.yaml` needs SMTP configured in OpenObserve, and its
  recipients must be users of the organization.
- Edit URLs, headers and keys first. OpenObserve resolves the host of every
  URL when the destination is saved and refuses one it cannot resolve
  (`Destination URL blocked by SSRF guard`), so the `*.example.com` hosts in
  these files must be replaced.

## Files

| File | Category | `type` | `destinationTypeName` |
|------|----------|--------|-----------------------|
| `http-alert-destination.yaml` | alert | `http` | |
| `email-alert-destination.yaml` | alert | `email` | |
| `pipeline-custom-destination.yaml` | pipeline | `http` | `custom` |
| `pipeline-openobserve-destination.yaml` | pipeline | `http` | `openobserve` |
| `pipeline-splunk-destination.yaml` | pipeline | `http` | `splunk` |
| `pipeline-elasticsearch-destination.yaml` | pipeline | `http` | `elasticsearch` |
| `pipeline-datadog-destination.yaml` | pipeline | `http` | `datadog` |
| `pipeline-dynatrace-destination.yaml` | pipeline | `http` | `dynatrace` |
| `pipeline-newrelic-destination.yaml` | pipeline | `http` | `newrelic` |

`raw/http-alert-destination.json` is an alert destination as raw API JSON,
named `webhook-raw`, that uses the template from
`../alerttemplates/raw/http-alert-template.json`.

```bash
o2 create destination -f examples/destinations/http-alert-destination.yaml --crd
o2 create destination -f examples/destinations/raw/http-alert-destination.json
o2 list destination --type http
o2 get destination webhook-alert-dest -o yaml
o2 update destination -f examples/destinations/http-alert-destination.yaml --crd
o2 delete destination webhook-alert-dest
```

The CRD alert examples all notify `webhook-alert-dest` from
`http-alert-destination.yaml`.

## Alert destinations

- `type` is `http`, `email` or `sns`, with no `destinationTypeName`.
- `template` is required and must exist in the organization.
- `http` needs `url`; `method` is `post`, `put` or `get`.
- `email` needs `emails`.
- `sns` needs `awsRegion`, `snsTopicArn` and `actionId`.

## Pipeline destinations

- `type` is `http`, `destinationTypeName` is set, and there is no `template`.
- Each service needs its own output format, headers and metadata:

| `destinationTypeName` | `outputFormat` | Required |
|-----------------------|----------------|----------|
| `openobserve` | `json` | `Authorization` header starting with `Basic ` |
| `splunk` | `nestedevent` | `Authorization` header starting with `Splunk ` |
| `elasticsearch` | `{esbulk: {index: ...}}` | |
| `datadog` | `json` | `DD-API-KEY` header; `ddsource` and `ddtags` in `metadata` |
| `dynatrace` | `json` | `Authorization` header starting with `Api-Token ` |
| `newrelic` | `json` | `Api-Key` header |
| `custom` | `json` or `nestedevent` | |

## Notes

- `spec.name` is the destination's name in OpenObserve, and
  `o2 update destination` finds the destination by it.
- A destination cannot be deleted while an alert uses it. Delete the alerts first.
- Common rejections: a template that does not exist in the organization (create
  the template first) and `Email destination must have SMTP configured`.

See also [pipelines](../pipelines/) and [alerts](../alerts/).
