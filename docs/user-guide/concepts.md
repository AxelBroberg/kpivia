# Key concepts

A few words come back throughout Kpivia. This page explains them in the order you meet them.

## Data source

A **data source** is a database or a set of files that Kpivia can read, for example your company's PostgreSQL database or an uploaded spreadsheet. Kpivia only reads from it and never changes your data. Data sources are added by people with the right permission, usually an administrator. Everyone else sees only what they are allowed to.

## Model

A **model** describes a table in business words. It says which columns you can **group by** (for example country, order date or sales channel) and which numbers you can **add up** (for example revenue or number of orders). Because a model is defined once, "revenue" means the same thing in every chart, dashboard and alert.

You choose from the model's fields in the query builder. If there are no models yet, ask a colleague with the editor role to create one, or use the SQL editor in the meantime.

## Question

A **question** is one saved query with its chart settings: "Revenue by month", "Orders by sales channel". It stores how to get the answer, not the answer itself, so it is always up to date when you open it. You ask questions in the **query builder** (point and click) or the **SQL editor** (for people who write SQL).

## Collection

A **collection** is a folder for questions and dashboards. Collections also control who may see their content. A question saved without a collection is private to you (and administrators) until you move it into one.

## Dashboard

A **dashboard** arranges several questions on one page, with shared filters, so a team can see the numbers it cares about together.

## Where things are

| Where            | What you do there                                        |
| ---------------- | -------------------------------------------------------- |
| **Home**         | See the three steps to get started.                      |
| **Explore**      | Ask a question with the query builder or the SQL editor. |
| **Dashboards**   | Open and build dashboards.                               |
| **Collections**  | Find saved questions and dashboards.                     |
| **Schedules**    | Reports and alerts sent to you.                          |
| **Data sources** | See and add what Kpivia can query.                       |
| **Models**       | Define fields and metrics for the query builder.         |
