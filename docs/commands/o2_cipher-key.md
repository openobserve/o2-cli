---
page_title: "o2 cipher-key"
description: |-
  Manage the keys encryption functions use (Enterprise)
---

## o2 cipher-key

Manage the keys encryption functions use (Enterprise)

### Synopsis

Manage the keys encryption functions use to encrypt and decrypt fields.
A key's name is its ID. Key material is read only from a file (--key-file) or
stdin (--key-stdin), never from a flag, and list and get replace every secret
field with [redacted]: the server's own mask shows part of the value.

It needs OpenObserve Enterprise; releases that have the O2_CIPHER_KEYS_ENABLED
setting serve cipher keys only when it is true, and otherwise the command says
the feature is switched off. Cipher keys are never exported.

### Options

```
  -h, --help   help for cipher-key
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
* [o2 cipher-key create](o2_cipher-key_create.md)	 - Create a cipher key from key material in a file or on stdin
* [o2 cipher-key delete](o2_cipher-key_delete.md)	 - Delete a cipher key; data encrypted with it can no longer be decrypted
* [o2 cipher-key get](o2_cipher-key_get.md)	 - Show a cipher key, with every secret redacted
* [o2 cipher-key list](o2_cipher-key_list.md)	 - List cipher keys, with every secret redacted
* [o2 cipher-key update](o2_cipher-key_update.md)	 - Replace a cipher key's material or definition

