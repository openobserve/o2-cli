---
page_title: "o2 incident-integration"
description: |-
  Manage incident integrations, the endpoints external alert sources post to (Enterprise)
---

## o2 incident-integration

Manage incident integrations, the endpoints external alert sources post to (Enterprise)

### Synopsis

Manage incident integrations: endpoints that Grafana, Alertmanager and other
sources post alerts to, which open or join incidents. They need OpenObserve
Enterprise or Cloud with incidents on (O2_INCIDENTS_ENABLED); an open source
server answers that the feature requires Enterprise, and nothing is changed.

An integration's token is a credential: it is never printed unless
--show-token is given, and --token-file writes it with mode 0600. The server
has no read by ID, so list and get read the list, which creates the
organization's built-in "default" integration when it has none; senders reads
one integration without that side effect.

### Options

```
  -h, --help   help for incident-integration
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
* [o2 incident-integration create](o2_incident-integration_create.md)	 - Create an incident integration and receive its token
* [o2 incident-integration delete](o2_incident-integration_delete.md)	 - Delete an incident integration; its token stops working
* [o2 incident-integration disable](o2_incident-integration_disable.md)	 - Refuse alerts sent to an incident integration
* [o2 incident-integration enable](o2_incident-integration_enable.md)	 - Accept alerts sent to an incident integration
* [o2 incident-integration get](o2_incident-integration_get.md)	 - Show an incident integration, without its token
* [o2 incident-integration list](o2_incident-integration_list.md)	 - List incident integrations, without their tokens
* [o2 incident-integration rotate](o2_incident-integration_rotate.md)	 - Issue a new token; the old one stops working at once
* [o2 incident-integration senders](o2_incident-integration_senders.md)	 - List the senders an incident integration has seen
* [o2 incident-integration update](o2_incident-integration_update.md)	 - Set an incident integration's name and destinations

