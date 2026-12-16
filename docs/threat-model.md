# Threat model

A living document, reviewed with each phase. The summary table is in [security-compliance.md](security-compliance.md) §2. This page holds the per-component analyses that are too long for the summary. Method: STRIDE per component, with the trust boundary drawn where data crosses a process, a privilege or a storage medium.

## Extracts (ADR-0010)

An extract is a scheduled copy of a source table or semantic model in an embedded DuckDB file. It is a **second, unfiltered copy of source data** that lives on the Kpivia host, so it must be at least as well protected as the source and must obey the same policies and retention.

### Assets

- The rows of every extract (may include personal data and special-category data).
- The per-generation data keys and the key-encryption keys that wrap them (see [encryption.md](operations/encryption.md)).
- The extract definitions (a filter or column list reveals what the operator considers sensitive).

### Trust boundaries and actors

| Actor | Can | Must not |
|---|---|---|
| Analyst or viewer | Query a data source through the semantic layer, read the freshness of a result | See rows or columns their policies deny; learn that an extract exists beyond the freshness note; read the files |
| Data source manager (`extracts.manage` and manage access to the source) | Define, refresh, pause, purge and erase extracts | Define an extract on a source they cannot manage |
| Administrator | Same, everywhere | Read extract contents other than through queries; read keys |
| Host user or backup operator | Read the extracts directory and volume snapshots | Read extract data without the key (it is encrypted per generation) |
| Another process on the host | Try to read or replace files | Succeed: files are mode 0600 in a 0700 directory opened through `os.Root` |

### Threats and controls

| STRIDE | Threat | Controls | Verified by |
|---|---|---|---|
| Information disclosure | A user reads rows or columns an extract holds but their policy denies | The extract stores unfiltered rows and the semantic compiler is still the only enforcement point: a routed query is compiled for DuckDB with the caller's row policies, column masks and denials, exactly as for the live source. Per-policy extracts were rejected as combinatorially large. | Differential tests: 33 queries x 4 principals x all policy types give the same rows from the extract and from PostgreSQL (`internal/extract/route`) |
| Information disclosure | A column denied to everyone ends up in the copy | Columns that a deny policy without groups and without exemptions covers are never read from the source. The generation records the columns it holds, and a query that needs another column runs live. | `TestColumnsDeniedToEveryoneAreNeverExtracted`, `TestColumnsDeniedToEveryoneRunLiveAndTheRestStaysInTheExtract` |
| Information disclosure | Cached results cross extract generations | The result-cache key contains the generation, so a refresh never serves older cached rows | `TestCacheNeverCrossesGenerations` |
| Information disclosure | Raw SQL reads the extract and bypasses policies | Raw SQL always runs on the source. Routing applies only to semantic queries, which the compiler constrains. | Planner tests |
| Information disclosure | The files are read from disk, from a snapshot or from a backup | DuckDB native encryption with a key per generation, wrapped by `internal/crypto` (AES-256-GCM, key IDs, rotation). The `required` mode fails closed when native encryption is not available. Files are 0600 in a 0700 directory. | `required_test.go`, `TestFilesAreEncrypted` |
| Information disclosure | A deleted extract survives in backups or on wear-levelled flash | **Cryptographic erasure**: retiring a generation deletes its wrapped key first, then the file. Without the key a copy of the file is noise. In `volume` mode (explicit opt-out) there is no cryptographic erasure and backups keep the data until they expire. | `TestSweepDestroysKeyAndFileAfterGrace`, `TestPurgeDestroysEverythingNow` |
| Information disclosure | Data of an erased data subject lingers in an extract | The erasure hook (`Service.Erase`, `POST /api/v1/extracts/erase`) stops the affected extracts from serving at once, queues a full refresh and destroys the old generations without a grace period once the new one is promoted. | `TestErasureReplacesDataAndDestroysOldGenerations` |
| Information disclosure | Stale or unused copies of personal data stay forever | Idle retention per extract (`idleRetentionDays`: data is destroyed and the extract paused) and an absolute limit (`KPIVIA_EXTRACTS_MAX_AGE`, default 90 days) that retires a generation even if refreshes keep failing | `TestIdleExtractsAreEmptiedAndPaused`, `TestOldGenerationsAreRetiredAtTheAbsoluteLimit` |
| Information disclosure | DuckDB reads other files or the network (`read_csv`, `ATTACH`, `httpfs`) | After the generation is attached, the instance is locked down: external access off, configuration locked, extension directory fixed, autoload and autoinstall off. Generations are attached read-only for queries. | Store tests |
| Tampering | A user changes or replaces extract data | Only the pipeline writes, into a staging generation that readers never see; promotion is an atomic pointer move in PostgreSQL. Query-time instances are read-only. | `TestStagingIsNeverReadable` |
| Tampering | A malicious filter or column list runs unsafe SQL at the source | Identifiers are quoted through the source dialect. The filter is a predicate that only managers of the source can set, and it runs read-only with the source's own limits. | Refresh tests |
| Repudiation | Nobody can tell who created, refreshed or removed an extract, or which queries it served | Audit events for create, update, pause, resume, refresh request, success, failure and cancel, promote, retire, destroy, purge, erase, retention and mode changes. Every `query.execute` event records `servedFrom` (`source` or `extract`), the extract and the generation. | Audit assertions in the tests |
| Denial of service | An extract fills the disk or starves the host | Global and per-extract byte quotas, a row limit, a free-disk guard that refuses a refresh before it starts, DuckDB memory and thread limits | `TestQuotaAndDiskGuardsRefuseBeforeStart` |
| Denial of service | A refresh overloads the source | Read-only bulk query through the source connection pool and its concurrency slots, one concurrent refresh per source by default (cross-process advisory lock), row-rate limit, maintenance windows, jitter, backoff on failure | Refresh tests |
| Elevation of privilege | Someone without rights manages or erases extracts | `extracts.manage` plus manage access to the data source for every write; reads need view access; denied reads look like not found | Authorisation tests, `TestErasureNeedsManageRights` |

