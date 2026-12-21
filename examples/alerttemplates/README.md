# Alert template examples

An alert template defines the body (and, for email, the subject) of an alert
notification. Destinations reference a template by name; OpenObserve fills in
the placeholders when it sends a notification.

## Files

| File | `type` | Name in OpenObserve | Use |
|------|--------|---------------------|-----|
| `http-alert-template.yaml` | `http` | `http-critical-alert` | Generic JSON webhook payload |
| `http-slack-webhook-template.yaml` | `http` | `slack-webhook-notification` | Slack incoming webhook |
| `http-pagerduty-webhook-template.yaml` | `http` | `pagerduty-webhook-incident` | PagerDuty Events API |
| `email-html-alert-template.yaml` | `email` | `email-html-notification` | HTML email |
| `email-text-alert-template.yaml` | `email` | `email-notification` | Plain-text email |

`raw/http-alert-template.json` is the same kind of template as raw API JSON,
named `http-alert-raw`.

```bash
o2 create template -f examples/alerttemplates/http-alert-template.yaml --crd
o2 create template -f examples/alerttemplates/raw/http-alert-template.json
o2 list template
o2 get template http-critical-alert -o json
o2 update template -f examples/alerttemplates/http-alert-template.yaml --crd
o2 delete template http-critical-alert
```

## Structure

```yaml
apiVersion: openobserve.ai/v1alpha1
kind: AlertTemplate
metadata:
  name: my-webhook-template
  namespace: o2operator
spec:
  configRef:                   # read by the operator; the CLI ignores it
    name: openobserve-account
  name: my-webhook-template    # name in OpenObserve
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

`spec.name` is the template's name in OpenObserve, and `o2 update template`
finds the template by it. `metadata` and `configRef` are ignored by the CLI.

## Placeholders

Placeholders are `{name}` and are replaced by OpenObserve when it sends a notification.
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

- A template cannot be deleted while a destination uses it. Delete the
  destination first.
- For `http` templates the body is sent as the request payload, so it is usually
  JSON. Placeholders are substituted as text; quote them where a JSON string is
  expected.

See also [destinations](../destinations/) and [alerts](../alerts/).
