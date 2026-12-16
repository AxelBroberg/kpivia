# Lineage and impact analysis

The **Lineage** page (`/lineage`) shows what feeds what, from data sources to
dashboards, and what depends on any object. See
[ADR-0018](../adr/0018-lineage.md) for the design.

## Who sees what

Lineage is built from objects the viewer can already open: data sources they
have a grant on, models (with `query.builder`), questions and dashboards they
can view, extracts (with `extracts.read`) and their own alerts and
subscriptions (everyone's for `schedules.admin`). Hidden objects never appear,
so impact can understate what a change reaches.

## Change warnings

When someone with `models.manage` saves a change to a model, the editor first
shows the breaking changes (removed fields, fields whose meaning changed, a
changed table, SQL, data source or join) and the content the person can see
that depends on them, with owners.

After a save with breaking changes, the **owners** of affected questions,
dashboards, alerts and subscriptions get one email each, listing only their
own content. This needs email to be configured (see [delivery](delivery.md));
without it nothing is sent. The person who saved is not emailed. Each run
writes one `lineage.owners_notified` audit event with counts, never
addresses.

## Blocking changes to certified models

`KPIVIA_LINEAGE_BLOCK_CERTIFIED=true` makes saving fail with 409 when a model
is certified (`certified: true`) and the save has breaking changes. Remove the
certification in the same save, or in an earlier one, to change it. Off by
default.

## Trust signals

Lineage and search show badges for **certified**, **deprecated** and **stale**
objects, and flag questions, dashboards, alerts and subscriptions built on
deprecated or stale objects.

- Mark a model `deprecated: true` (or one of its dimensions, measures or
  metrics) to flag everything that depends on it. Deprecating is not a
  breaking change, so it does not warn or notify owners.
- An extract is stale when its refresh keeps failing, it never loaded, or its
  data is older than its maximum staleness. If queries are answered from it
  (the mode of its model or data source is `extract` or `auto`), content built
  on its source is flagged stale as well.
- A data source whose schema catalogue has not synced for 72 hours is flagged
  on its own node.
