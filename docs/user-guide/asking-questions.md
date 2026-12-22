# Ask questions with the query builder

The query builder lets you ask questions of your data by choosing, not by typing. You pick **metrics** (what to count or add up), **groupings** (how to split them) and **filters** (which rows to include), and Kpivia draws the chart. It needs a [model](concepts.md#model) that describes the data; if the **Metrics** list is empty, ask a colleague with the editor role to create one, or use [the SQL editor](sql-editor.md).

::: tip What you need
The **Analyst** role or higher, and at least one model.
:::

## Build a question

1. Select **Documents**, create a document (or open one) and choose **Edit queries…**. Add a query and choose **Visual builder**.
2. Under **Metrics**, tick one or more, for example **Revenue**.
3. Under **Group by**, choose a field from **Add a grouping…**, for example **Order date**.
4. The chart updates on every change. Nothing needs a "Run" button.

![The query builder showing revenue by month](images/en/08-query-builder.png)

The line above the chart says how many rows came back and how long it took. Select **Show as table** to see the numbers instead of the chart.

### Dates: choose the time bucket

When you group by a date, a list next to it chooses the bucket: second, minute, hour, day, week, month, quarter or year. **Exact value** keeps every timestamp separate. Months are the default because they work well in charts.

### More than one grouping

Add a second grouping, for example **Sales channel** after **Order date**, to split each month into lines or bars per channel. Remove a grouping with its **×**.

### Group by a number that is added up

A year or a code is sometimes set up as a measure, so it can only be totalled. In a document, select **Use as a dimension** (the layers icon) on it, under **Show** in the query or in the **Measures** list beside the page. The query then groups by its values. Select the **Σ** icon to add it up again. Counts and calculated measures cannot be used this way.

## Filter

1. Select **Add a filter**.
2. Choose the **Field to filter on**, a condition and a value.
3. Select **Add a filter** again to add more. All filters apply together.

Conditions are *is*, *is not*, *is one of*, *is none of*, *is greater than*, *is at least*, *is less than*, *is at most*, *is between*, *contains*, *does not contain*, *starts with*, *is empty* and *is not empty*. For "is one of", separate the values with commas.

## Sort and limit

Under **Sort and limit**, choose **Sort by** a metric or grouping and the direction, **High to low** or **Low to high**. **Maximum rows** caps how many rows are returned; the default is 1000.

![The builder with a country filter and sorting by revenue](images/en/12-builder-filter.png)

## Choose a chart

Kpivia picks a chart that fits the shape of the result (**Automatic chart**). To choose yourself, open the **Chart type** list: table, pivot table, bar, line, area, combo, pie, scatter, number, gauge, funnel, heatmap, map, Sankey, waterfall or treemap. Only types that make sense for your result are useful; try another if the chart looks empty.

## Drill into a value

When the result is grouped, a **Drill into this …** control appears under the chart. Pick one value of the first grouping, choose a field under **and break it down by**, and select **Drill in**. The builder then filters to that value and groups by the new field. It is a quick way to answer "why did March go up?" without rebuilding the question.

## Save the question

Select **Save** in the document. The document keeps its queries (metrics, groupings and filters), not the numbers, so it is always current. It is private to you until you share it. See [Getting started](getting-started.md#save-the-question).

## If something goes wrong

| What you see | What to do |
| --- | --- |
| *No models to explore yet* | A model is missing. Ask an editor, or use the SQL editor. |
| *Pick something to see a chart* | Choose at least one metric or grouping. |
| The chart is empty | A filter may exclude everything. Remove filters one by one. |
| *Row limit reached* | The result was cut off at **Maximum rows**. Add a filter or raise the limit. |
| A field you expect is missing | It may be hidden by a data policy, or not in the model. Ask your administrator. |
