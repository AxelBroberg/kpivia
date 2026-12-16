# Connecting data sources

Kpivia only ever reads from your databases. Give it a dedicated login with
read-only privileges; Kpivia adds its own protections on top, but the
database's own permissions are the strongest guarantee.

| Engine                     | Connector    | Kpivia's own read-only enforcement                                                                                                                                 | Cancellation                                      |
| -------------------------- | ------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------- |
| PostgreSQL and compatibles | `postgres`   | READ ONLY transaction per query, `default_transaction_read_only`, rollback                                                                                         | cancel request                                    |
| Amazon Redshift            | `redshift`   | READ ONLY transaction per query and rollback (Redshift has no `default_transaction_read_only`)                                                                     | cancel request                                    |
| Snowflake                  | `snowflake`  | statements must be queries (checked by Kpivia); the role's grants are the real protection                                                                          | statement cancelled through the SQL API           |
| Google BigQuery            | `bigquery`   | statements must be queries (checked by Kpivia); IAM roles are the real protection; per query `maximumBytesBilled` cap                                              | job cancelled through the API                     |
| Databricks                 | `databricks` | statements must be queries (checked by Kpivia); Unity Catalog privileges are the real protection                                                                   | statement cancelled through the SQL Statement API |
| Trino, Starburst           | `trino`      | statements must be queries (checked by Kpivia); catalog access control is the real protection                                                                      | query deleted on the coordinator                  |
| Amazon Athena              | `athena`     | statements must be queries (checked by Kpivia); the IAM policy and workgroup are the real protection                                                               | `StopQueryExecution`                              |
| Oracle Database            | `oracle`     | statements must start with SELECT or WITH (checked by Kpivia) and run in a READ ONLY transaction that is rolled back; the account's grants are the real protection | break sent to the server                          |
| MySQL, MariaDB             | `mysql`      | session reset to READ ONLY before every query, READ ONLY transaction, no multi-statements or `LOCAL INFILE`                                                        | `KILL QUERY`                                      |
| SQL Server, Azure SQL      | `mssql`      | none in the engine; every query runs in a transaction that is rolled back                                                                                          | TDS attention                                     |
| ClickHouse                 | `clickhouse` | `readonly = 2` on every query (no writes or DDL, and `readonly` cannot be lowered)                                                                                 | native cancel packet                              |
| DuckDB                     | `duckdb`     | file opened `READ_ONLY`, external access disabled, configuration locked                                                                                            | interrupt                                         |
| SQLite                     | `sqlite`     | file opened `mode=ro` with `query_only`                                                                                                                            | interrupt                                         |
| Uploaded files             | `uploads`    | as DuckDB; only the upload API writes, to a fresh copy                                                                                                             | interrupt                                         |

## Amazon Redshift

Provisioned clusters and Serverless workgroups connect on port 5439 with a
database user and password over TLS (the default verifies the certificate).
IAM and federated sign-in are not supported yet. Introspection reads
`SVV_TABLES`/`SVV_COLUMNS`, so Spectrum external tables appear too. The
connector uses the `redshift` dialect: `DATEADD` for intervals, `MEDIAN`, no
aggregate `FILTER`, `varchar(max)` casts.

Redshift cannot run in CI. Verify manually against a test cluster or
workgroup with a user that may create schemas:

```sh
KPIVIA_TEST_REDSHIFT_URL='postgres://user:pass@host:5439/dev?sslmode=require' \
  go test ./internal/datasource/connectors/redshift -run Conformance -v
```

The test creates and drops its own schema. Never commit credentials.

## Snowflake

Kpivia talks to Snowflake through the SQL API v2 over HTTPS, so it adds no
cloud SDK dependencies. Set the **account identifier** (`myorg-myaccount`)
and **warehouse** options, the database, and the user. Authentication is
either key pair (paste an unencrypted PKCS#8 RSA private key into the
secret `private_key` option, which Kpivia encrypts at rest) or a
programmatic access token entered as the password. Encrypted private keys
are not supported. Every statement carries `TIMEZONE=UTC` and
`WEEK_START=1`, and the connection's statement timeout becomes Snowflake's
own statement timeout. Snowflake has no read-only session, so use a role
with only `USAGE` and `SELECT` (below). The warehouse should have auto
suspend and a resource monitor to cap spend.

