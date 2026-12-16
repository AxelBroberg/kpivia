# Reports, alerts and digests

Kpivia can bring the numbers to you. A **scheduled report** sends a saved question on a timetable. An **alert** watches a saved question and tells you when something happens. A **followed metric** sends a short digest of how a number moved and why. All three are under **Schedules** in the menu.

::: tip What you need

- A saved question for reports and alerts (see [Ask questions with the query builder](asking-questions.md)).
- Recipients can be Kpivia users. Email addresses and chat channels are offered only if your administrator has set up email, Slack or Teams.
  :::

## Who receives what

Every recipient gets only what they could open themselves. Kpivia evaluates the question once per recipient with that person's access. A recipient without access is skipped and nothing is sent to them. People without a Kpivia account, and chat channels, receive a notice with a link rather than data, unless the owner turned on **Send as owner**: then the data the owner can see is sent, so use it only when you are sure that is acceptable.

## Schedule a report

1. Select **Schedules**, then **New report** on the **Reports** tab.
2. Give it a **Name** and choose the **Saved question**. Use **Find a question** to narrow a long list. The question cannot be changed afterwards.
3. Choose the **Schedule**: every day, weekdays or Mondays at 08:00, every hour, or a **Custom cron expression** (five fields, for example `0 8 * * 1` for Mondays at 08:00; runs must be at least five minutes apart). Pick your **Time zone** so that "08:00" means your 08:00, daylight saving time included.
4. Choose an **Attachment format**: no attachment (a link only), **CSV** or **Excel (xlsx)**. Results over the size limit are sent as a link.
5. Add recipients: choose a type and a person (or address or channel) and select **Add recipient**. You can add up to 50.
6. Add a **Message** if you like, and select **Save**.

![A scheduled report for Monday mornings](images/en/40-new-report.png)

The report appears in the list with its status and **Next run**. Each row has buttons to run it now, pause or resume it, see recent runs, edit and delete.

![The list of scheduled reports](images/en/41-reports.png)

**Recent runs** shows what happened for each recipient: _Sent_, _Skipped_ (for example no access) or _Failed_, with a short code explaining why. A run is _Partly delivered_ when some recipients got it and others did not.

## Create an alert

An alert checks a saved question on a schedule and notifies the recipients when its **condition** holds.

1. Open the **Alerts** tab and select **New alert**.
2. Choose the question and a **Condition type**:
   - **Threshold**: the value compares with a fixed number, for example _Sum of orders.revenue is less than 150000_. Name the **Column**, choose how to **Aggregate** the rows (first row, sum, minimum, maximum, average or count), the **Operator** and the **Value**.
   - **Change**: the value has moved by a given percentage since the previous check, in any direction, an increase or a decrease. The first check is the baseline.
   - **Missing data**: the question returns no rows or an empty value, which often means a feed has stopped.
   - **Anomaly**: the latest point of a time series is unusual for its weekday or hour. The question must return a time column and a value column; choose a **Sensitivity**.
3. Set the **Schedule** and **Time zone** for the checks.
4. **Repeat every (minutes)** decides how often you are reminded while the alert keeps firing; 0 notifies once per change. Keep **Notify when back to normal** ticked to hear when things recover.
5. Add recipients and select **Save**.

![A threshold alert on revenue](images/en/42-new-alert.png)

![The list of alerts and their state](images/en/43-alerts.png)

An alert is _OK_, _Firing_ or _No data_. Use **Evaluate now** to check it immediately, **Snooze** to pause notifications for an hour, a day or a week while you look into it, and **History** to see state changes and which notices were sent, held back or failed.

## Follow a metric

On the **Followed metrics** tab, **Follow a metric** sends a regular digest: the value, the change since the previous period, a trend and the main drivers. Choose the **Metric** and its **Time dimension**, a **Frequency** (daily, weekly or monthly) and the hour. Leave recipients empty for a personal digest. Every message has links to change the frequency or unsubscribe.

## Channels and refresh jobs

- **Channels** are Slack, Microsoft Teams or webhook destinations that reports and alerts can use. An administrator or a user with the right permission adds them with an https address, which is stored encrypted and never shown again.
- **Refresh jobs** keep a question's results fresh in the cache for chosen users, or write them into a table. They are mostly for administrators; see [extracts](extracts.md) for how copies of data are kept fresh.

## If something goes wrong

| What you see                       | What to do                                                                                        |
| ---------------------------------- | ------------------------------------------------------------------------------------------------- |
| No email or channel type to choose | Your administrator has not set up email, Slack or Teams. Ask them; users can still be recipients. |
| A recipient shows _Skipped_        | They lack access to the question (or its data). Share it with them first.                         |
| A report did not run               | Check **Next run** and that it is not paused; a server that was down runs a missed report once.   |
| An alert never fires               | Check the column name and the operator with **Evaluate now**, and look at **History**.            |
| You get an alert too often         | Raise **Repeat every (minutes)** or snooze it.                                                    |
