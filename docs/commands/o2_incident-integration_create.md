---
page_title: "o2 incident-integration create"
description: |-
  Create an incident integration and receive its token
---

## o2 incident-integration create

Create an incident integration and receive its token

### Synopsis

Create an incident integration. The ID and the path senders post to are
printed, with the token left out of the path. The token itself is withheld
unless --show-token prints it on stdout or --token-file writes it with mode
0600; an existing file is replaced only with --force. A withheld token can be
replaced later with 'o2 incident-integration rotate'.

```
o2 incident-integration create [flags]
```

### Examples

```
  o2 incident-integration create --name grafana-prod --source-type grafana --token-file ./grafana.token
  o2 incident-integration create --name am --source-type alertmanager --destination oncall-hook --show-token
```

### Options

```
      --config-file string    JSON object of the integration's settings
      --destination strings   alert destination notified when this source's alerts open or join an incident, repeatable
      --disabled              create it switched off, refusing alerts until enabled
      --force                 with --token-file: overwrite an existing file
  -h, --help                  help for create
      --id-file string        write the new integration's ID to this new file as soon as OpenObserve confirms the create, before any later step
      --name string           integration name, unique in the organization and not default (required)
      --show-token            print the token on stdout; it is a credential, keep it out of logs
      --source-type string    auto, grafana, alertmanager or generic (default "auto")
      --token-file string     write the token to this file with mode 0600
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

* [o2 incident-integration](o2_incident-integration.md)	 - Manage incident integrations, the endpoints external alert sources post to (Enterprise)

