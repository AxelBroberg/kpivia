# ADR-0026: Promotion between installations is an approved, recorded, reversible push

- Status: Accepted
- Date: 2026-12-16

## Context

Teams run Kpivia more than once (test and production, or a workspace per customer) and want to move reviewed content from one to the next (#166). [ADR-0012](0012-git-sync-through-the-cli.md) and [ADR-0025](0025-git-sync-of-content.md) already make the git layout the interchange: pull from one installation, push to the other. What is missing is seeing the change before it is applied, a record that someone approved it, and a way back.

## Decision

- **An environment is an installation.** There is no environment model inside one database; promotion is `pull` from the source and `kpivia content promote` against the target, with the files in git as the reviewed artefact.
- **Diff and digest.** A plan lists the changes with the state before and after of each, shown as a text diff (`push -diff`, `promote`). Its digest is a SHA-256 over the changes themselves, so it is the same for the same files against the same target and different if either changes.
- **Approval is the digest.** `promote` without `-approve` only shows the plan and digest. `-approve DIGEST -approved-by NAME` applies it only if the plan's digest is exactly that, so what was reviewed is what is applied; if the target moved on, the push is refused and a new plan must be approved. The approver is a name the operator supplies, recorded with the promotion and in the audit log; it is not an authenticated identity. Operators who need that put the command behind a CI environment with required reviewers, which is where the approval of the files already happens.
- **Every real push is a promotion.** It is stored in `content_promotions` with all changes (before and after), in the same transaction as the change, and audited (`content.promotion.apply`).
- **Rollback restores previous versions.** `kpivia content rollback <id>` deletes what the promotion created, gives changed items their earlier content back as a new version (history is never rewritten), recreates what it deleted with the same ids, and does the same for collections. It runs once, in one transaction, and refuses if an item changed since the promotion, unless `-force`. Access grants are not part of the record, as with sync, so a recreated item starts without grants.

## Consequences

- The approver's name is as trustworthy as the operator who types it. A signed approval is a possible follow-up.
- The record holds definitions (no data); it grows with the number of promotions and may be pruned by the operator once rollback is no longer wanted.
- Rollbacks of overlapping promotions have to be done newest first, or forced.
