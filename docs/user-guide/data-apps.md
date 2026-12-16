# Collect and approve data with apps

A **data app** is a set of pages that combines charts and tables with forms and an **approval flow**. People submit numbers such as budgets or forecasts, an approver accepts or rejects them, and Kpivia keeps a trail of who did what. Other questions and dashboards can then use the approved numbers.

::: tip What you need

- To use an app: access to it (it was shared with you or you created it). What you see depends on your role: the person who built the app decides which pages, cards and actions each role gets. A missing button usually means your role does not include it.
- To build or change an app: edit access to it. Apps are defined as text (JSON) today; ask an administrator or analyst to set one up, or see the [operations guide](../operations/data-apps.md).
  :::

## Enter data

Data usually goes into an **input table**, a table that Kpivia manages and that is separate from your source systems. Who may change it is decided by an administrator. Apps and [dashboards](dashboards.md) can show an **input form** (fill in one row) or an **editable table** (change rows in place). Changes are saved with your name and time, and other questions and charts can read the table like any other data.

## Open an app

Select **Apps** in the menu and open one. An app has one or more **Pages**; if you see **Nothing to show**, none of its pages is shown to your role. Pages hold cards like a dashboard: charts, tables, forms and a list of requests.

## Ask for approval

If the app has an approval flow:

1. Under **Ask for approval**, choose a **Row** and submit it. A row can have only one open request at a time.
2. The request is **Pending** until an approver decides. Then it shows **Approved** or **Rejected**.
3. An approver approves or rejects it, and may be required to add a comment. The button names are chosen by whoever built the app. You can never decide a request you submitted yourself.
4. Anyone the app allows can add a **Comment** or **Assign** the request to a colleague.

Select **Show the trail** on a request to see every step: who **Submitted**, **Approved**, **Rejected**, **Commented** or **Assigned**, and when. The trail cannot be edited or deleted, which makes it useful as evidence.

::: warning Comments are kept
Comments stay with the trail. Do not put personal or secret information in them.
:::

## Notifications to other systems

An app can call a web address (a webhook) when an action happens, for example to post to a chat channel. That is set up by whoever builds the app; the message holds only identifiers, never row values or comments.

## Troubleshooting

**I cannot see the app, a page or a button.** Your role may not include it, or the app was not shared with you. Ask its owner.

**I cannot change the table.** Editing an input table needs a separate grant from an administrator.

**Submit is refused.** The row may already have an open request, or you are not allowed to submit for it.
