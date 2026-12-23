# Connect and manage data sources

A **data source** is what Kpivia reads from: a database, a data warehouse or a set of uploaded files. This page shows how to add one, check that it works, and keep it up to date. To upload a spreadsheet or CSV file, see [Upload files](uploading-files.md).

::: tip What you need
- The permission to manage data sources (the **Admin** role, or whoever created the source). If **Data sources** does not offer **Add data source**, ask your administrator.
- The connection details from whoever runs the database: host, port, database name, username and password.
- A login with **read-only** rights. Kpivia only reads and adds its own protections on top, but the database's own permissions are the strongest guarantee.
:::

## Add a data source

1. Select **Data sources** in the menu, then **Add data source**.
2. Choose the **Type**. Kpivia supports PostgreSQL and compatible databases, MySQL and MariaDB, SQL Server, Oracle, ClickHouse, Snowflake, BigQuery, Databricks, Trino, Amazon Athena and Redshift, DuckDB, SQLite and uploaded files. The fields below change with the type.
3. Give it a **Name** your colleagues will recognise, and optionally a **Description**.
4. Fill in the connection fields, such as **Host**, **Port**, **Database**, **Username** and **Password**. Cloud warehouses ask for their own settings (account, project, region, key) with a short hint under each field.
5. Leave **TLS** at *Verify certificate and host name*. Choose a weaker setting only if your administrator tells you the server cannot offer a certificate.
6. Select **Add data source**.

![The Add a data source form filled in for the demo shop](images/en/04-add-data-source.png)

The password and other secrets are encrypted before they are stored and are never shown again. When you edit a source later, leave the password empty to keep the stored one.

## Check the connection

Open the source from the **Data sources** list, go to **Settings** and select **Test connection**. Kpivia answers *Connected in … ms* or says what went wrong.

| Message | Usual cause |
| --- | --- |
| *Could not connect* with a timeout | The Kpivia server cannot reach the database: a firewall or network rule. Ask your administrator. |
| Authentication failed | Wrong username or password, or the login may not connect from this server. |
| Certificate or TLS error | The database certificate is not trusted. Ask your administrator before you weaken **TLS**. |

## Let Kpivia learn the tables: schema sync

After you add a source, Kpivia reads its tables and columns. This is the **schema sync**. Open the source and look at the status next to **Sync schema**:

- *Synced*, with a number of tables: ready. Open the **Schema** tab to browse tables and columns.
- *Syncing* or *Sync queued*: wait a moment.
- *Sync failed*: the message below the status says why. Fix the settings, then select **Sync schema** again.

Select **Sync schema** whenever the database gets new tables or columns. The list of data sources shows each source's type, location and last sync.

![The list of data sources](images/en/05-data-sources.png)

## Browse the schema

The **Schema** tab lists every table and view with its columns, types and an approximate row count. Use **Filter tables and columns** to find something quickly.

![The schema tab listing the tables of the demo shop](images/en/06-schema.png)

Two columns on this tab help everyone who uses the data:

- **Meaning** says what a column holds (for example an email address or a country) so Kpivia can pick a suitable chart.
- **Personal data** marks columns that contain personal information. Marked columns can be hidden or masked by your administrator's data policies.

Ask a source manager or administrator if a column is marked wrongly.

## Who can see a data source

Data sources are private by default. A source is visible to its creator, to administrators and to the people and groups who were given access to it. Having access to a source is not the same as being allowed to type SQL against it: that needs the **Editor** role (see [the SQL editor](sql-editor.md)). The query builder works through models and respects your data policies, so people with the **Analyst** role can explore without seeing raw tables.

To give someone access, open the source and select **Share**, then search for a person or group and choose **Can view**. The same window opens from a saved model with **Share data source**. Access covers the whole source and every model on it, not one model at a time. Sharing needs an administrator, or a custom role that may manage data sources.

## Change or delete a source

- Change the name, description or connection on the **Settings** tab and select **Save changes**.
- **Delete** removes the source from Kpivia. The database itself is not touched, but questions and dashboards that use the source stop working, and uploaded files are removed.
