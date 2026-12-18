# Kpivia website (www)

Static, dependency-free marketing site in English, Swedish, German, French and Dutch (`content/<lang>.mjs`; the German, French and Dutch texts are machine drafts awaiting native-speaker review). Part of epic #187.

- `npm run build` writes `dist/`; `npm run check` also validates links, hreflang and CSP rules; `npm run preview` serves `dist/` on :4173.
- `config.mjs`: product name, URLs, demo link, prices. **All of these are undecided placeholders.** Prices stay hidden (`showPlaceholderPrices: false`) until confirmed.
- `content/en.mjs`, `content/sv.mjs`: all copy. `content/matrix.mjs`: the single feature matrix.
- No cookies. The only third party is cookieless Cloudflare Web Analytics (token in config.mjs, allowed in the CSP), so no consent banner. Anything else that stores data must be consent-gated (#194).
- Legal pages (#193) are drafts for lawyer review.
- Theme tokens mirror `web/src/index.css`; the site follows the OS light/dark setting.

## Legal pages (#193)

- Privacy, cookies, website terms, Commercial License/EULA, support and SLA, DPA with sub-processor list, refunds, company details (`imprint`), accessibility and trademark. Text lives in `content/legal-en.mjs` and `content/legal-sv.mjs`; German, French and Dutch show the English text (legal text is not machine-translated). All are linked from the footer and listed in `sitemap.xml` (generated when `siteUrl` is set). Every page carries a visible "Draft, pending legal review" notice.
- Facts only the owner knows live once in `config.mjs` (`company.*`, `legal.*`) and are inserted through `{{company.legalName}}`-style tokens. Unfilled values are written `[LIKE THIS]` and rendered highlighted. Search the built `dist/` for `class="todo"` to see what is still open.
- Body format: string or array of strings; `"- "` prefix makes a list item; `{ table: { head, rows } }` makes a table.

## Trial, contact form and checkout (#192)

- Pages: `trial` (30-day Business key request), `contact` (talk to us) and a Business block on `pricing` (trial, buy, talk to us). Copy in `content/commerce-en.mjs` and `content/commerce-sv.mjs`; German, French and Dutch show the English text (lang-tagged), like the legal pages.
- Everything is configured in `config.mjs` and is empty by default: `licenseServiceUrl` (base URL of kpivia-license-service; the page POSTs JSON to `<url>/v1/trial` and the service's `KPIVIA_LS_TRIAL_ORIGIN` must be this site's origin), `contactEndpoint` (accepts a POST of `name, email, company, topic, message, consent, website` and answers 2xx; also works as a plain form post without JavaScript), `checkoutUrl` (Stripe Payment Link or Paddle checkout; a plain link, nothing is embedded) and `turnstileSiteKey`.
- When a value is unset the feature degrades: the form is replaced by a `mailto:` link to `company.email` and no buy button is shown. Nothing is sent anywhere by default.
- Spam: a hidden honeypot field (`website`) on both forms; the license service adds its own rate limits and caps. No reCAPTCHA. Optional Cloudflare Turnstile on the contact form (`turnstileSiteKey`): the contact endpoint must verify `cf-turnstile-response` server side. The trial endpoint does not verify Turnstile, so the trial form never uses it.
- CSP stays strict (`build.mjs`): `connect-src` is extended only with the origins of `licenseServiceUrl`/`contactEndpoint`, `form-action` only with the `contactEndpoint` origin, and `challenges.cloudflare.com` (script, frame, connect) only when both `contactEndpoint` and `turnstileSiteKey` are set. URLs must be `https://`. No inline script or style; the client code is `static/site.js` (no cookies, no storage, `credentials: omit`). Status messages use an `aria-live` region.
- The pricing FAQ still says plans cannot be bought yet; update it when `checkoutUrl` goes live.
