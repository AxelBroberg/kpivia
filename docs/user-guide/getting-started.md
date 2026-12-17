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
4. Leave **TLS** at *Verify certificate and host name* unless your administrator tells you otherwise.
5. Select **Add data source**.

![The Add a data source form filled in for the demo shop](images/en/04-add-data-source.png)

The password is encrypted and is never shown again. You can check the settings later with **Test connection** on the source's **Settings** tab.

Next, Kpivia reads which tables and columns exist, called the **schema sync**. Select **Sync schema** on the source's page if it has not started by itself. When it says *Synced* with a number of tables, you can browse them on the **Schema** tab.

![The schema tab listing the tables of the demo shop](images/en/06-schema.png)

Your sources are listed under **Data sources** with their type, location and sync status.

![The list of data sources](images/en/05-data-sources.png)

## Ask your first question

Select **Documents**, create a document and choose **Edit queries…**. A query can be made with either of two tools:

- the **query builder**, where you pick metrics and groupings and get a chart, no SQL needed;
- the **SQL editor**, for people who write SQL.

Explore, the older single-query screen, has been replaced by documents; old Explore addresses open the document list. Any block's rows can be saved as a CSV file with the download button on the block, also in Reading mode.

### With the query builder

1. Add a query and choose **Visual builder**.
2. Under **Metrics**, tick **Revenue**.
3. Under **Group by**, choose **Order date** from **Add a grouping…**. Dates are grouped by month; change the bucket (day, week, quarter, year) next to the field.
4. The chart appears and updates as you change anything. Use **Show as table** to see the numbers, and the **Chart type** list to change the chart.

![The query builder showing revenue by month as a line chart](images/en/08-query-builder.png)

If the **Metrics** list is empty, no model exists yet: see [key concepts](concepts.md#model).

To narrow the result, select **Add a filter**, choose a field, a condition such as *is* or *is at least*, and a value. Use **Sort and limit** to show the highest values first or to cap the number of rows.

### With the SQL editor

1. Add a query, switch it to **SQL** and choose the **Data source**.
2. Type your query. The **Schema** tab on the left lists the tables to click through, and autocomplete suggests names as you type.
3. Select **Run**, or press **Ctrl Enter** (**Cmd Enter**). Only read-only queries run.

![The SQL editor with a query and its chart](images/en/10-sql-editor.png)

Your recent queries are on the **History** tab and ready-made starting points are on **Snippets**.

## Save the question

1. Select **Save** in the document. The queries are stored in the document, so there is no separate step.
2. Give the document a clear name, for example "Revenue by month", when you create it.

The document is private to you at first. Open **Documents** to find it again. Questions saved earlier keep working and open from **Collections**; **Open as document** on a question page makes a document from it.

![The saved question in the list of collections](images/en/11-collections.png)

A saved question keeps its query and chart settings, not the results, so it shows current numbers each time. Every save creates a new version you can go back to.

## Where to go next

- Meet the vocabulary in [key concepts](concepts.md).
- Build [dashboards](dashboards.md), [share them](sharing.md) and set up [reports and alerts](reports-and-alerts.md); [analyse data like a spreadsheet](spreadsheet-analysis.md); speed things up with [extracts](extracts.md).
- Stuck on a screen? The **Help** button (a question mark) in the top bar opens the guide page for the screen you are on, and short tips on first use link here too. Your administrator can turn these links off or point them at a copy of this guide inside your network.

## If something goes wrong

| What you see | What to do |
| --- | --- |
| *Could not connect* when testing a data source | Check host, port, username and password. Ask your administrator whether Kpivia's server may reach the database and whether TLS is required. |
| *Sync failed* | Read the message under the status, fix the settings, then select **Sync schema** again. |
| *No models to explore yet* | Use the SQL editor, or ask someone with the editor role to define a model. |
| *You need the … permission* | Ask your administrator for the role that includes it. |
