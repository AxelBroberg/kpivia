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
  // Cloudflare Web Analytics site token (public by design, it appears in the page source).
  // Cookieless; empty disables the beacon.
  cloudflareAnalyticsToken: 'f43ff8016e074349b45f5da7a20738cb',
  // Operator details for legal pages: undecided, shown as TODO.
  company: { name: 'TODO: legal entity', orgNumber: 'TODO', address: 'TODO', email: 'TODO' },
};
