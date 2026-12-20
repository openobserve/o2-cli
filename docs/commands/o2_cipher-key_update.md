---
page_title: "o2 cipher-key update"
description: |-
  Replace a cipher key's material or definition
---

## o2 cipher-key update

Replace a cipher key's material or definition

### Synopsis

Replace a cipher key's material or definition; the name cannot change. Data
encrypted with the old material cannot be decrypted with the new one.

```
o2 cipher-key update <name> [flags]
```

### Examples

```
  o2 cipher-key update app_key --key-file new-key.b64 --yes
  o2 cipher-key update vault_key --definition akeyless.json --yes
```

### Options

```
      --algorithm string    with --mechanism simple: the algorithm (default "aes-256-siv")
      --definition string   JSON or YAML file of the whole key definition (mechanism and store), such as an Akeyless store
  -h, --help                help for update
      --key-file string     file holding the key material of a local key
      --key-stdin           read the key material of a local key from stdin
      --mechanism string    with key material: simple or tink_keyset (default "simple")
      --yes                 confirm writing the cipher key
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

* [o2 cipher-key](o2_cipher-key.md)	 - Manage the keys encryption functions use (Enterprise)

