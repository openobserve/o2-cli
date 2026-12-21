---
page_title: "o2 fleet config get"
description: |-
  Show a configuration, or with --yaml the YAML of its latest version
---

## o2 fleet config get

Show a configuration, or with --yaml the YAML of its latest version

### Synopsis

Show a collector configuration, or with --yaml the YAML of its latest version
(the draft when none is published). Credentials in the YAML, such as values of
keys naming a password, token, secret or API key, Datadog api.key, inline TLS
keys, and Authorization or -key headers, are shown as REDACTED_BY_O2_EXPORT unless --show-secrets is given;
${env:...} and ${file:...} references are shown as they are. Every document of multi-document YAML is
redacted. Redaction is classification-based: a custom component's credential
under a name the classifiers do not recognise is shown as it is, so review the
output before sharing it.

```
o2 fleet config get <id> [flags]
```

### Examples

```
  o2 fleet config get edge-otel
  o2 fleet config get edge-otel --yaml > edge-otel.yaml
  o2 fleet config get edge-otel --yaml --show-secrets > edge-otel.yaml
```

### Options

```
  -h, --help           help for get
      --show-secrets   print credentials in the YAML as stored instead of REDACTED_BY_O2_EXPORT
      --yaml           print the YAML of the latest version, or of the draft when none is published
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

* [o2 fleet config](o2_fleet_config.md)	 - Manage collector configurations and their published versions

