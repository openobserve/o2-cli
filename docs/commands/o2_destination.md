---
page_title: "o2 destination"
description: |-
  Manage OpenObserve destinations
---

## o2 destination

Manage OpenObserve destinations

### Synopsis

Create, update, delete, and query OpenObserve destinations.

create and update do not resolve a Destination's headersFrom and refuse a file,
CRD YAML or raw API JSON, that has it in any spelling, or that mentions it and
has a document that does not parse; convert it to a Destination CRD with its
Secret documents, and 'o2 apply -f FILE --crd' resolves it.

### Examples

```
  o2 destination list                      # List all destinations
  o2 dest create -f destination.yaml       # Create from file
  o2 dest get my-destination               # Get specific destination
  o2 dest delete my-destination            # Delete destination
```

### Options

```
  -h, --help   help for destination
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
* [o2 destination create](o2_destination_create.md)	 - Create a new destination
* [o2 destination delete](o2_destination_delete.md)	 - Delete a destination (by name or from file)
* [o2 destination get](o2_destination_get.md)	 - Get a destination by name
* [o2 destination list](o2_destination_list.md)	 - List destinations
* [o2 destination update](o2_destination_update.md)	 - Update a destination (name optional if in file)