### Residual risks

- **Dialect drift.** A query can return a different value from DuckDB than from the source (for example a float where PostgreSQL returns a decimal). The differential suite pins the known cases and the planner declines anything it is unsure of (raw SQL expressions, several models, metrics across models). Add a case to the suite when you find a difference.
- **Staleness is a feature.** A result from an extract can be older than the source by design. The freshness is part of every result and `auto` mode never serves an extract older than its maximum staleness.
- **Administrators can bypass policies on the source** (the `Unrestricted` principal). They cannot read a column from an extract that was never extracted, so such queries run on the source, as they always did.
- **Backups of the extracts volume** keep encrypted files; destroying the key is what makes them unreadable, and the keys live in PostgreSQL. Back up and restore PostgreSQL and the volume consistently, and treat a restore as bringing old generations back (see the GDPR runbook).

## Input tables (ADR-0021)

Input tables are the first place where Kpivia users write data. The rows live in Kpivia's database and may hold personal data typed in by users.

| Threat | Mitigation |
| --- | --- |
| Editing rows or tables one may not (IDOR, privilege escalation) | Permission (`input.*`) and per-table grant both required; tables one cannot see are 404; write scope `own` limits editors to their rows; schema, grants, history and erasure need `manage`; tests for every level |
| Changing a restricted column (approval flag) as an editor | Restricted columns are hidden from and refused to non-managers; an editor's update keeps the stored value |
| Lost updates when two people edit | Row and table versions; stale writes are 409; rows are locked while changed |
| Invalid or hostile values (oversized, wrong type, regex abuse) | Server-side typed validation, row size cap, RE2 patterns (linear time) with length caps; values are bound parameters, never SQL text |
| Tampering with the record of changes | History is written in the same transaction as the change and is append-only (trigger); audit events hash-chained |
| Personal data lingering in history or audit | Audit events hold identifiers and column names only; personal columns are removed from rows and history by the erasure endpoint; per-table retention purges history |
| Writing to a customer's database through Kpivia | Not possible: the module cannot import data source code (depguard) and Kpivia holds no write credentials |
| Exfiltration of input data around the policies | Rows are readable only through this API's grants and scopes; the semantic exposure (where ADR-0007 policies apply) is a later change, so no other path exists |

## Microsoft 365 embedding (ADR-0022)

Kpivia pages run inside iframes of SharePoint and Teams, and viewers are identified by Entra ID tokens that the host page obtains and passes on.

### Assets

- The data behind the embedded dashboards, as limited by each viewer's roles and row and column policies.
- Entra ID access tokens for Kpivia's API, and the short-lived embed sessions exchanged for them.

### Threats and controls

| STRIDE | Threat | Controls | Verified by |
|---|---|---|---|
| Spoofing, tampering | Another site frames Kpivia to trick people into clicking (clickjacking) | Only `/embed/**` can be framed, only by operator-listed https origins (no wildcard-everything, validated at startup); every other route keeps `frame-ancestors 'none'` and `X-Frame-Options: DENY`; embed pages hold no cookies, so a framed click has no ambient authority | `TestSecurityHeadersEmbedFrameAncestors`, `TestValidateFrameAncestor` |
| Elevation of privilege | The allow-list is widened to arbitrary sites | Set by environment variable, not through the UI or API; `*`, `'self'`, schemes and paths are refused | `TestValidateFrameAncestor` |