Snowflake cannot run in CI. The connector is unit-tested against a fake SQL
API; verify the conformance suite manually with a user that may create
schemas:

```sh
KPIVIA_TEST_SNOWFLAKE_ACCOUNT=myorg-myaccount KPIVIA_TEST_SNOWFLAKE_USER=... \
KPIVIA_TEST_SNOWFLAKE_PRIVATE_KEY="$(cat rsa_key.p8)" KPIVIA_TEST_SNOWFLAKE_WAREHOUSE=... \
KPIVIA_TEST_SNOWFLAKE_DATABASE=... \
  go test ./internal/datasource/connectors/snowflake -run Conformance -v
```

OAuth and external browser sign-in are not supported yet.

## Databricks

Kpivia uses the Databricks SQL Statement Execution API, so it adds no
driver dependency. Set the **host** to the workspace host name (for example
`adb-1234567890123456.7.azuredatabricks.net`), the **database** to the Unity
Catalog catalog, the **password** to a personal access token or OAuth token
of a service principal (stored encrypted) and the `warehouse_id` option to the
SQL warehouse that runs queries; `schema` sets the default schema.
Statements run asynchronously and are cancelled at the source when Kpivia
cancels or times out a query. Bound values are sent as typed statement
parameters (`:p1`, `:p2`), never inlined in the SQL.

Results come back inline as JSON, which Databricks caps at 25 MiB per
statement; larger results fail, so aggregate or `LIMIT` them. The warehouse's
session time zone must be UTC (the default); the `databricks` dialect relies
on it. Databricks has no read-only session: give the service principal CAN
USE on the warehouse and only `USE CATALOG`, `USE SCHEMA` and `SELECT` on the
data.

Databricks cannot run in CI. The connector is unit-tested against a fake
Statement API. There is no automated conformance run; verify manually by
running a Kpivia instance against a test warehouse (connection test,
catalogue sync, a grouped query, cancelling a long query).

## Google BigQuery

Kpivia talks to BigQuery through the REST API, so it adds no Google Cloud
client library dependencies. Set the **database** to the project ID that runs
and bills the queries and paste a service account key (JSON) into the secret
`service_account_json` option, which Kpivia encrypts at rest. Only service
account keys are supported (no user credentials or workload identity yet),
and the key's `token_uri` must be Google's. Optional settings: `dataset`
(default dataset for unqualified tables), `location` (for example `EU`) and
`max_bytes_billed`.

**Cost guard.** Every query job carries `maximumBytesBilled`
(`max_bytes_billed`, 100 GiB by default, `0` for no limit). BigQuery rejects
a query that would bill more before it runs, so a runaway query costs
nothing. The connection's statement timeout becomes the job timeout.
Introspection lists datasets through `datasets.list` and reads each
dataset's `INFORMATION_SCHEMA` views, which bill the 10 MB minimum per query.

BigQuery has no read-only session: grant the service account **BigQuery Job
User** on the billing project and **BigQuery Data Viewer** on the datasets
to read, nothing else. The semantic layer has no `median` for BigQuery (it
has no exact aggregate median).

BigQuery cannot run in CI. The connector is unit-tested against a fake REST
API and token endpoint; verify the conformance suite manually with a service
account that may create datasets (it creates and drops one):

```sh
KPIVIA_TEST_BIGQUERY_PROJECT=my-project KPIVIA_TEST_BIGQUERY_SERVICE_ACCOUNT="$(cat key.json)" \
  go test ./internal/datasource/connectors/bigquery -run Conformance -v
```

The sleep statement of the cancellation test is a large cross join; if
BigQuery refuses it with a resource error instead of running it, raise the
array sizes in `conformance_test.go`.

