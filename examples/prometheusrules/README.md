# Prometheus rules

Files for the CLI's Prometheus commands:

| File | Format | Used by |
|------|--------|---------|
| `prometheus-rules.yaml` | A plain Prometheus rules file (`groups:`) | `o2 alert import-prometheus`, `o2 alert generate-k8s`, `o2 promrule render` |
| `prometheusrule-example.yaml` | A prometheus-operator `PrometheusRule` object | `o2 promrule render` |
| `prometheusrule-binding.yaml` | An operator `PrometheusRuleBinding` | `o2 promrule render` (`--binding`) |

`import-prometheus` and `generate-k8s` read plain rules files and live
Prometheus servers; `promrule render` also reads `PrometheusRule` objects.

## Import rules as OpenObserve alerts

```bash
o2 alert import-prometheus -f examples/prometheusrules/prometheus-rules.yaml --destination webhook-raw --dry-run
o2 alert import-prometheus -f examples/prometheusrules/prometheus-rules.yaml --destination webhook-raw --folder imported --disabled
o2 alert import-prometheus --prometheus-url http://prometheus:9090 --destination webhook-raw
```

Each alerting rule becomes a PromQL alert on the metrics stream named in its
expression. Recording rules are skipped, and alert names are changed to match
OpenObserve's `^[a-zA-Z0-9_-]+$`. `--dry-run` lists what would be created
without sending anything; `--disabled` creates the alerts disabled, so they can
be reviewed before they notify anyone. `--file` and `--prometheus-url` can be
combined; the rules from both are merged.

## Save the rules of a running Prometheus

```bash
o2 alert export-prometheus --prometheus-url http://prometheus:9090 -f rules.yaml
```

The output is a Prometheus rules file that the commands above accept.

## Write operator manifests

```bash
o2 alert generate-k8s -f examples/prometheusrules/prometheus-rules.yaml --destination webhook-raw --config-ref openobserve-account
```

Prints one `Alert` manifest per alerting rule, for the
[OpenObserve Kubernetes operator](https://github.com/openobserve/o2-k8s-operator).
A rule's `for:` cannot be expressed on the `Alert` resource, so it is dropped
with a warning; a `PrometheusRuleBinding` keeps it.

## Preview a PrometheusRuleBinding

```bash
o2 promrule render -f examples/prometheusrules/prometheusrule-example.yaml \
  --binding examples/prometheusrules/prometheusrule-binding.yaml
```

`promrule render` translates the rules exactly as the operator's
`PrometheusRuleBinding` controller does and prints one OpenObserve alert payload
per alerting rule, with every translation warning. Nothing is sent to
OpenObserve, so it suits a pull-request check. The stream is shown as
`<resolved at apply>`, because it depends on the streams in the target
organization. `--binding` is optional.

The binding names the destinations and folder (`default-webhook` and
`Platform Alerts` here) and per-alert overrides. Its fields and the way the
operator owns and prunes alerts are described in the operator's documentation.

## How a rule becomes an alert

The rule's `expr` is sent to OpenObserve **unchanged**. Each series the expression
returns fires its own alert, as in Prometheus. Comparisons, `bool`, `absent()`,
vector-to-vector matching and `vector(1)` all work.

| Prometheus | OpenObserve |
|---|---|
| `alert` | alert name (characters OpenObserve rejects become `_`) |
| `expr` | PromQL query, unchanged, one alert per returned series |
| `for` | pending period |
| `keep_firing_for` | keep-firing period (OpenObserve v1.1.0+, at most 24h) |
| group `interval` | evaluation frequency (whole minutes, at least 1) |
| `labels` | context attributes; `severity` also sets the alert priority |
| `labels.alert_group` | tag `alert_group:<value>` |
| `annotations.summary` | row template |
| `annotations.description` | description |
| `annotations.runbook_url` | runbook link |
| `openobserve_*` settings annotations | alert settings, see [Settings in the rule](#settings-in-the-rule) |
| other annotations | context attributes |
| `{{ $labels.x }}`, `{{ $value }}` | `{x}`, `{value}` |
| recording rules | skipped (`recording_rules_skipped` in `promrule render` output) |

Template constructs OpenObserve can't express, such as `{{ $value | humanize }}`
or `{{ if … }}`, are reported as warnings; the alert is still produced.

## Settings in the rule

A rule can state its own alert behaviour in its `annotations` (the rule's, not
the PrometheusRule object's metadata), next to the expression and `for:` it
belongs with:

```yaml
- alert: FilesystemAlmostFull
  expr: filesystem_used_ratio > 0.85
  for: 10m
  annotations:
    summary: "{{ $labels.host_name }} filesystem above 85%"
    openobserve_silence: 90m
    openobserve_period: 5m
    openobserve_per_series_multi_alert: "false"
    openobserve_dedup_fields: host_name
```

| Annotation | Also accepted as | Value | Sets |
|---|---|---|---|
| `openobserve_silence` | `openobserve.io/silence` | duration, `0` turns silencing off | minimum time between notifications |
| `openobserve_period` | `openobserve.io/period` | duration above zero | look-back window |
| `openobserve_frequency` | `openobserve.io/frequency` | duration above zero | evaluation frequency |
| `openobserve_per_series_multi_alert` | `openobserve.io/per-series-multi-alert` | `"true"` / `"false"` | one alert per series, or one for the whole result |
| `openobserve_dedup_fields` | `openobserve.io/dedup-fields` | comma-separated fields | deduplication fingerprint |
| `openobserve_notify_on_recovery` | `openobserve.io/notify-on-recovery` | `"true"` / `"false"` | notify once on recovery (OpenObserve v1.1.0+) |
| `openobserve_priority` | `openobserve.io/priority` | `"1"` to `"5"` | priority, over the severity mapping |

Annotation values must be strings, so quote booleans and numbers. Keys are
matched without regard to case.

Each setting is resolved in this order, the last one present winning:

1. the binding's `defaults` (or the group `interval` and `severity` label);
2. the rule's annotation;
3. the binding's `overrides[]` entry for the alert.

The platform can therefore still force a value with `overrides[]`, or set
`ruleAnnotations: Ignore` on the binding to skip these annotations entirely,
without warnings.

Use the `openobserve_` names: Prometheus's default name validation rejects
annotation names containing `.`, `/` or `-`, which makes the whole rule file
invalid.

## Differences from Prometheus

- Evaluation looks back over `defaults.period` (1 minute by default), not at a
  single instant.
- A series that stops matching recovers after 3 evaluations, not the next one.
- Series whose value is `NaN` or `±Inf` don't fire.
- A rule with no metric of its own, such as `vector(1)`, is attached to an
  existing metrics stream. The notification variable `{stream_name}` shows that
  stream.
- The alert threshold shown in the UI, and in `{alert_threshold}`, is
  `-1.797…e308`. That is how "every returned series fires" is expressed today.
