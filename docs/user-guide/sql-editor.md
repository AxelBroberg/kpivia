# Write SQL in the SQL editor

The SQL editor is for people who know SQL. You write a query against a data source, run it and see the result as a chart or a table. Queries can only read: anything that would change data is rejected.

::: tip What you need
The **Editor** role (the permission to run SQL) and access to at least one data source. If **Open the SQL editor** is missing, ask your administrator.
:::

## Run a query

1. Select **Explore**, then **Open the SQL editor**.
2. Choose the **Data source**.
3. Type your query. The **Schema** tab on the left lists tables; expand one to see its columns. Autocomplete suggests table and column names as you type.
4. Select **Run**, or press **Ctrl Enter** (**Cmd Enter** on a Mac). To run only part of the text, select it first and choose **Run selection**.
5. Select **Cancel** to stop a query that takes too long. **Format** tidies the SQL.

![The SQL editor with a query and its chart](images/en/10-sql-editor.png)

Below the editor you see the number of rows and the time taken. _Cached_ means the answer came from a recent identical query. _Row limit reached_ means the result was cut off: add a `LIMIT` or a tighter `WHERE`.

The editor works with the keyboard alone: press **Escape**, then **Tab**, to leave it.

## Variables

Put a name in double curly braces to turn a value into an input, for example `WHERE country = {{country}}`. A **Variables** box appears under the editor with one field per variable. Choose its type (**Text**, **Number** or **Date**), enter a value and run the query again with a different value whenever you like.

![A query with a country variable set to Norway](images/en/13-sql-variables.png)

Values are inserted safely as a single literal of the chosen type, so a value can never change the structure of the query. If you leave a variable empty you are asked to fill it in.

## History

The **History** tab lists the queries you ran, newest first, with whether each succeeded, failed, was cancelled or timed out. Select an entry to load its SQL into the editor again.

![The history of your queries](images/en/14-sql-history.png)

## Snippets

The **Snippets** tab holds starting points such as _Row count_, _Group and count_ and _Latest rows_. To keep a query of your own, type a name and select **Save the query as a snippet**. Snippets are kept in your browser, so they are not shared with colleagues and stay behind if you switch computers. Delete one with its delete button.

## Good habits

- Always filter and limit. Big tables are slow and the editor stops at the row limit anyway.
- To share an answer, build it in the [query builder](asking-questions.md) and save it as a question; the SQL editor is for exploring.
- Prefer the [query builder](asking-questions.md) when a model exists: definitions such as "revenue" stay the same for everyone.
- Never put passwords or personal data in a query or a snippet; history is stored.

## If something goes wrong

| What you see                            | What to do                                                                                        |
| --------------------------------------- | ------------------------------------------------------------------------------------------------- |
| _You do not have permission to run SQL_ | Ask for the Editor role.                                                                          |
| _No tables found_                       | The schema has not been synced. Ask a source manager to select **Sync schema**.                   |
| An error mentioning a column or table   | Check the spelling against the **Schema** tab; names may be case-sensitive in your database.      |
| _The query was cancelled_ or a timeout  | Narrow the query, or ask your administrator whether an [extract](concepts.md) could make it fast. |
