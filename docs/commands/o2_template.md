---
page_title: "o2 template"
description: |-
  Manage OpenObserve alert templates
---

## o2 template

Manage OpenObserve alert templates

### Synopsis

Create, update, delete, and query OpenObserve alert templates.

### Examples

```
  o2 template list                      # List all templates
  o2 template create -f template.yaml   # Create from file
  o2 template get my-template           # Get specific template
  o2 template delete my-template        # Delete template
```

### Options

```
  -h, --help   help for template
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
* [o2 template create](o2_template_create.md)	 - Create a new alert template
* [o2 template delete](o2_template_delete.md)	 - Delete a template (by name or from file)
* [o2 template get](o2_template_get.md)	 - Get a template by name
* [o2 template list](o2_template_list.md)	 - List alert templates
* [o2 template update](o2_template_update.md)	 - Update a template (name is optional if in file)

