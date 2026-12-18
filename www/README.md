# Kpivia website (www)

Static, dependency-free marketing site in English, Swedish, German, French and Dutch (`content/<lang>.mjs`; the German, French and Dutch texts are machine drafts awaiting native-speaker review). Part of epic #187.

- `npm run build` writes `dist/`; `npm run check` also validates links, hreflang and CSP rules; `npm run preview` serves `dist/` on :4173.
- `config.mjs`: product name, URLs, demo link, prices. **All of these are undecided placeholders.** Prices stay hidden (`showPlaceholderPrices: false`) until confirmed.
- `content/en.mjs`, `content/sv.mjs`: all copy. `content/matrix.mjs`: the single feature matrix.
- No cookies. The only third party is cookieless Cloudflare Web Analytics (token in config.mjs, allowed in the CSP), so no consent banner. Anything else that stores data must be consent-gated (#194).
- The contact form is a preview and sends nothing (#192). Legal pages (#193) are drafts for lawyer review.
- Theme tokens mirror `web/src/index.css`; the site follows the OS light/dark setting.

## Legal pages (#193)

- Privacy, cookies, website terms, Commercial License/EULA, support and SLA, DPA with sub-processor list, refunds, company details (`imprint`), accessibility and trademark. Text lives in `content/legal-en.mjs` and `content/legal-sv.mjs`; German, French and Dutch show the English text (legal text is not machine-translated). All are linked from the footer and listed in `sitemap.xml` (generated when `siteUrl` is set). Every page carries a visible "Draft, pending legal review" notice.
- Facts only the owner knows live once in `config.mjs` (`company.*`, `legal.*`) and are inserted through `{{company.legalName}}`-style tokens. Unfilled values are written `[LIKE THIS]` and rendered highlighted. Search the built `dist/` for `class="todo"` to see what is still open.
- Body format: string or array of strings; `"- "` prefix makes a list item; `{ table: { head, rows } }` makes a table.