## Trino and Starburst

Kpivia speaks the Trino client REST protocol directly, so it adds no driver
dependency. Set **host**, **port** (8443 with TLS, 8080 without), the
**database** as the Trino _catalog_ and the **username**; the optional
`schema` option sets the default schema. A password is sent as HTTP basic
authentication and a `access_token` option (secret) as a bearer token
(JWT or OAuth2); both are refused without TLS, like Trino itself.
Bound values are sent as `EXECUTE ... USING` literals of a prepared
statement, so the query text never contains user values. The connection's
statement timeout becomes `query_max_run_time`; cancelling a query, or
closing a result early, deletes the query on the coordinator. Kpivia only
follows `nextUri` paths on the configured host, never the host the
coordinator advertises.

Trino has no read-only session. Kpivia refuses statements that are not
queries, but the real protection is access control: give the user only
`SELECT` on the catalogs to read (file based or Ranger rules, or Starburst
built-in access control) and keep write switches of the connectors off. The
semantic layer has no `median` for Trino (no exact aggregate).

The conformance suite runs in CI against a Trino container with the
in-memory catalog (`make test-integration`), or against your own server with
`KPIVIA_TEST_TRINO_URL=http://host:8080` (it needs a writable `memory`
catalog).

## Amazon Athena

Kpivia talks to Athena through its HTTP API signed with AWS Signature
Version 4, so it adds no AWS SDK dependencies. Set the **region** option,
enter the access key ID as the username and the secret access key as the
password, and set the Athena database (Glue database) as the database. Use
the `workgroup` option to pick a workgroup and `output_location` (`s3://...`)
when the workgroup has no result location. Temporary credentials need the
secret `session_token` option; role assumption through STS is not supported
yet. Athena engine version 3 is Trino, so the connector uses the `trino`
dialect. Athena has no read-only session: give the IAM user only
`athena:StartQueryExecution`, `GetQueryExecution`, `GetQueryResults` and
`StopQueryExecution`, read access to the data in S3 and the Glue catalog,
and write access only to the result location. Set
`BytesScannedCutoffPerQuery` on the workgroup to cap the cost of a query.

Athena cannot run in CI; the connector is unit-tested against a fake API
and the SigV4 signer against the published AWS test vector.

## Oracle Database

Kpivia connects to Oracle Database 19c and later (also Autonomous Database
and 23ai Free) with the pure Go driver go-ora, so no Oracle client
libraries are needed. Set **host**, **port** (1521), the **database** as the
Oracle _service name_ (for example `FREEPDB1`, not the SID) and the
username and password. Enable TLS for Autonomous Database (TCPS, usually
port 1522). Wallet-based and Kerberos sign-in are not supported yet.

Oracle has no read-only session. Kpivia only runs statements that start
with `SELECT` or `WITH`, inside a transaction that begins with
`SET TRANSACTION READ ONLY` and is rolled back, but a `WITH FUNCTION` could
still call code with side effects, so give the account only `CREATE SESSION`
and `SELECT` on the schemas to read. Cancelling a query sends an Oracle
break to the server. Sessions run in UTC with ISO date formats.

Oracle stores unquoted names in upper case and Kpivia lists names exactly as
Oracle stores them, so models must use the same case (for example
`ORDERS`). Oracle treats an empty string as NULL, cannot put a double quote
in an identifier, and has no boolean column type before 23ai (columns are
usually `NUMBER(1)`). The connector uses the `oracle` dialect.

The conformance suite and the dialect's runtime checks run in CI against
Oracle Database 23ai Free (`make test-integration`, a large image) or your
own database with `KPIVIA_TEST_ORACLE_ADDR=host:1521` (the `kpivia` user and
`FREEPDB1` service of the test image, or a database you prepare the same way).

## Recommended grants

PostgreSQL:

