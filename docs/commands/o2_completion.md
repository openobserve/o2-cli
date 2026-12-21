---
page_title: "o2 completion"
description: |-
  Generate the autocompletion script for the specified shell
---

## o2 completion

Generate the autocompletion script for the specified shell

### Synopsis

Generate the autocompletion script for o2 for the specified shell.
See each sub-command's help for details on how to use the generated script.


### Options

```
  -h, --help   help for completion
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
* [o2 completion bash](o2_completion_bash.md)	 - Generate the autocompletion script for bash
* [o2 completion fish](o2_completion_fish.md)	 - Generate the autocompletion script for fish
* [o2 completion powershell](o2_completion_powershell.md)	 - Generate the autocompletion script for powershell
* [o2 completion zsh](o2_completion_zsh.md)	 - Generate the autocompletion script for zsh

