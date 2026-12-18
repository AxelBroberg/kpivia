# Contributing to Kpivia

## Workflow

1. Pick or open an issue. Every change traces to an issue.
2. Branch from `main`: `feat/<issue>-short-name`, `fix/<issue>-short-name`, `docs/...`, `chore/...`.
3. Commit with [Conventional Commits](https://www.conventionalcommits.org/) (`feat(query): add cancellation`).
4. Open a PR to `main` that links the issue (`Closes #123`) and completes the security checklist in the template.
5. CI must pass; at least one review; squash merge.

## Licence, CLA and trademark

- Kpivia is AGPL-3.0-only. Some editions are offered commercially as well (see `docs/adr/0039-open-core-model.md`), so outside contributions need a [Contributor License Agreement](CLA.md). You keep your copyright; you grant the project owner a licence that includes the right to relicense.
- To sign, write this sentence unchanged in the description of each pull request: `I have read the Kpivia Contributor License Agreement (CLA.md, version 1.0) and I agree to its terms for this contribution.` The `CLA` check fails without it. The project owner and automation accounts are exempt. No outside pull request is merged without it.
- Files under `ee/` and `web/src/ee/` carry `SPDX-License-Identifier: LicenseRef-Kpivia-Commercial`; every other file is `AGPL-3.0-only`. `scripts/check-spdx.sh` (CI job `SPDX headers`) enforces both. `internal/**` must never import `ee/` (depguard); `ee/` features are wired in through `ee.Register` from `cmd/kpivia`, and `-tags community` leaves them out. Features that already shipped never move into `ee/`.
- If your employer may have rights in your work, get their permission first (CLA section 3).
- Do not copy code from sources whose licence is incompatible with AGPL-3.0-only, and say in the PR if you reuse anything.
- The name and logo are covered by the [trademark policy](TRADEMARK.md).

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
