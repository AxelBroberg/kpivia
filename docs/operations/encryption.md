# Encryption of stored secrets

Kpivia encrypts the secrets it keeps in its metadata database (data source credentials, OIDC client secrets, TOTP seeds, SMTP and webhook secrets) itself, independent of any disk or volume encryption. Passwords are not encrypted but hashed with Argon2id, and API tokens and recovery codes are stored as SHA-256 hashes; neither needs the keys described here.

## How it works

Envelope encryption with AES-256-GCM (`internal/crypto`):

1. Each stored value gets its own random 256-bit data encryption key (DEK).
2. The value is encrypted with the DEK and bound to its context (for example the row ID and column), so a ciphertext copied to another row does not decrypt.
3. The DEK is wrapped with a key encryption key (KEK) and stored next to the ciphertext together with the KEK's ID.

KEKs never touch the database. They come from the operator's keyring (below) or from an external key service: HashiCorp Vault Transit, AWS KMS, Azure Key Vault or GCP Cloud KMS (see [External key services](#external-key-services)).

## Configuring the keyring

`kpivia serve` refuses to start without a keyring. Set exactly one of:

| Variable | Value |
|---|---|
| `KPIVIA_ENCRYPTION_KEYS` | Entries `id:base64key`, separated by commas. |
| `KPIVIA_ENCRYPTION_KEYS_FILE` | Path to a file with one `id:base64key` per line; blank lines and lines starting with `#` are ignored. Prefer this with Docker or Kubernetes secrets. |

The **first** entry is the active key used to encrypt new values; further entries are only used to decrypt. Key IDs are 1 to 64 characters from `A-Z a-z 0-9 . _ -`. Keys are 32 random bytes in base64.

Create an entry:

```sh
kpivia keys generate            # e.g. k20261215T120000Z:3q2+7w...
kpivia keys generate -id prod-1
```

Store the keyring like any other high-value secret (secret manager, `chmod 600` file readable only by the Kpivia user) and back it up separately from database backups: **a database backup cannot be decrypted without the keyring, and a lost keyring cannot be recovered.**

`make dev` uses a fixed, publicly known development key (`dev-insecure`). Never use it with real data.

## Rotating the key encryption key

Rotation re-wraps the per-value DEKs; the data itself is not re-encrypted, so it is fast and safe to run while Kpivia serves traffic.

1. Generate a new entry and put it **first** in the keyring, keeping the old one after it.
2. Restart (or roll) all Kpivia replicas so that new values use the new key.
3. Run `kpivia keys rotate` (with the same `KPIVIA_DATABASE_URL` and keyring). Use `-dry-run` to see how many values would change. The command is idempotent and can be re-run after an interruption; it updates each value with a compare-and-swap so concurrent writes are never lost.
4. Remove the old entry from the keyring and restart again.

If a key may have been compromised, rotate immediately and also rotate the secrets it protected (data source passwords, OIDC client secrets; for TOTP seeds, users remove and set up their authenticator app again), since an attacker with an old database copy and the old key can still read them.

## External key services

With an external provider the KEK never leaves the key service: Kpivia sends only the 32-byte data key of a stored value to be wrapped or unwrapped, and the service's own audit log shows each use. Set `KPIVIA_ENCRYPTION_PROVIDERS` to a JSON array. Each entry has an `id` (stored with every ciphertext, same rules as keyring IDs) and a `type`. The **first** entry is active; further entries and the keyring, if you also set one, only decrypt. Secrets are never given inline: tokens and client secrets are read from files on every use, so renewed tokens are picked up.

| `type` | Fields | Authentication |
|---|---|---|
| `vault` | `address` (https), `key`, `token_file`; optional `mount` (default `transit`), `namespace` | Vault token in `token_file`, for example renewed by Vault Agent. Also works with OpenBao. |
| `awskms` | `key_arn` (key ID, ARN or alias), `region`; optional `endpoint` | AWS default credential chain (environment, shared config, IRSA, instance or task role). Encrypt and Decrypt on the key with encryption context `kpivia=dek-v1`. |
| `azurekv` | `vault_url`, `key` (RSA key with wrapKey/unwrapKey, RSA-OAEP-256); optional `tenant_id`, `client_id`, `client_secret_file` | Client secret when `client_secret_file` is set, otherwise the host's managed identity. |
| `gcpkms` | `key_name` (`projects/P/locations/L/keyRings/R/cryptoKeys/K`); optional `credentials_file` | Service account key file, otherwise the metadata server (workload identity). |

```sh
export KPIVIA_ENCRYPTION_PROVIDERS='[{"id":"vault-2026","type":"vault","address":"https://vault.example.com:8200","key":"kpivia","token_file":"/run/secrets/vault-token"}]'
```

`kpivia serve` and `kpivia keys rotate` check the configuration at start, and a failing key service surfaces as an error on the operation that needed it, never as a plaintext fallback. Grant the Kpivia identity only wrap/unwrap (encrypt/decrypt) on the one key, nothing else.

### Moving to a key service and rotating

Rotation works the same for every provider:

1. Add a new entry **first**, with a new `id`. For a new key, name the new key; to move to a key you rotated at the service, reuse the same key under a new `id`. Keep the old entry (or the keyring) after it.
2. Restart all replicas, then run `kpivia keys rotate`. Every data key is unwrapped by the old entry and wrapped by the new one; the sealed data is untouched.
3. Remove the old entry and restart.

Rotating the key inside Vault, AWS KMS or GCP KMS itself needs no Kpivia change: those services unwrap with older key versions. Azure Key Vault versions are stored with each wrapped key, so older versions keep working too. Run step 1 to 3 when you want existing data keys re-wrapped under the newest version.

Not covered yet: external references for data source credentials (reading a database password from the secret store at connect time instead of storing it encrypted in Kpivia).