```sql
CREATE ROLE kpivia_reader LOGIN PASSWORD '...';
GRANT CONNECT ON DATABASE analytics TO kpivia_reader;
GRANT USAGE ON SCHEMA public TO kpivia_reader;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO kpivia_reader;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO kpivia_reader;
```

Redshift:

```sql
CREATE USER kpivia_reader PASSWORD '...';
GRANT USAGE ON SCHEMA public TO kpivia_reader;
GRANT SELECT ON ALL TABLES IN SCHEMA public TO kpivia_reader;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT ON TABLES TO kpivia_reader;
```

Snowflake:

```sql
CREATE ROLE kpivia_reader;
GRANT USAGE ON WAREHOUSE reporting_wh TO ROLE kpivia_reader;
GRANT USAGE ON DATABASE analytics TO ROLE kpivia_reader;
GRANT USAGE ON ALL SCHEMAS IN DATABASE analytics TO ROLE kpivia_reader;
GRANT SELECT ON ALL TABLES IN DATABASE analytics TO ROLE kpivia_reader;
GRANT SELECT ON FUTURE TABLES IN DATABASE analytics TO ROLE kpivia_reader;
CREATE USER kpivia_user DEFAULT_ROLE = kpivia_reader RSA_PUBLIC_KEY = '...';
GRANT ROLE kpivia_reader TO USER kpivia_user;
```

Trino (file based access control, `rules.json`):

```json
{ "catalogs": [{ "user": "kpivia", "catalog": "hive", "allow": "read-only" }] }
```

Databricks (Unity Catalog):

```sql
GRANT USE CATALOG ON CATALOG analytics TO `kpivia-service-principal`;
GRANT USE SCHEMA, SELECT ON CATALOG analytics TO `kpivia-service-principal`;
```

and grant the principal CAN USE on the SQL warehouse in the workspace UI.

BigQuery (Cloud Shell or Terraform; `PROJECT` bills the jobs, `DATASET` is read):

```sh
gcloud iam service-accounts create kpivia-reader
gcloud projects add-iam-policy-binding PROJECT --member=serviceAccount:kpivia-reader@PROJECT.iam.gserviceaccount.com --role=roles/bigquery.jobUser
bq add-iam-policy-binding --member=serviceAccount:kpivia-reader@PROJECT.iam.gserviceaccount.com --role=roles/bigquery.dataViewer PROJECT:DATASET
```

Oracle:

```sql
CREATE USER kpivia_reader IDENTIFIED BY "...";
GRANT CREATE SESSION TO kpivia_reader;
GRANT SELECT ON sales.orders TO kpivia_reader;  -- per table, or SELECT ANY TABLE on a dedicated database
```

MySQL / MariaDB:

```sql
CREATE USER 'kpivia_reader'@'%' IDENTIFIED BY '...';
GRANT SELECT, SHOW VIEW ON analytics.* TO 'kpivia_reader'@'%';
```

SQL Server (no read-only session mode exists, so the grant matters most):

```sql
CREATE LOGIN kpivia_reader WITH PASSWORD = '...';
USE analytics;
CREATE USER kpivia_reader FOR LOGIN kpivia_reader;
ALTER ROLE db_datareader ADD MEMBER kpivia_reader;
GRANT VIEW DEFINITION TO kpivia_reader;
```

ClickHouse (native protocol, port 9440 with TLS or 9000 without):

```sql
CREATE USER kpivia_reader IDENTIFIED WITH sha256_password BY '...';
GRANT SELECT, SHOW TABLES, SHOW COLUMNS ON analytics.* TO kpivia_reader;
```

Do not give the ClickHouse user a profile with `readonly = 1`: Kpivia sends
settings with each query (`readonly = 2`, `max_execution_time`,
`join_use_nulls = 1`, `cast_string_to_date_time_mode = 'best_effort'`),
which `readonly = 1` rejects. Leave out grants for table functions and
external sources (`CREATE TEMPORARY TABLE`, `URL`, `REMOTE`, `S3`, `FILE`
and similar), so that SQL run through Kpivia cannot make the ClickHouse
server fetch other hosts or files.

