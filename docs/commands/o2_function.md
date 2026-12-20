---
page_title: "o2 function"
description: |-
  Manage OpenObserve functions
---

## o2 function

Manage OpenObserve functions

### Synopsis

Create, update, delete, and test OpenObserve VRL functions.

### Examples

```
  o2 function list                                        # List all functions
  o2 function create -f function.yaml                     # Create from file
  o2 function get my-function                             # Get specific function
  o2 function test my-function --test-file events.json    # Run it against sample events
  o2 function delete my-function                          # Delete function
```

### Options

```
  -h, --help   help for function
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
* [o2 function create](o2_function_create.md)	 - Create a new function
* [o2 function delete](o2_function_delete.md)	 - Delete a function (by name or from file)
* [o2 function get](o2_function_get.md)	 - Get a function by name
* [o2 function list](o2_function_list.md)	 - List functions
* [o2 function test](o2_function_test.md)	 - Run a saved function against sample events
* [o2 function update](o2_function_update.md)	 - Update a function (name optional if in file)

