# Encryption of stored secrets

Kpivia encrypts the secrets it keeps in its metadata database (data source credentials, OIDC client secrets, TOTP seeds, SMTP and webhook secrets) itself, independent of any disk or volume encryption. Passwords are not encrypted but hashed with Argon2id, and API tokens and recovery codes are stored as SHA-256 hashes; neither needs the keys described here.

## How it works

Envelope encryption with AES-256-GCM (`internal/crypto`):

1. Each stored value gets its own random 256-bit data encryption key (DEK).
2. The value is encrypted with the DEK and bound to its context (for example the row ID and column), so a ciphertext copied to another row does not decrypt.
3. The DEK is wrapped with a key encryption key (KEK) and stored next to the ciphertext together with the KEK's ID.

KEKs never touch the database. They come from the operator's keyring (below). Vault Transit and cloud KMS (AWS, Azure, GCP) providers are planned and will plug into the same interface.

## Configuring the keyring

`kpivia serve` refuses to start without a keyring. Set exactly one of:

| Variable                      | Value                                                                                                                                                |
| ----------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------- |
| `KPIVIA_ENCRYPTION_KEYS`      | Entries `id:base64key`, separated by commas.                                                                                                         |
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
