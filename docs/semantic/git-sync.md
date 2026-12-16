# Content as code: syncing models with git

Models and data policies live in the database, where the editor changes them, and can also live as YAML files in a git repository, where changes are reviewed, tested and deployed like code. `kpivia models` moves definitions between the two. See [ADR-0012](../adr/0012-git-sync-through-the-cli.md) for why it is a command and not a background integration.

## Layout

```text
analytics/
├── models/
│   ├── orders.yaml        one or more models per file, any depth
│   └── customers.yaml
└── policies.yaml          row and column policies (optional)
```

The files are the formats of [models](models.md) and [policies](policies.md). `kpivia validate models/` checks the model files offline.

## Deploying: `push`

```console
$ kpivia models push -dry-run analytics/
would be updated: orders
0 created, 1 updated, 1 unchanged, 0 deleted (dry run)
$ kpivia models push analytics/
updated: orders
0 created, 1 updated, 1 unchanged, 0 deleted
```

`push` makes the database match the files, in one transaction:

- Models are matched by name. A new name is created, a changed definition is stored as a new version, and an identical one is left alone, so pushing twice changes nothing and creates no versions.
- Stored models that are not in the files are **kept**, unless you pass `-prune`, which deletes them. Without `-prune` the files can describe just a part of the installation, for example one team's models.
- If `policies.yaml` exists, it replaces the stored policies; without it the policies are not touched.
- Everything is validated together first: the files, the models that stay, and the policies. A change that needs several steps in the editor (a new dimension and a policy on it, or removing a join together with the model it points to) goes through as one. If anything is invalid nothing is stored, and the issues are printed with the model they belong to (`orders: joins[0].model: unknown model "customers"`); the command exits 1.
- `-dry-run` does all of that and stores nothing.
- Each created, updated or deleted model and a policy change is recorded in the audit log as a system action (`semantic.model.create`, `.update`, `.delete`, `semantic.policies.update`, with `"source": "sync"`).

## Bringing editor changes back: `pull`

```console
$ kpivia models pull analytics/
wrote 2 models and the policies to analytics/
$ git -C analytics diff
```

`pull` writes the stored models, one file per model in `models/<name>.yaml`, and the policies, in the form `push` reads them. Review the diff and commit it. With `-prune` it also removes `models/*.yaml` files of models that no longer exist. A pull followed by a push is a no-op.

## In CI

Deploy when the main branch changes. The command needs the database URL and nothing else:

```yaml
# .github/workflows/deploy-models.yml
on:
  push:
    branches: [main]
    paths: [models/**, policies.yaml]
jobs:
  deploy:
    runs-on: ubuntu-latest
    environment: production
    steps:
      - uses: actions/checkout@v4
      - run: kpivia validate models/        # fast, offline, on every pull request too
      - run: kpivia models push .
        env:
          KPIVIA_DATABASE_URL: ${{ secrets.KPIVIA_DATABASE_URL }}
```

Run `kpivia validate` on pull requests, and `push` only after merging.

## Things to know

- **Who can run it.** `push` and `pull` connect to the database directly, so they are for operators and CI, not for end users, and they do not check the `models.manage`, `policies.manage` or `query.sql` permissions: whoever holds the database credentials could change the rows anyway. Keep the credentials in your CI's secret store, and use a role that can write only the semantic tables if you want to limit the blast radius.
- **Two sources of truth.** If people also edit in the UI, run `pull` regularly (or treat the editor as read-only for git-managed models); the next `push` overwrites editor changes to models in the files, as a new version, so nothing is lost from the history.
- **Concurrent changes.** `push` takes the same lock as the editor and fails if a model was changed while it ran; run it again.

## Questions, dashboards and analyses: `kpivia content`

Content is synced the same way, with its own command and directory ([ADR-0025](../adr/0025-git-sync-of-content.md)). Push the models first: content refers to them by name.

