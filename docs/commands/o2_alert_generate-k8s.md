---
page_title: "o2 alert generate-k8s"
description: |-
  Generate OpenObserveAlert CRD manifests from Prometheus alerting rules
---

## o2 alert generate-k8s

Generate OpenObserveAlert CRD manifests from Prometheus alerting rules

### Synopsis

Convert Prometheus alerting rules into Kubernetes OpenObserveAlert CRD YAML
manifests that can be applied with kubectl. Reads rules from a local file,
a live Prometheus instance, or both.

Recording rules are skipped. The stream is the first metric name in the
expression, or --stream; a rule with neither is skipped with a warning.
Resource names are lower-cased, with other characters replaced by '-' and cut
to 63 characters; rules whose names still collide (Disk_Full and disk_full)
get -2, -3, ... suffixes. A rule name used more than once is one OpenObserve
alert, so its documents share a resource name and a warning says so. The
output is multi-document YAML.

```
o2 alert generate-k8s [flags]
```

### Examples

```
  o2 alert generate-k8s -f rules.yaml --destination my-slack --config-ref openobserve-account
  o2 alert generate-k8s --prometheus-url http://prometheus:9090 --destination my-slack --config-ref openobserve-account
  o2 alert generate-k8s -f rules.yaml --destination my-slack --config-ref openobserve-account | kubectl apply -f -
```

### Options

```
      --config-ref string         name of the OpenObserveConfig resource to reference (default "openobserve-account")
      --destination stringArray   destination name for notifications (required, repeatable)
  -f, --file string               Prometheus rules YAML file
      --folder string             folderName in the CRD spec (default "default")
  -h, --help                      help for generate-k8s
      --namespace string          Kubernetes namespace for the generated resources (default "o2operator")
      --org string                OpenObserve organization (uses ConfigRef default if not set)
      --output-file string        write output to file instead of stdout
      --prometheus-url string     Prometheus base URL (e.g. http://prometheus:9090)
      --stream string             stream name (auto-detected from PromQL if not set)
```

### Options inherited from parent commands

```
      --config string     config file (default is $HOME/.o2/config.yaml)
      --max-retries int   times a request refused by the server's rate limit (HTTP 429) is sent again, 0 to 100 (env: OPENOBSERVE_MAX_RETRIES) (default 5)
      --max-rps int       most API requests started per second, 0 for no bound (env: OPENOBSERVE_MAX_REQUESTS_PER_SECOND; default 10)
  -o, --output string     output format (table|json|yaml|wide; get commands also take crd, an operator CRD) (default "table")
      --profile string    use a specific profile (env: O2_PROFILE) (default "default")
      --read-only         send only GET and HEAD requests; any other fails before it is sent, including POST-based reads such as function test (env: OPENOBSERVE_READ_ONLY)
```

### SEE ALSO

* [o2 alert](o2_alert.md)	 - Manage OpenObserve alerts

