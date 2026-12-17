# Kpivia website (www)

Static, dependency-free marketing site in English, Swedish, German, French and Dutch (`content/<lang>.mjs`; the German, French and Dutch texts are machine drafts awaiting native-speaker review). Part of epic #187.

- `npm run build` writes `dist/`; `npm run check` also validates links, hreflang and CSP rules; `npm run preview` serves `dist/` on :4173.
- `config.mjs`: product name, URLs, demo link, prices. **All of these are undecided placeholders.** Prices stay hidden (`showPlaceholderPrices: false`) until confirmed.
- `content/en.mjs`, `content/sv.mjs`: all copy. `content/matrix.mjs`: the single feature matrix.
- No cookies. The only third party is cookieless Cloudflare Web Analytics (token in config.mjs, allowed in the CSP), so no consent banner. Anything else that stores data must be consent-gated (#194).
- The contact form is a preview and sends nothing (#192). Legal pages are drafts for lawyer review (#193).
- Theme tokens mirror `web/src/index.css`; the site follows the OS light/dark setting.