SQLite and DuckDB files must be inside the server's data directory; the
path is given relative to it. DuckDB sources cannot read other files, URLs
or object stores, attach databases or load extensions, and each source is
limited to 1 GB of memory and 4 threads by default (`memory_limit` and
`threads` options). DuckDB needs a binary built with cgo, which is the
default for the release images.

## Network

- TLS defaults to `verify-full`. You can pin a CA certificate per source and
  use client certificates. `require` encrypts without verifying and
  `disable` sends plaintext: use them only on trusted networks.
- SSH tunnels need the bastion's host key (`ssh-ed25519 AAAA...`); Kpivia
  never trusts an unknown host key.
- Egress policy: Kpivia never connects to link-local or cloud metadata
  addresses (169.254.0.0/16, fe80::/10, fd00:ec2::254 and similar). Every
  resolved address is checked and the checked address is dialled.

## Limits

Each source has a bounded connection pool, a statement timeout (default
2 minutes), a row limit (default 100,000, results beyond it are marked
truncated) and a maximum number of concurrent queries (default 5; further
queries wait up to 30 seconds, then fail as busy).

## Server settings

| Variable                         | Default | Meaning                                                                                  |
| -------------------------------- | ------- | ---------------------------------------------------------------------------------------- |
| `KPIVIA_DATA_DIR`                | unset   | Directory for file-based sources (SQLite, uploads). Unset disables them.                 |
| `KPIVIA_DATASOURCE_EGRESS_ALLOW` | unset   | Comma-separated CIDRs or IPs data sources may reach. Unset allows everything not denied. |
| `KPIVIA_DATASOURCE_EGRESS_DENY`  | unset   | Further CIDRs or IPs data sources may not reach.                                         |
| `KPIVIA_UPLOAD_MAX_MB`           | 1024    | Largest file accepted by an upload (1 to 102400).                                        |
| `KPIVIA_UPLOAD_TIMEOUT`          | 10m     | How long a client may take to send one upload.                                           |

Secrets (passwords, TLS client keys, SSH credentials, secret options) are
encrypted with the server's key encryption keys (`KPIVIA_ENCRYPTION_KEYS`,
see [encryption](encryption.md)) and are never returned by the API: the API
reports only whether each secret is set. `kpivia keys rotate` re-wraps them.

## Uploaded files

An `uploads` data source holds tables loaded from CSV (also `.tsv` and
`.txt`), Excel (`.xlsx`, first sheet) and Parquet files. Its files live in a
folder under `KPIVIA_DATA_DIR`; leave `database` empty when creating the
source and Kpivia picks a fresh folder.

- `POST /api/v1/datasources/{id}/uploads/preview` shows the detected columns
  and the first rows of a file without loading it.
- `POST /api/v1/datasources/{id}/uploads` loads a file (multipart form with
  `table`, optional `mode` and `retentionDays`, then `file`). `create` fails if
  the table exists, `replace` swaps it, `append` adds rows by column name.
- `GET` lists the tables and `DELETE .../uploads/{table}` drops one.

Listing needs view access to the source; loading and dropping need edit
access. Each load writes to a copy of the source's DuckDB file and switches
over only when it succeeds, so running queries keep reading the old copy and a
failed load changes nothing. Loads into one source run one at a time. Tables
with `retentionDays` are dropped by an hourly job after they expire. Every
load and drop is audited (`upload.load`, `upload.drop`; expiry drops are recorded with the system as actor) and
refreshes the source's catalogue.

Files are parsed inside a DuckDB sandbox that can read only the staging
folder. Uploads larger than `KPIVIA_UPLOAD_MAX_MB` are refused while they
stream in, and Excel files are refused if they unpack to more than four times
that size.

## Running queries

`POST /api/v1/queries` runs native SQL against a data source and returns
the columnar `QueryResult`; with `?stream=true` it streams server-sent
events instead (`columns`, then `rows` batches with their offset, then
`done` or `error`). A client may name the query with its own `queryId` and
stop it early with `POST /api/v1/queries/{queryId}/cancel`.