```text
analytics/
├── models/ ...
└── content/                          the root collection
    ├── grid.analysis.yaml            an item at the root
    └── sales/                        a collection
        ├── collection.yaml           its name and description
        ├── revenue-by-status.question.yaml
        ├── overview.dashboard.yaml
        └── emea/                     a nested collection
            └── collection.yaml
```

```yaml
# content/sales/revenue-by-status.question.yaml
version: 1
kind: question          # question, dashboard or analysis
id: 0198b3a2-7f1e-7c3a-9d52-5a1f0c4e8b11
name: Revenue by status
description: Orders per status
definition:             # as in the API; ids of models and data sources are names
  kind: semantic
  model: orders         # dataSource: warehouse for a SQL question
  query:
    measures: [orders.order_count]
    dimensions:
      - field: orders.status
```

```console
$ kpivia content push -dry-run analytics/
would be created: collection: Sales
would be created: question: Revenue by status
2 created, 0 updated, 0 moved, 0 unchanged, 0 deleted (dry run)
$ kpivia content push analytics/
$ kpivia content pull analytics/
wrote 1 items in 1 collections to analytics
```

- **Identity.** Items are matched by `id` and keep it, so a dashboard's `questionId` works wherever the files are pushed. A new file needs a new UUID. Collections are matched by their path of names (case-insensitive). Directory and file names are only slugs; rename them freely, and move a file to another directory to move the item.
- **Same rules as models.** One transaction; everything validated first (kind, definition, references, and that a dashboard's questions exist); `-dry-run` stores nothing; pushing twice changes nothing; changed items get a new version with the comment "Synced from git"; every change is audited as the system with `"source": "sync"`. Without `-prune` content that is not in the files stays; with it, questions, dashboards and analyses not in the files are deleted, then collections not in the files that are empty.
- **Names, not ids.** `model:` and `dataSource:` are resolved in the target installation and push fails if there is none of that name. This is what lets the same files go to a test and a production installation.
- **Not synced.** Access grants (they are per user and group): new collections and items are visible to administrators until shared in the application, and existing grants are untouched. Version history and authors stay in the database. Content of other kinds is ignored.
- **CI.** Deploy after the merge, after `kpivia models push`: `kpivia content push .` with `KPIVIA_DATABASE_URL`, and `kpivia content push -dry-run .` on pull requests against a staging installation to validate them.

## Promoting between installations and rolling back

To move reviewed content from one installation to the next (test to production), pull from the first, review the files in git, and run `promote` against the second ([ADR-0026](../adr/0026-promotion-between-installations.md)). Push the models first.

```console
$ kpivia content promote analytics/
--- updated question: Revenue by status 0198b3a2-...
  in: Sales
  name: Revenue by status
- description: Orders per status
+ description: Edited in git
  ...
1 created, 1 updated, 0 moved, 4 unchanged, 0 deleted (dry run)
plan digest: 5b0c...e41f
$ kpivia content promote -approve 5b0c...e41f -approved-by "Ada Lovelace" analytics/
$ kpivia content promotions
0198b4...  2026-12-17 09:12  2 changes, approved by Ada Lovelace
$ kpivia content rollback 0198b4...
```

- `promote` shows the diff and a digest, and stores nothing, until it is run again with `-approve` and `-approved-by`. The digest covers the changes themselves: if the files or the target changed in between, the push is refused and the new plan has to be approved.
- Every push that changes something (`push` too) is recorded as a promotion with the state of each item before and after, in the same transaction. `push -diff` shows the diff for a direct push.
- `rollback` undoes one promotion: what it created is deleted, what it changed gets its earlier content back as a new version (the history stays), what it deleted is recreated with the same id. It is one transaction and works once. If an item was changed after the promotion it refuses; roll back the newer changes first, or pass `-force` to overwrite them. Access grants are not restored.
- The approver name is recorded as given; it is not an authenticated identity. For a gate with real identities, run `promote -approve` in a CI environment with required reviewers.
