# Make questions fast with extracts

An **extract** is a copy of a table or a semantic model that Kpivia keeps up to date on a schedule. Questions that can use the copy answer quickly and put no load on your source system. This chapter explains when that is worth it, how to set it up, and how to tell how fresh the numbers are.

::: tip What you need

- To see extracts and their freshness: the **Analyst**, **Editor** or **Admin** role and access to the data source.
- To create, change, refresh or delete extracts, and to change a data source's mode: the **Admin** role (the `extracts.manage` permission) and management rights on the data source.
- An administrator must have set up extract storage on the server. If you see a notice that extract storage is not configured, ask your administrator (`KPIVIA_EXTRACTS_DIR` in the [operations guide](../operations/extracts.md)).
  :::

## Live or extract?

By default every question runs **live**: Kpivia sends the query to the data source each time. That is always up to date, but a big table or a slow remote system can make charts and dashboards feel slow.

|                    | Live                                            | Extract                                                           |
| ------------------ | ----------------------------------------------- | ----------------------------------------------------------------- |
| Numbers are        | current                                         | as old as the last refresh                                        |
| Speed              | depends on the source                           | fast, after a small fixed start-up cost                           |
| Load on the source | every query                                     | one read per refresh                                              |
| Good for           | small tables, data that must be exact right now | large tables, remote or busy sources, dashboards many people open |

Extracts pay off on large tables and remote or heavily used sources. On a small table in a fast database a live query can be as quick, so there is nothing to gain.

Two limits are worth knowing:

- Only questions built with the [query builder](asking-questions.md) on a semantic model can use an extract. **SQL you write yourself always runs live.**
- A question that mixes several models, or uses a model with raw SQL in its fields, runs live too.

## Create an extract

1. Select **Extracts** in the menu, then **New extract**.
2. Give it a **Name**.
3. Choose the **Source**: a **Table** in a data source, or a **Semantic model**. Copying a model is the easiest way to speed up the questions people build in the query builder.
4. Set the **Schedule (cron)**, for example `0 * * * *` for every hour, and the **Time zone**.
5. Set **Maximum staleness (minutes)**: how old the copy may get before questions stop using it in **Auto** mode.
6. Select **Create extract**.

![The dialog for a new extract](images/en/50-new-extract.png)

Under **Refresh strategy** you can leave **Full refresh** (copy everything every time). For tables that only grow, **Append** reads just the new rows after a **Watermark column** (a date or ever-increasing number), and **Upsert** also updates changed rows by key. They are faster for very large tables. Optional fields limit which **Columns** and rows (**Filter**) are copied, and the size and retention limits protect server disk.

The **Extracts** page lists every copy with its status, size, and last and next refresh. The icons on a row edit, **refresh now**, pause or delete the extract. Select **Refresh now** after creating one to fill it right away.

![The list of extracts](images/en/51-extracts.png)

If a refresh fails, the old copy keeps serving and the status shows **Failed** with the number of failures in a row. Kpivia retries with a growing delay.

## Choose a mode for the data source

An extract is only used when the data source is told to use it. Open **Data sources**, select the source, and on the **Settings** tab find **Query acceleration** and **Extract mode**:

- **Live**: always query the data source (the default).
- **Extract**: only use extracts that are fresh enough; otherwise the question fails instead of showing old numbers.
- **Auto**: use an extract when it is fresh enough and covers the question, and fall back to the live source otherwise. This is the best choice for most teams.

![Extract mode on a data source](images/en/52-extract-mode.png)

A mode set on a single model overrides the data source's mode.

## See how fresh the numbers are

When a result comes from an extract, a badge says so:

- **Extract, as of …** next to the row count in the query builder, showing when the copy was taken.
- **Refresh data** asks for a new refresh right away, if you may manage extracts.
- Dashboards show the same freshness, so everyone knows how current the page is.

![A result served from an extract](images/en/53-extract-freshness.png)

Results without a badge came live from the source. The Extracts page shows **Data as of …** for each copy. Lineage and the catalogue mark data that is **Stale** when a refresh fails or is overdue.

## Troubleshooting

**The numbers look old.** Check whether the badge says **Extract, as of …**. Select **Refresh data**, or wait for the next scheduled refresh. If you need exact numbers, switch the source to **Live** or write a SQL question.

**A question is still slow.** It may be running live. SQL questions, questions across several models and sources in **Live** mode do not use extracts. Check the data source's mode and that an extract covers the model or table.

**The extract shows Failed.** Open the row: it says how many refreshes failed in a row. Common causes are a source that is down, a changed table, or a filter that suddenly returns far fewer rows than before (Kpivia refuses a copy that shrinks suspiciously). Fix the cause and select **Refresh now**; the old copy keeps serving meanwhile. Ask your administrator to check the server log for details.

**A refresh is stuck.** Use the cancel icon on the row; a running refresh stops within seconds.

**You cannot see Extracts or New extract.** Your role lacks the permission. Ask an administrator.

## Other ways to keep questions fast

- Ask for fewer rows: add filters and use the row limit in the [query builder](asking-questions.md).
- Group by month or week rather than by day or by individual record when you only need a trend.
- On dashboards, use fewer cards per tab; each card runs its own question.
- Repeated questions are cached for a short time, so a second look is usually instant.
- For heavy files, [upload](uploading-files.md) only the columns you need.