- **Who may run SQL**: the caller needs the `query.sql` permission and at
  least a view grant on the data source itself (resource type
  `datasource`, directly or through a group). Admins have access to every
  source. Native SQL is not row-level secured, so grant it sparingly.
- **Limits**: on top of the source's own limits, each user runs at most 4
  queries at once; a fifth waits up to 30 seconds, then fails with 429.
  Statements are capped at 1 MiB.
- **History and audit**: every execution, including rejected and failed
  ones, is written to the caller's query history
  (`GET /api/v1/query-history`, visible only to that caller) and emits a
  `query.execute` audit event with the statement's SHA-256 fingerprint,
  status, row count and duration. The audit event never contains the SQL
  text; the history does, so treat it as personal data under retention.

## Catalogue and personal data

Kpivia reads each source's tables, views, columns and keys into its
catalogue (`GET /api/v1/datasources/{id}/catalog`). A schema sync runs in
the background when a source is created or changed, daily for every
source, and on request (`POST /api/v1/datasources/{id}/sync`, needs
`datasources.manage`). Browsing the catalogue needs `datasources.read` and
a view grant on the source.

Each column gets a semantic type (for example `email`, `person_name`,
`national_id`, `ip_address`, `identifier`, `time`) and a personal-data
flag, inferred from table and column names and types only: schema sync
never reads row data. Columns that likely hold personal data or special
categories (GDPR Art. 9, such as health or ethnicity) are flagged, and so
are credentials such as password hashes and tokens. The rules are
conservative and name-based, so review the flags. An admin can override
both per column (`PUT /api/v1/catalog/columns/{id}`). Overrides survive
later syncs, and changes are audited (`catalog.column.update`).

## Result cache

Complete query results are kept for a short time and served again when the
same caller repeats the same query (same source, statement, arguments and
row limit), so dashboards and refreshes do not hit the source each time.
Responses say `cached: true` and when the result was produced (`cachedAt`).

- **Isolation**: entries are partitioned by policy context. Native SQL is
  cached per caller and never shared; queries from the semantic layer will
  share entries only between callers whose row and column policies are
  identical. See [ADR-0008](../adr/0008-query-result-cache.md).
- **Per request**: `"cache": "refresh"` reruns the query and stores the new
  result; `"cache": "bypass"` neither reads nor stores.
- **Invalidation**: changing or deleting a data source drops its entries.
  Admins (`datasources.manage`) see sizes and hit counts with
  `GET /api/v1/admin/query-cache` and purge everything, or one source with
  `?dataSourceId=`, with `DELETE` (audited as `query.cache.purge`). Each
  server process has its own memory tier; other replicas keep theirs until
  the TTL ends.
- **Personal data**: cached results can contain personal data. They live
  only for the TTL; the Parquet tier is off unless `KPIVIA_QUERY_CACHE_DIR`
  is set, its files are readable only by the server's user, and expired
  files are removed every minute. Encrypt the volume as for the database.

| Variable                          | Default | Meaning                                                                           |
| --------------------------------- | ------- | --------------------------------------------------------------------------------- |
| `KPIVIA_QUERY_CACHE_TTL`          | `5m`    | How long results are reused (Go duration, at most `24h`). `0` disables the cache. |
| `KPIVIA_QUERY_CACHE_MEMORY_MB`    | `256`   | In-memory tier size per process. `0` disables the tier.                           |
| `KPIVIA_QUERY_CACHE_DIR`          | unset   | Absolute path of the Parquet tier. Unset disables it.                             |
| `KPIVIA_QUERY_CACHE_DISK_MB`      | `2048`  | Size limit of the Parquet tier; files closest to expiry go first.                 |
| `KPIVIA_QUERY_CACHE_MAX_ENTRY_MB` | `64`    | Largest result (in memory) that is cached.                                        |
