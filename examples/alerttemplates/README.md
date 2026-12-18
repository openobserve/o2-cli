# Alert template examples

An `AlertTemplate` defines the body (and, for email, the subject) of an alert
notification. Destinations reference a template by its `spec.name`; OpenObserve
fills in the placeholders when it sends a notification.

## Before you apply

A `Config` named `openobserve-account` in namespace `o2operator` that is Ready,
for organization `default`. See [configs](../configs/).

## Files

| File | `type` | Name in OpenObserve | Use |
|------|--------|---------------------|-----|
| `http-alert-template.yaml` | `http` | `http-critical-alert` | Generic JSON webhook payload |
| `http-slack-webhook-template.yaml` | `http` | `slack-webhook-notification` | Slack incoming webhook |
| `http-pagerduty-webhook-template.yaml` | `http` | `pagerduty-webhook-incident` | PagerDuty Events API |
| `email-html-alert-template.yaml` | `email` | `email-html-notification` | HTML email |
| `email-text-alert-template.yaml` | `email` | `email-notification` | Plain-text email |

```bash
kubectl apply -f examples/alerttemplates/
kubectl -n o2operator get alerttemplates.openobserve.ai
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: AlertTemplate
metadata:
  name: my-webhook-template
  namespace: o2operator
spec:
  configRef:
    name: openobserve-account
  name: my-webhook-template    # name in OpenObserve; cannot be changed later
  type: http                   # http or email
  title: "Alert: {alert_name}" # email subject
  isDefault: false
  body: |
    {
      "alert": "{alert_name}",
      "stream": "{stream_name}",
      "organization": "{org_name}",
      "rows": "{rows}"
    }
```

`spec.name` is immutable; to rename a template, create a new resource and delete
the old one.

## Placeholders

Placeholders are `{name}` and are replaced by OpenObserve, not by the operator.
Commonly used ones include:

| Placeholder | Value |
|-------------|-------|
| `{org_name}` | Organization |
| `{stream_type}`, `{stream_name}` | Stream the alert queries |
| `{alert_name}`, `{alert_type}` | Alert name; `realtime` or `scheduled` |
| `{alert_period}`, `{alert_operator}`, `{alert_threshold}` | Trigger settings |
| `{alert_count}`, `{alert_agg_value}` | Number of matching rows; aggregated value |
| `{alert_start_time}`, `{alert_end_time}` | Evaluated time range |
| `{alert_trigger_time}`, `{alert_trigger_time_str}` | When the alert fired |
| `{alert_url}` | Link to the alert in OpenObserve |
| `{rows}` | Matching rows, rendered with the alert's `rowTemplate` |

The full list depends on the OpenObserve version; see the
[OpenObserve documentation](https://openobserve.ai/docs/).
Each `key` in an alert's `contextAttributes` can also be used as a placeholder.

Some example templates use placeholders such as `{severity}`, `{service}` or
`{env}`. Those are not built in: they are filled only when the alert defines a
context attribute with that key.

## Notes

- A template cannot be deleted while a `Destination` uses it. Delete the
  destination first.
- For `http` templates the body is sent as the request payload, so it is usually
  JSON. Placeholders are substituted as text; quote them where a JSON string is
  expected.

See also [destinations](../destinations/) and [alerts](../alerts/).
