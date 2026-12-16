# Input tables

Input tables let people enter and change data in Kpivia: a forecast, a budget assumption, an approval flag. The rows live in Kpivia's own database, never in a data source (ADR-0021). Dashboard widgets that use them arrive with #158.

## Permissions and access

| Permission     | Built-in roles | Allows                                                     |
| -------------- | -------------- | ---------------------------------------------------------- |
| `input.read`   | Viewer and up  | see input tables you have access to and read their rows    |
| `input.write`  | Analyst and up | add rows, and change or delete rows of tables you may edit |
| `input.manage` | Editor, Admin  | create tables; change, delete and share tables you manage  |

Access to each table is granted with the usual levels, set in `/api/v1/input-tables/{id}/access`: `view` reads, `edit` writes (subject to the write scope), `manage` changes the table, every row, the history and the grants. The creator manages the table. Administrators can use every table. A table you cannot see answers 404.

## Columns and validation

Types: `text`, `integer`, `number`, `boolean`, `date` (`YYYY-MM-DD`), `timestamp` (RFC 3339, stored in UTC) and `enum` (a list of options). Rules: `required`, `unique`, `min` and `max` (numbers), `minLength`, `maxLength` and `pattern` (text; an RE2 expression that must match the whole value), and `options`. Flags: `personal` (erasure removes the values), `restricted` (only people who manage the table see and write the column).

The server validates every write; the UI validates the same rules for convenience. A row holds at most 64 KiB. While a table has rows, columns cannot be removed or retyped and no required column can be added.

## Row ownership and concurrency

The creator owns a row. `readScope` and `writeScope` (`all` or `own`) say whether people with `view` or `edit` see and change every row or only their own. The default is `all` and `own`. Managers see and change every row.

Every row has a version. An update or delete carries the version the client last saw; a stale one is a 409 and the client reloads the row. Edits are visible to other viewers as soon as they are saved.

## History, retention and erasure

Every insert, update and delete adds an entry to the table's history (actor, time, changed columns, before and after values) in the same transaction as the change. The history is append-only and readable by managers (`GET /api/v1/input-tables/{id}/history`). Audit events (`input.table.*`, `input.row.*`, `input.erase`, `input.history.purge`) list identifiers and column names, not values.

`retentionDays` deletes history older than that many days (checked hourly by the worker); empty keeps it until the table is deleted. For erasure of a person's data see the runbook in [GDPR](../compliance/gdpr.md).

## Writing to a data source

Not supported. No code in the input table module can reach a data source. A future feature will need an administrator-created connection with write privileges and a column mapping, and will be off by default.

## On dashboards

Dashboard editors can add an **input form** or **editable table** card for any
input table they can see, and an **Edit parameters** dialog to add what-if
sliders bound to parameters that a semantic model declares (see
`docs/semantic/models.md`). Cards enforce the same permissions as the API:
viewers with only view access see a read-only table, restricted columns are
hidden unless you manage the table, and a conflicting edit is rejected with a
prompt to reload. See ADR-0023.

## Charting entered data (semantic layer)

To use an input table in models, dashboards and charts, publish it into an
uploads data source (needs `manage` on the table and `datasources.manage`):

```
PUT /api/v1/input-tables/{id}/publication
{"sourceId": "<uploads data source id>", "table": "forecast"}
```

Kpivia keeps `forecast` in that data source up to date within about 20
seconds of every change, with the columns `_id`, `_updated_at` and your
published columns. Restricted and personal columns are never published, and
only tables with read scope `all` can be published (the copy cannot restrict
rows to their owner; use row policies on the model instead). Build a semantic
model over the table like over any other and its row and column policies
apply. `GET` shows whether changes are still pending or the last refresh
failed; `DELETE` stops publishing and drops the copy. Deleting the table drops
it too. See ADR-0027.

In the web app, **Input tables** (under Manage) lists the tables you can see;
for tables you manage, **Publishing** opens a dialog to choose an uploads data
source and table name, shows whether the copy is up to date and stops
publishing.
