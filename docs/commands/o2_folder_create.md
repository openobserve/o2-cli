---
page_title: "o2 folder create"
description: |-
  Create a new folder
---

## o2 folder create

Create a new folder

### Synopsis

Create a folder by name, or from a Folder CRD file with -f and --crd (as
'o2 export' writes it). A file may hold several folders; one that already
exists is an error, so use 'o2 apply' to create or update.

```
o2 folder create [folder-name] [flags]
```

### Examples

```
  o2 folder create Production --type dashboards --description "Prod dashboards"
  o2 folder create -f folder.yaml --crd
```

### Options

```
      --crd                  read --file as Kubernetes CRD YAML
  -d, --description string   folder description
  -f, --file string          Folder CRD file to create the folders of, instead of a name (needs --crd)
  -h, --help                 help for create
  -t, --type string          folder type (alerts, dashboards, reports, synthetics, workflows, prompts, downtimes) (default "alerts")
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

* [o2 folder](o2_folder.md)	 - Manage OpenObserve folders

