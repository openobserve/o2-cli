---
page_title: "o2 promrule render"
description: |-
  Print the OpenObserve alert payloads a PrometheusRuleBinding would apply
---

## o2 promrule render

Print the OpenObserve alert payloads a PrometheusRuleBinding would apply

### Synopsis

Translate PrometheusRule objects (or a plain Prometheus rules file) exactly as the
operator's PrometheusRuleBinding controller does, and print one JSON payload per
alerting rule, followed by every translation warning. Nothing is sent to OpenObserve.

The JSON has one entry per alerting rule (rule, group, alert, key, folder,
payload, warnings), plus failures, group-level warnings and
recording_rules_skipped. The stream shows as "<resolved at apply>" because it
depends on the streams in the target organization.

```
o2 promrule render [flags]
```

### Examples

```
  o2 promrule render -f rules.yaml --binding binding.yaml
  o2 promrule render -f rules.yaml
```

### Options

```
      --binding string   PrometheusRuleBinding YAML supplying destinations, folder and defaults
  -f, --file string      PrometheusRule YAML (multi-document) or a Prometheus rules file
  -h, --help             help for render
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

* [o2 promrule](o2_promrule.md)	 - Work with Prometheus alerting rules and PrometheusRuleBindings

