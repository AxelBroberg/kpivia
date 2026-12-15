# Contributing to Kpivia

## Workflow

1. Pick or open an issue. Every change traces to an issue.
2. Branch from `main`: `feat/<issue>-short-name`, `fix/<issue>-short-name`, `docs/...`, `chore/...`.
3. Commit with [Conventional Commits](https://www.conventionalcommits.org/) (`feat(query): add cancellation`).
4. Open a PR to `main` that links the issue (`Closes #123`) and completes the security checklist in the template.
5. CI must pass; at least one review; squash merge.

## Standards

- Architecture and decisions: `docs/architecture.md`, `docs/adr/`. New significant decisions get a new ADR.
- Every API endpoint declares its required permission and has an authorisation test.
- No secrets in code, tests or logs. Use the crypto service for stored secrets.
- New dependencies need a reason in the PR description (licence, maintenance, security).
- Accessibility: UI changes must pass axe checks and keyboard navigation.
