# Analyse data like a spreadsheet

The **analysis grid** lets you work with query results the way you would in a spreadsheet: sort, filter, add formula columns, total by group, sort values into bands and pivot. Every action becomes a **step** in a visible list, so you can see how the numbers were made, change a step, switch it off or undo it. Your original data is never changed.

::: tip What you need

- The **Analyst** role or higher and at least one [model](concepts.md#model), or use the built-in sample orders to practise.
- The address of the grid: your Kpivia address followed by `/analysis`. It may also be linked from the menu or the command palette (**Ctrl K**) in your installation.
  :::

## Choose your starting data

1. Open the analysis grid. Under **Dimensions**, tick the fields you want to split by, for example **Country** and **Sales channel**. Under **Metrics**, tick the numbers, for example **Revenue** and **Orders**.
2. Select **Open in the grid**.

![Choosing dimensions and metrics to start from](images/en/18-analysis-start.png)

The grid fills with one row per combination. Column names show the model and field, such as `orders.country`. The line under the grid tells how many rows there are, and a long result is shown a page at a time (**Previous page**, **Next page**). To try things without any data source, select **Try the sample orders**. **Change data** goes back to the choice above.

![The grid with country, channel, revenue and orders](images/en/19-analysis-grid.png)

Click a cell or drag over several to select them; the line below the grid shows the number of selected rows and their sum, and copying gives you the selected rows to paste into a spreadsheet.

## Work with steps

The buttons above the grid add steps. Each opens a small dialog; select **Add step** to apply it. The **Steps** list on the right records everything: use the arrows to reorder, the checkbox to skip a step, the pencil to edit it and the bin to remove it. **Undo** and **Redo** step back and forward.

### Filter

**Filter** keeps only rows that match: choose a column, a condition (_is_, _is not_, _is above_, _is at least_, _is below_, _is at most_, _contains_, _is blank_, _is not blank_) and a value. After a grouping, a filter keeps only the groups that pass.

### Group and sum

**Group and sum** totals your data per group, like a pivot's quick cousin.

1. Tick the column(s) to **Group by**, for example **orders.country**.
2. Under **Calculate**, choose what to total: Sum, Average, Count, Distinct count, Minimum, Maximum or Median, and of which column. **Add another** adds more.
3. Tick **Add a grand total row** if you want a total at the bottom.
4. Under **Keep only groups where**, set a threshold such as _is above_ 36 000 to show only the groups that matter.

![Grouping revenue by country](images/en/22-group-sum.png)

### Into groups (bands and tiers)

**Into groups** turns a number into named bands, such as small, medium and large orders:

- **At my own thresholds**: type edges like `100, 500` to get _under 100_, _100 to 500_ and _500 and over_;
- **Equal widths**: bands of the same width;
- **Equal-sized groups (quantiles)**: for example quartiles, each with the same number of rows;
- **Custom tiers (IF-style)**: write each condition yourself (`[Revenue] >= 1000`) and give it a label; the first matching tier wins.

You can add the band as a new column only, or total each band right away. **Create groups from values** (in a column's menu) combines text values, for example several countries into "Nordics".

### Top N

**Top N** keeps the highest or lowest rows, overall or within each group (the top three customers per country), and can lump the rest together as **Other**.

### Pivot

**Pivot** puts one field down the side and another across the top, with a summary in the middle.

1. Select **Pivot**.
2. Drag fields into **Rows** and **Columns**, or use **Add to Rows** and **Add to Columns** if you prefer menus.
3. Choose the summary under **Values** (Sum, Average, …) and whether to show values as they are or as a percentage of row, column or total. **Add value** shows more than one.
4. Keep **Add totals** ticked for totals per row and column.

![The pivot dialog with countries down and channels across](images/en/20-pivot-dialog.png)

![The pivot result](images/en/21-pivot-result.png)

If a pivot would have too many columns, Kpivia shows the first ones and says how many are left out; choose a field with fewer values.

## Add a formula column

Type a name under **New column** and a formula in the **Formula** box, then press **Enter** or select **Add column**. The bar tells you at once if something is wrong and where. For example, the share of each country in the total revenue after a group and sum:

```
[Sum orders.revenue] / SUM([Sum orders.revenue])
```

![A formula for each country's share of the total](images/en/23-formula.png)

**Functions** opens the list of all functions with examples; the full list is in the [function reference](function-reference.md) and the rules are in [Writing formulas](writing-formulas.md). A column's menu (the arrow next to its name) also offers sorting, **Filter…**, **Group and sum…**, **Quick calculation** and **Hide column**.

### Quick calculations

**Quick calculation** in a column's menu adds common calculations without a formula: running total, percent of total, difference from previous, change from previous, rank, moving average, year to date and change vs last year. For calculations that depend on order (running total, previous row), choose what **Order rows by**, for example the date, and optionally **Restart in each** group.

## See how it is calculated

Every step is shown in plain language in the **Steps** list, and **Show SQL** under the grid shows the SQL that was compiled and where it ran. Sensitive data stays protected: you only ever see what your data policies allow.

![The result with its list of steps](images/en/24-analysis-steps.png)

**Copy steps as JSON** copies the steps, for example to share with a colleague or an administrator.

## Save and reopen an analysis

1. Select **Save**, give the analysis a **Name** and save. It stores the steps, never the results, and each save adds a version.
2. Later, select **Open** to find your saved analyses and those shared with you. Choose **Save as a new analysis** to branch off a copy.

![Saving an analysis](images/en/25-save-analysis.png)

Whoever opens a saved analysis sees only the data they are allowed to see, so sharing one never exposes more than it should.

## If something goes wrong

| What you see                                     | What to do                                                                                                                                                                                |
| ------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| _There is no column called …_ in the formula bar | Check the name against the column headers; use `[square brackets]` for names with spaces, dots or symbols. After a group and sum, the totals have new names such as `Sum orders.revenue`. |
| _Step failed_ in the list                        | Open the step with the pencil, fix it or switch it off with its checkbox.                                                                                                                 |
| _No models yet_                                  | No model exists to start from. Use the sample orders, or ask an editor to create one.                                                                                                     |
| Some cells show errors or are empty              | Division by zero and unknown values give empty cells, not errors. Use `ISBLANK(x)` to test for empty.                                                                                     |
| Pivot columns are cut off                        | Pick a column with fewer distinct values.                                                                                                                                                 |
