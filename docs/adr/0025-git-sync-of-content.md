# ADR-0025: Git sync of content: ids kept, references by name

- Status: Accepted
- Date: 2026-12-16

## Context

[ADR-0012](0012-git-sync-through-the-cli.md) put models and policies in git with a CLI the operator runs. Questions, dashboards, analyses and documents (#165, #167, #368) have the same need, with two differences. Models are identified by name; content items are not: names are free text and may repeat. And their definitions refer to other things by database id (a question to its model or data source, a dashboard to its questions, a document's SQL query to its data source), and ids differ between installations, which is what environment promotion (#166) needs to cross.

## Decision

- **Same shape as ADR-0012.** `kpivia content push [-prune] [-dry-run] <dir>` and `kpivia content pull [-prune] <dir>`: a command, no stored repository credentials, one transaction, validated as a whole, idempotent, audited as the system, operator trust. Implemented in `internal/content/gitsync`.
- **Layout.** `content/` is the root collection. A directory is a collection, with `collection.yaml` for its real name and description (the directory name is only a slug). An item is `<slug>.<kind>.yaml` with `id`, `name`, `description` and `definition`. File names carry no meaning.
- **Items keep their id.** The id is the identity of an item, so renames, moves and edits are updates, and a dashboard's `questionId` is valid in every installation the files are pushed to. Push creates a missing item with the id in the file. Collections have no id in files; their identity is the path of names, which the database already keeps unique per parent.
- **References to models and data sources are names.** `modelId` is written `model: orders` and `dataSourceId` `dataSource: warehouse` (in questions, in SQL queries stored in documents and in dashboard filter mappings). Push resolves them in the target installation and rejects a name that matches nothing. An id with no model (deleted) is written as it is. Semantic queries and analyses already use `model.field` names.
- **Access is not synced.** Grants are per user and group and differ by installation. Created collections and items start without grants (administrators see them); pull and push leave existing grants alone. Prune also removes the grants of what it deletes, as the API does. Pushing grants by group name is a possible follow-up.
- **Scope of prune.** Only questions, dashboards, analyses and documents and then empty collections are pruned; items of other kinds are neither exported nor deleted.
- **Dashboards must not dangle.** A dashboard card using a question that is neither in the files nor stored (and not pruned) is a validation error.

## Consequences

- Moving content between installations is `pull` there and `push` here, provided models and data sources with the same names exist. Models should be pushed first (`kpivia models push`).
- Hand-editing ids is not needed, but a new file needs a fresh UUID (any generator). Copying a file to make a variant needs a new id.
- Editor changes to git-managed content are overwritten by the next push (kept in the version history), as with models.
- Version comments of pushed versions read "Synced from git"; the author of a version is empty, as the system made it.

## Documents

Documents (ADR-0029) are synced like analyses: `<slug>.document.yaml`, validated with `content.ValidateDocument`, pruned with the other kinds. Semantic queries in a document name fields as `model.field` and need no translation; a stored SQL query's `dataSourceId` is written `dataSource: <name>`. Reports are not synced yet.
