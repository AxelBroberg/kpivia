# See where data comes from with lineage

**Lineage** shows how things in Kpivia connect: which data sources feed which models, which questions use those models, and which dashboards, alerts and reports show those questions. Use it to answer two everyday questions: "Where does this number come from?" and "What will break if I change this?"

::: tip What you need

- Access to the objects you want to look at. Lineage only shows what you are allowed to open, so something you cannot see never appears. That means the list of things affected by a change can be longer than the one you see.
  :::

## Open the lineage page

Select **Lineage** in the menu. The page draws a graph from data sources to dashboards, and you can narrow it down:

- Use **Search objects** to find a data source, table, model, question, dashboard or extract by name.
- Use the kind filter (**All**, or one kind such as **Question**) to focus on one type of object.
- Choose an object to focus on it. Select **All objects** to go back to the whole picture.

Solid lines are exact. Dashed lines come from reading saved SQL and are best effort, shown with a **Best effort** percentage: they may be incomplete or wrong, because SQL written by hand is hard to analyse completely.

## Where does this come from?

Select an object, for example a dashboard card's question. Two lists appear:

- **Depends on**: everything upstream, such as the model, table and data source behind it.
- **Used by**: everything downstream that uses it, such as dashboards, alerts and reports.

Under **Impact of a change** you see everything you can open that would be affected if the object changed, with the number of steps between them.

## Trust signals

Objects can carry badges that tell you whether to rely on them:

- **Certified**: an owner has vouched for this model.
- **Deprecated**: it is being phased out. Content built on it shows **Built on deprecated** so owners know to move.
- **Stale**: the data may be old, for example because a refresh keeps failing (**Stale: refresh failing**), the data is older than allowed (**Stale: data too old**), it was never loaded, or questions are answered from an out-of-date extract. Content built on it shows **Built on stale data**. See [extracts](extracts.md) for fixing refreshes.

Each object also shows its **Owner**, when its data was **last loaded** and when it was **last changed**.

## Before you change a model

If you may edit models, saving a change that could break other content first shows **This change affects other content**. It lists **What changes** (for example a field that is **removed**, whose **meaning changed**, or whose **source changed**) and the content you can see that depends on it, with the owners.

- Select **Go back** to rethink the change.
- Select **Save anyway** if it is intended. The owners of the affected questions, dashboards, alerts and reports are then told by email, each only about their own content (when email is set up on your server).

Administrators can also stop breaking changes to certified models altogether. If the page says a model is certified and breaking changes are not allowed, remove the certification or avoid the breaking change.

## Troubleshooting

**The page says Nothing to show yet.** Connect a data source and save models, questions or dashboards; lineage appears as they are used together.

**Object not found.** It no longer exists or you do not have access to it.

**A dependency is missing.** Dashed (best effort) lines can miss things in hand-written SQL. Ask the owner of the question, or build it with the [query builder](asking-questions.md), which gives exact links.
