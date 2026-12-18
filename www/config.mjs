// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Everything undecided lives here so it is easy to change in one place.
// Nothing below is final: name, domain, company and prices are open decisions.
export const config = {
  productName: 'Kpivia', // working name
  // Public base URL. Empty until a domain is decided; canonical/hreflang links
  // are then relative-only and sitemap.xml is skipped.
  siteUrl: '',
  // Path prefix when served below a sub-path (e.g. GitHub Pages: /kpivia-www).
  basePath: process.env.WWW_BASE ?? '/',
  repoUrl: 'https://github.com/AxelBroberg/kpivia',
  // Live demo (#191). Empty = show "coming soon".
  demoUrl: 'https://demo.kpivia.com',
  // Prices are PLACEHOLDERS. While false, pricing shows "contact us" and the
  // marked placeholder figures are hidden. Flip only after Axel confirms prices.
  showPlaceholderPrices: false,
  placeholderPrices: {
    business: { eurPerMonth: 450, includedUsers: 10, eurPerExtraUser: 10 },
    enterprise: { eurPerYearFrom: 15000 },
  },
  // Business trial, talk-to-us form and checkout (#192). All empty = forms degrade to a mailto:company.email link
  // and no checkout button is shown. Only https:// URLs are accepted; the CSP (connect-src / form-action) is
  // extended to exactly these origins and nothing else.
  // licenseServiceUrl: base URL of kpivia-license-service (the site calls POST <url>/v1/trial). Its
  // KPIVIA_LS_TRIAL_ORIGIN must be set to the website origin.
  licenseServiceUrl: '',
  // contactEndpoint: URL that accepts a POST of the contact form fields (name, email, company, topic, message,
  // website = honeypot, cf-turnstile-response when Turnstile is on) and answers 2xx.
  contactEndpoint: '',
  // checkoutUrl: Stripe Payment Link / Paddle checkout URL for Business (the link target, nothing is embedded).
  checkoutUrl: '',
  // Optional Cloudflare Turnstile site key for the contact form (public). Empty = off, honeypot only. When set,
  // the CSP allows challenges.cloudflare.com (script, frame, connect) and the endpoint must verify the token.
  turnstileSiteKey: '',
  // Cloudflare Web Analytics site token (public by design, it appears in the page source).
  // Cookieless; empty disables the beacon.
  cloudflareAnalyticsToken: 'f43ff8016e074349b45f5da7a20738cb',
  // Operator details for the legal pages (#193). Edit ONLY here: every legal page reads these values
  // through {{company.*}} / {{legal.*}} tokens. Values in [SQUARE BRACKETS] are unfilled placeholders and
  // are shown highlighted on the pages until replaced. Do not invent facts: only Axel/the lawyer can fill them.
  company: {
    legalName: '[LEGAL ENTITY NAME]',
    orgNumber: '[ORGANISATION NUMBER]',
    vatNumber: '[VAT NUMBER]',
    address: '[POSTAL ADDRESS]',
    email: 'hello@kpivia.com', // already published on the live site before #193
    securityEmail: '[SECURITY CONTACT EMAIL]',
    privacyEmail: '[PRIVACY CONTACT EMAIL]',
  },
  // Terms that need a business decision. The non-bracketed values are PROPOSED defaults for the lawyer to confirm.
  legal: {
    effectiveDate: '[EFFECTIVE DATE]',
    governingLaw: 'Swedish law',
    court: '[COURT OF JURISDICTION]',
    liabilityCap: '[LIABILITY CAP, e.g. fees paid in the previous 12 months]',
    refundDays: '30', // proposed money-back period for a first annual purchase (B2B)
    consumerWithdrawalDays: '14', // statutory minimum for consumers (distance selling)
    supportHours: '09:00-17:00 Swedish time on Swedish business days',
    // Proposed first-response targets, by severity (1 = production down, 2 = major impairment, 3 = other).
    sla: { s1b: '1 business day', s1e: '4 business hours', s2b: '2 business days', s2e: '1 business day', s3b: '3 business days', s3e: '2 business days' },
  },
};
