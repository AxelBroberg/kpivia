# Build and use dashboards

A **dashboard** brings several saved questions and notes together on one page, with shared filters, so a team can look at the same numbers. Dashboards show current data every time they are opened: they store the questions, not the results.

::: tip What you need

- At least one [saved question](asking-questions.md#save-the-question). Dashboards are built from questions.
- To build or change a dashboard: permission to edit it (you created it, or it was shared with you as **Can edit**). To only look at one, **Can view** is enough.
  :::

## Create a dashboard

1. Select **Dashboards** in the menu, then **New dashboard**.
2. Give it a **Name** and select **New dashboard** in the dialog.

![The dialog for a new dashboard](images/en/30-new-dashboard.png)

You land in edit mode on a first tab called **Overview**. Existing dashboards are listed on the **Dashboards** page.

![The list of dashboards](images/en/30-dashboards.png)

## Add cards

Select **Add card** and choose:

- **Question card** to show a saved question. Pick it from the list under **Choose a question**. Only questions you may open are listed.
- **Text card** for headings and explanations. Select the pencil, or **Edit text**, to write in Markdown: headings, lists, bold, italics, code and links. HTML is shown as plain text.

Each card has a handle at its top left. **Drag** it to move the card; drag the bottom-right corner to resize it. The icons on a card duplicate or remove it, and a question card has **Show as table** to see the numbers behind the chart.

Use **Add tab** for a second page (for example "Sales" and "Operations"), and rename or remove a tab with the field and button above the cards.

![A dashboard in edit mode with two charts and a text card](images/en/31-dashboard-edit.png)

## Add filters

A **dashboard filter** narrows every card at once. Select **Edit filters**, then **Add filter**.

1. Give the filter a **Name**, for example "Country".
2. Choose the **Type** (text, number, date or yes/no) and how it **Matches**: _is_, _is not_, _is one of_, _is none of_, _contains_ or _starts with_ for text, and _is greater than_, _is at least_, _is between_ and so on for numbers and dates.
3. Under **Applies to**, select **Add model** and choose the model and the field to filter in it. Cards that come from a model without a mapped field are left unfiltered.
4. Select **Save filter**, then **Done**.

![Adding a country filter that applies to the orders model](images/en/32-dashboard-filter.png)

When you are happy, select **Save**. Select **Discard changes** to throw away what you did since the last save. If someone else saved the dashboard meanwhile, Kpivia tells you to reload.

## Use a dashboard

Open it from **Dashboards**. Filters appear above the cards: set one and every card updates; **Clear filters** resets them. Viewers' filter choices are not saved to the dashboard.

![The finished dashboard](images/en/33-dashboard-view.png)

- **Full screen** shows the dashboard without the menu, for a meeting.
- **TV mode** shows it full screen and rotates through the tabs on its own, for a wall display.
- **Edit** (if you have permission) switches to edit mode.
- A card that shows _This card could not load_ has a problem with its question; one that says _You do not have access to this question_ uses a question you may not open. Ask its owner or your administrator.

### What-if parameters

If your models declare parameters (for example an assumed growth rate), a dashboard editor can add **What-if parameters**. Viewers move a slider or type a value and the cards recalculate; the values are not saved. Use **Reset parameters** to return to the defaults.

## Input forms and tables

Editors can also add an **input form** or an **editable table** so that people enter numbers, such as targets or budgets, that other cards use. Who may change the data is set by an administrator; see the administrator documentation on [input tables](../operations/input-tables.md).

## Keep track of changes

Every save creates a new version, so earlier states are kept. Deleting a dashboard (**Delete dashboard**) also deletes its history and cannot be undone.

## If something goes wrong

| What you see                                          | What to do                                                                                |
| ----------------------------------------------------- | ----------------------------------------------------------------------------------------- |
| _This dashboard does not exist or you cannot open it_ | The link is wrong, or nobody shared it with you. Ask the owner to [share it](sharing.md). |
| A card is empty after filtering                       | Nothing matches the filter, or the card's model is not mapped in **Edit filters**.        |
| _Someone else saved this dashboard_                   | Reload the page to see their version, then redo your change.                              |
| Numbers differ from a colleague's                     | You may see different data: your [data policies](../semantic/policies.md) apply to you.   |
