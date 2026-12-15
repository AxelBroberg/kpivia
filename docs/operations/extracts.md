# Extracts

Extracts are scheduled copies of source data in embedded DuckDB (ADR-0010). This page documents the storage layer; refresh, routing and sizing guidance are added with the issues that deliver them (#135, #137, #140).

Extracts need the cgo build with DuckDB. Builds without it report `extracts require a cgo build with DuckDB; queries run live` and every query runs live.

## Storage

Each refresh builds a new generation, a single DuckDB file `<uuid>.duckdb` in `KPIVIA_EXTRACTS_DIR` (directory mode `0700`, files `0600`, opened through `os.Root`). A generation becomes visible only when it is promoted, which is one atomic Postgres update, and it is never modified afterwards. The previous generation is retired and destroyed after `KPIVIA_EXTRACTS_GRACE`: first its wrapped key is deleted (cryptographic erasure), then the files. A periodic sweep also abandons staging generations nobody promoted and removes orphaned files.

The directory must be on a local volume (single replica) or a shared ReadWriteMany volume. Do not put it on a network file system without working file locking.

## Settings

| Variable | Default | Meaning |
| --- | --- | --- |
| `KPIVIA_EXTRACTS_DIR` | unset | Absolute path of the generation files. Unset disables extracts. |
| `KPIVIA_EXTRACTS_QUOTA_MB` | `10240` | Size limit of all live generations together, staging reservations included. |
| `KPIVIA_EXTRACTS_MAX_EXTRACT_MB` | `2048` | Size limit of one extract's generations together (serving, building and in grace). |
| `KPIVIA_EXTRACTS_MEMORY_LIMIT_MB` | `1024` | DuckDB memory limit per build or read instance. Spills go to `<dir>/tmp`. |
| `KPIVIA_EXTRACTS_THREADS` | `4` | DuckDB threads per instance. |
| `KPIVIA_EXTRACTS_MIN_FREE_MB` | `1024` | Free disk space that must remain after a reservation. |
| `KPIVIA_EXTRACTS_GRACE` | `10m` | How long a retired generation stays readable. |
| `KPIVIA_EXTRACTS_ENCRYPTION` | `required` | `required`, `mbedtls` or `volume`; see below. |
| `KPIVIA_EXTRACTS_EXTENSION_DIR` | unset (image: `/usr/local/lib/kpivia/duckdb-extensions`) | Directory of bundled DuckDB extensions. Nothing is downloaded at runtime. |

A refresh is refused before it starts when its estimated size does not fit a quota or the free-disk guard. DuckDB instances are locked down after attaching the generation: no external file or network access, no configuration or extension changes.

## Encryption

Every generation has its own random 256-bit key, wrapped by the key ring (`KPIVIA_ENCRYPTION_KEYS`) and bound to the generation id. Modes:

- `required`: native DuckDB encryption using OpenSSL, provided by the `httpfs` extension. The container image bundles `httpfs` for its DuckDB version and sets `KPIVIA_EXTRACTS_EXTENSION_DIR`, so Compose, Helm and air-gapped installs need no extra step. For other installs place `<dir>/<duckdb version>/<platform>/httpfs.duckdb_extension` in the extension directory. The server refuses to start if it cannot be loaded, naming the directory. Check a deployment with `kpivia extracts check`.
- `mbedtls`: native encryption with DuckDB's built-in mbedTLS, which DuckDB does not consider hardened against side channels. Choose it explicitly if you cannot install `httpfs`.
- `volume`: files are not encrypted by Kpivia. Use only on an encrypted volume. Retirement deletes the files but there is no cryptographic erasure, so volume snapshots and backups keep the data until they expire.

Extract contents and keys are never logged. Audit events (`extract.generation.create`, `.promote`, `.retire`, `.abort`, `.destroy`) carry ids and sizes only.
