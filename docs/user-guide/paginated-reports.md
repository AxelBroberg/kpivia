# Paginated reports

A **paginated report** is a print-ready document: a title, page headers and footers, rows grouped with subtotals, page numbers and totals. Use it for invoices, statements, lists you hand to a customer or anything that must look the same on paper as on screen. You design it once and Kpivia fills it with the data you are allowed to see. It does the same job as the report designer in older reporting tools, with Kpivia's own layout.

::: tip What you need

- A data model in the semantic layer to take the rows from (see [Ask questions with the query builder](asking-questions.md)).
- To download or send a report as a file you need the permission to export data.
  :::

## Create a report

1. Select **Reports** in the menu, then **New report**.
2. Under **Data**, choose the measures, groupings and filters with the same controls as the query builder, or search for a saved question and select **Use the query of …** to start from it. **Advanced** shows the query as JSON.
3. Add bands and elements (below), then select **Save**.
4. Select **Preview with real data** to see the pages. The preview shows the first 500 rows. **Download PDF**, **Download Excel** and **Download CSV** run the whole report (up to 100,000 rows).

The designer works with touch and pen on a tablet as well as with mouse and keyboard. Drag an element to move it, drag its corner to resize it, or use the arrow keys (1 mm; hold Shift for 5 mm).

## Bands

A report is a stack of **bands**, printed in this order:

| Band          | Printed                                      |
| ------------- | -------------------------------------------- |
| Report header | Once, first                                  |
| Page header   | At the top of every page                     |
| Group header  | Before each group (can repeat on every page) |
| Detail        | Once per row                                 |
| Group footer  | After each group, for subtotals              |
| Page footer   | At the bottom of every page                  |
| Report footer | Once, last, for grand totals                 |

**Groups** split the rows by a field, in order, for example customer and then month. Each group can start a new page before or after it and repeat its header on every page it spans.

## Elements

Add elements to the selected band: **Text**, **Field** (a value from the row), **Formula**, **Total** (sum, count, average, minimum or maximum for the group or the whole report), **Line**, **Box** and **Subreport**. Text can contain `{page}` and `{pages}` for page numbers.

A **Formula** is calculated for every row, for example `[price] * [quantity]` or `if([amount] > 1000, 'Large', '')`. Fields are written `[name]`, parameters `@name`. **Visible if** hides a band or an element when its formula is false. See [Write formulas](writing-formulas.md) for the syntax.

## Parameters

Add **Parameters** (text, number, date or yes/no, with an optional default) under **Data**. Use `@name` as a value in the dataset query, for example in a filter, and in formulas. The report page shows a field for each parameter. The entered values are used for the preview and for every download. Values are checked against the type and passed to the query as values, never pasted into SQL.

## Subreports

A **Subreport** shows another report below a row, for example the invoice lines under each invoice. Choose the report, the parameter of that report to fill, and the field of the current row that supplies the value. The subreport runs with your access: you need to be able to open it, and its data follows the same rules as everything else you see. A subreport cannot contain subreports, and a report can run at most 1,000 of them.

## Send a report on a schedule

Select **Schedules**, then **New report**. Choose the target **Paginated report**, pick the report and an **Attachment format**: **PDF**, **Excel (xlsx)** or **CSV** (the rows only, without the page layout). Recipients and timing work as for any scheduled report: see [Reports, alerts and digests](reports-and-alerts.md). Every recipient gets only what they may see, and a recipient without access is skipped.

## Good to know

- The report design contains no data. Sharing a report never shares data: each person sees the rows their own permissions allow.
- A result over 100,000 rows is refused instead of printing part of it; narrow the dataset.
- PDF text uses a built-in font that covers western European languages, including Swedish.
