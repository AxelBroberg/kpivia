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

## Translations

- Catalogues are TypeScript files in `web/src/i18n/locales/`. `en.ts` is the source of truth for keys; every other locale must provide exactly the same keys. Plurals use i18next suffixes (`_one`, `_other`, plus `_few`, `_many` etc. where the language needs them, per `Intl.PluralRules`). Placeholders (`{{name}}`) must match English.
- To add a language: create `locales/<code>.ts` exporting `Resources`, register it in `locales/registry.ts` (code, native name, loader). Non-English locales are lazy-loaded chunks and do not count towards the initial JS budget.
- `pnpm test` runs `src/i18n/catalogue.test.ts`, which fails on missing or unused keys, empty strings, placeholder mismatches and wrong plural forms. New features must add their strings to `en.ts` and `sv.ts` in the same PR. The machine-translated locales (de, fr, nl) may lag: a missing key falls back to English at runtime and the test only logs how many keys fall back, so feature PRs never block on three translations. Translation PRs catch these up in batches; unused keys, placeholder mismatches and wrong plural forms always fail.
- Machine-translation drafts are acceptable to unblock a feature if the PR says so; a native speaker should review before a release. Keep terminology consistent within a locale and keep product and technical terms (SQL, API) untranslated.
- Regional variants (nl-BE, fr-BE, de-BE) have no catalogue of their own: they fall back to the parent language and differ only in `Intl` formats (dates, numbers, EUR currency, week start). Add a regional string override only if a Belgian term truly differs (then add a catalogue and register it).
