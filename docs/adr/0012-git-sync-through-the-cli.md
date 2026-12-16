# ADR-0012: Git sync of models is a CLI the operator runs, not an integration

- Status: Accepted
- Date: 2026-12-15

## Context

Teams want semantic models and data policies reviewed in pull requests and deployed from git (#34). Kpivia could watch a repository itself (a webhook or a poller with a deploy key), or leave git to the operator and offer the two operations on files.

## Decision

- **A command, not a service.** `kpivia models push <dir>` applies a directory to the database and `kpivia models pull <dir>` writes the database to a directory. Git, review, branch protection and the trigger (CI on merge) stay with the tools that already do them well. Kpivia stores no repository credentials and makes no outbound git connections, which fits its secure defaults and its air-gapped deployments.
- **A fixed layout.** `models/**/*.y?ml` and an optional `policies.yaml`, in the formats the editor and `kpivia validate` already use. Policies are a separate file because they have a separate permission and lifecycle.
- **One transaction, validated as a whole.** Push validates the files together with the models that stay and the policies, and applies everything or nothing. This is why it needs store support (`Store.Sync`) and is not a loop over the editor's create and update calls, where an intermediate state could be invalid.
- **Declarative and idempotent.** Models are matched by name; unchanged ones create no version; deletion is opt-in (`-prune`), so a directory can describe part of an installation.
- **Operator trust.** The commands use database credentials like `kpivia migrate` and `kpivia audit`, record audit events as the system, and bypass per-user permissions. Authorisation is whoever may run CI with the database secret.

## Consequences

- No UI for connecting a repository, and no automatic pull of editor changes into git: that is a scheduled `pull` plus a commit in the operator's CI, documented in `docs/semantic/git-sync.md`.
- Editor changes to a git-managed model are overwritten by the next push (kept in the version history). Teams should pick one place to edit; a per-model "managed by git" lock in the editor is a possible follow-up.
- Renaming a model in git is a create plus (with `-prune`) a delete, since identity is the name.
