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
