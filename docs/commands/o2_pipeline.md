---
page_title: "o2 pipeline"
description: |-
  Manage OpenObserve pipelines
---

## o2 pipeline

Manage OpenObserve pipelines

### Synopsis

Create, update, delete, pause and resume OpenObserve pipelines.

Pipeline names are matched without regard to case, because the server stores
them in lower case.

### Examples

```
  o2 pipeline list                    # List all pipelines
  o2 pipeline create -f pipeline.yaml # Create from file
  o2 pipeline pause my-pipeline       # Pause pipeline
  o2 pipeline resume my-pipeline      # Resume pipeline
  o2 pipeline delete my-pipeline      # Delete pipeline
```

### Options

```
  -h, --help   help for pipeline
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
* [o2 pipeline create](o2_pipeline_create.md)	 - Create a new pipeline
* [o2 pipeline delete](o2_pipeline_delete.md)	 - Delete a pipeline (by name or from file)
* [o2 pipeline get](o2_pipeline_get.md)	 - Get a pipeline by name
* [o2 pipeline list](o2_pipeline_list.md)	 - List pipelines
* [o2 pipeline pause](o2_pipeline_pause.md)	 - Pause a pipeline
* [o2 pipeline resume](o2_pipeline_resume.md)	 - Resume a paused pipeline
* [o2 pipeline update](o2_pipeline_update.md)	 - Update a pipeline (name optional if in file)

