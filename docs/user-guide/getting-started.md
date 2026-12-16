# Getting started

In about ten minutes you connect a database, ask a question about it and save the answer. The examples use a small demo web shop; use your own data source instead.

::: tip What you need

- A Kpivia account (see [signing in](signing-in.md)).
- The permission to add data sources, or a data source that someone already added. If **Data sources** is not in your menu, ask your administrator to add one and continue at [Ask your first question](#ask-your-first-question).
- A database login with **read-only** rights. Kpivia only reads, but a read-only login is the safest.
  :::

## The home page

After you sign in you land on **Home**. It shows the three steps of this guide: connect a data source, explore your data and build a dashboard.

![The Kpivia home page with the three getting-started steps](images/en/03-home.png)

The menu on the left takes you everywhere else. Press **Ctrl K** (**Cmd K** on a Mac) to search or jump to any page.

## Connect a data source

1. Select **Data sources** in the menu, then **Add data source**.
2. Choose the **Type**, for example PostgreSQL. Files such as CSV, Excel and Parquet are uploaded after you create the source.
3. Fill in **Name** (what your colleagues will see), **Host**, **Port**, **Database**, **Username** and **Password**.
4. Leave **TLS** at _Verify certificate and host name_ unless your administrator tells you otherwise.
5. Select **Add data source**.

![The Add a data source form filled in for the demo shop](images/en/04-add-data-source.png)

The password is encrypted and is never shown again. You can check the settings later with **Test connection** on the source's **Settings** tab.

Next, Kpivia reads which tables and columns exist, called the **schema sync**. Select **Sync schema** on the source's page if it has not started by itself. When it says _Synced_ with a number of tables, you can browse them on the **Schema** tab.

![The schema tab listing the tables of the demo shop](images/en/06-schema.png)

Your sources are listed under **Data sources** with their type, location and sync status.

![The list of data sources](images/en/05-data-sources.png)

## Ask your first question

Select **Explore**. You can choose between two tools:

- the **query builder**, where you pick metrics and groupings and get a chart, no SQL needed;
- the **SQL editor**, for people who write SQL.

![The Explore page with the query builder and the SQL editor](images/en/07-explore.png)

### With the query builder

1. Select **Open the query builder**.
2. Under **Metrics**, tick **Revenue**.
3. Under **Group by**, choose **Order date** from **Add a grouping…**. Dates are grouped by month; change the bucket (day, week, quarter, year) next to the field.
4. The chart appears and updates as you change anything. Use **Show as table** to see the numbers, and the **Chart type** list to change the chart.

![The query builder showing revenue by month as a line chart](images/en/08-query-builder.png)

If the **Metrics** list is empty, no model exists yet: see [key concepts](concepts.md#model).

To narrow the result, select **Add a filter**, choose a field, a condition such as _is_ or _is at least_, and a value. Use **Sort and limit** to show the highest values first or to cap the number of rows.

### With the SQL editor

1. Select **Open the SQL editor** and choose the **Data source**.
2. Type your query. The **Schema** tab on the left lists the tables to click through, and autocomplete suggests names as you type.
3. Select **Run**, or press **Ctrl Enter** (**Cmd Enter**). Only read-only queries run.

![The SQL editor with a query and its chart](images/en/10-sql-editor.png)

Your recent queries are on the **History** tab and ready-made starting points are on **Snippets**.

## Save the question

1. In the query builder, select **Save question**.
2. Give it a clear **Name**, for example "Revenue by month".
3. Select **Save question** in the dialog.

![The dialog for saving a question](images/en/09-save-question.png)

The question is private to you at first. Open **Collections** to find it again, and move it into a collection to share it with others.

![The saved question in the list of collections](images/en/11-collections.png)

A saved question keeps its query and chart settings, not the results, so it shows current numbers each time. Every save creates a new version you can go back to.

## Where to go next

- Meet the vocabulary in [key concepts](concepts.md).
- Build [dashboards](dashboards.md), [share them](sharing.md) and set up [reports and alerts](reports-and-alerts.md); [analyse data like a spreadsheet](spreadsheet-analysis.md); speed things up with [extracts](extracts.md).
- Stuck on a screen? The **Help** button (a question mark) in the top bar opens the guide page for the screen you are on, and short tips on first use link here too. Your administrator can turn these links off or point them at a copy of this guide inside your network.

## If something goes wrong

| What you see                                   | What to do                                                                                                                                  |
| ---------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------- |
| _Could not connect_ when testing a data source | Check host, port, username and password. Ask your administrator whether Kpivia's server may reach the database and whether TLS is required. |
| _Sync failed_                                  | Read the message under the status, fix the settings, then select **Sync schema** again.                                                     |
| _No models to explore yet_                     | Use the SQL editor, or ask someone with the editor role to define a model.                                                                  |
| _You need the … permission_                    | Ask your administrator for the role that includes it.                                                                                       |
