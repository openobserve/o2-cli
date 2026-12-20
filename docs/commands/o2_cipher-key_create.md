---
page_title: "o2 cipher-key create"
description: |-
  Create a cipher key from key material in a file or on stdin
---

## o2 cipher-key create

Create a cipher key from key material in a file or on stdin

### Synopsis

Create a cipher key. With --key-file or --key-stdin the key material is stored
locally in OpenObserve: base64 key material for --mechanism simple (default,
with --algorithm aes-256-siv), or a Tink keyset for --mechanism tink_keyset.
With --definition the file holds the whole definition, mechanism and store,
for example an Akeyless store with its access ID and key; keep that file
private.

The server encrypts a test string with the key before saving it, so material
that does not suit the mechanism is refused and nothing is saved.

```
o2 cipher-key create <name> [flags]
```

### Examples

```
  o2 cipher-key create app_key --key-file key.b64 --yes
  openssl rand -base64 64 | tr -d '\n' | o2 cipher-key create app_key --key-stdin --yes
  o2 cipher-key create vault_key --definition akeyless.json --yes
```

### Options

```
      --algorithm string    with --mechanism simple: the algorithm (default "aes-256-siv")
      --definition string   JSON or YAML file of the whole key definition (mechanism and store), such as an Akeyless store
  -h, --help                help for create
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

