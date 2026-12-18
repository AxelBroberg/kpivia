// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Dependency-free static site generator. `node build.mjs` writes dist/;
// `--check` builds and validates (internal links, hreflang, no inline code).
import { mkdirSync, rmSync, writeFileSync, cpSync, readFileSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { config } from './config.mjs';
import { matrix } from './content/matrix.mjs';
import en from './content/en.mjs';
import sv from './content/sv.mjs';
import de from './content/de.mjs';
import fr from './content/fr.mjs';
import nl from './content/nl.mjs';
import legalEn from './content/legal-en.mjs';
import legalSv from './content/legal-sv.mjs';
import commerceEn from './content/commerce-en.mjs';
import commerceSv from './content/commerce-sv.mjs';

const langs = { en, sv, de, fr, nl };
// Small inline SVG flags (no emoji, which Windows does not render as flags).
const flags = {
  en: '<svg viewBox="0 0 60 40" width="24" height="16" aria-hidden="true" focusable="false"><rect width="60" height="40" fill="#012169"/><path d="M0 0l60 40M60 0L0 40" stroke="#fff" stroke-width="8"/><path d="M0 0l60 40M60 0L0 40" stroke="#C8102E" stroke-width="3"/><path d="M30 0v40M0 20h60" stroke="#fff" stroke-width="12"/><path d="M30 0v40M0 20h60" stroke="#C8102E" stroke-width="7"/></svg>',
  sv: '<svg viewBox="0 0 16 10" width="24" height="15" aria-hidden="true" focusable="false"><rect width="16" height="10" fill="#006AA7"/><path d="M5.5 0v10M0 5h16" stroke="#FECC00" stroke-width="2"/></svg>',
};
flags.de = '<svg viewBox="0 0 5 3" width="24" height="14" aria-hidden="true" focusable="false"><rect width="5" height="3" fill="#FFCE00"/><rect width="5" height="2" fill="#DD0000"/><rect width="5" height="1" fill="#000"/></svg>';
flags.fr = '<svg viewBox="0 0 3 2" width="24" height="16" aria-hidden="true" focusable="false"><rect width="3" height="2" fill="#ED2939"/><rect width="2" height="2" fill="#fff"/><rect width="1" height="2" fill="#002395"/></svg>';
flags.nl = '<svg viewBox="0 0 9 6" width="24" height="16" aria-hidden="true" focusable="false"><rect width="9" height="6" fill="#21468B"/><rect width="9" height="4" fill="#fff"/><rect width="9" height="2" fill="#AE1C28"/></svg>';
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const base = config.basePath.replace(/\/?$/, '/');
// Legal texts exist in English and Swedish only; other languages show the English text (lang-tagged).
const legalByLang = { en: legalEn, sv: legalSv };
const legalPages = ['privacy', 'cookies', 'terms', 'license', 'support', 'dpa', 'refund', 'imprint', 'accessibility', 'trademark'];
// Trial, contact form and checkout copy: English and Swedish; other languages show English (lang-tagged).
const commerceByLang = { en: commerceEn, sv: commerceSv };
const getCommerce = (t) => commerceByLang[t.lang] ?? commerceEn;
const commerceLang = (t) => (commerceByLang[t.lang] ? '' : ' lang="en"');
const getLegal = (t) => legalByLang[t.lang] ?? legalEn;
const footerOf = (t) => ({ ...en.footer, ...t.footer });
// Fill {{company.x}} / {{legal.x}} from config.mjs. Unfilled [BRACKET] values and inline [BRACKET] notes are highlighted.
const fill = (s) => esc(s.replace(/\{\{([\w.]+)\}\}/g, (_, k) => k.split('.').reduce((o, p) => o?.[p], config) ?? `[MISSING ${k}]`))
  .replace(/\[[^\]]+\]/g, (m) => `<span class="todo">${m}</span>`);
const articlePages = ['product', 'security', 'compare'];
const pages = ['index', 'product', 'security', 'compare', 'features', 'pricing', 'demo', 'contact', 'trial', 'privacy', 'cookies', 'terms', 'license', 'support', 'dpa', 'refund', 'accessibility', 'trademark', 'imprint'];
const href = (lang, page) => `${base}${lang}/${page === 'index' ? '' : page + '.html'}`;

// Strict CSP: no inline script/style, no third-party origins, no framing.
// Only Cloudflare Web Analytics (cookieless) is allowed as a third party, and only when configured.
const cf = config.cloudflareAnalyticsToken;
// Optional endpoints (#192). Only https:// URLs; each is reduced to its origin for the CSP.
const httpsUrl = (name, v) => {
  if (!v) return '';
  let u;
  try { u = new URL(v); } catch { throw new Error(`config.${name} is not a valid URL`); }
  if (u.protocol !== 'https:') throw new Error(`config.${name} must be an https:// URL`);
  return u.href;
};
const licenseUrl = httpsUrl('licenseServiceUrl', config.licenseServiceUrl).replace(/\/$/, '');
const contactUrl = httpsUrl('contactEndpoint', config.contactEndpoint);
const checkoutUrl = httpsUrl('checkoutUrl', config.checkoutUrl);
const originOf = (u) => (u ? new URL(u).origin : '');
const ts = config.turnstileSiteKey;
const turnstile = 'https://challenges.cloudflare.com';
const connectSrc = [...new Set([cf && 'https://cloudflareinsights.com', originOf(licenseUrl), originOf(contactUrl), contactUrl && ts && turnstile].filter(Boolean))];
const csp = `default-src 'none'; img-src 'self'; style-src 'self'; script-src 'self'${cf ? ' https://static.cloudflareinsights.com' : ''}${contactUrl && ts ? ' ' + turnstile : ''}; connect-src ${connectSrc.join(' ') || "'none'"}${contactUrl && ts ? ` ; frame-src ${turnstile}` : ''}; form-action ${originOf(contactUrl) || "'none'"}; base-uri 'none'`.replace(' ; ', '; ');

function layout(t, page, title, body) {
  const url = (l) => href(l, page);
  const link = (p, label) => `<a href="${href(t.lang, p)}"${p === page ? ' aria-current="page"' : ''}>${esc(label)}</a>`;
  const links = ['product', 'security', 'compare', 'features', 'pricing', 'demo', 'contact'].map((p) => link(p, t.nav[p])).join('');
  return `<!doctype html>
<html lang="${t.lang}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="${csp}">
<meta name="referrer" content="no-referrer">
<meta name="robots" content="noindex">
<meta name="description" content="${esc(t.meta.tagline)}">
<title>${esc(title)} · ${config.productName}</title>
<link rel="icon" href="${base}favicon.svg" type="image/svg+xml">
<link rel="stylesheet" href="${base}style.css">
${Object.keys(langs).map((l) => `<link rel="alternate" hreflang="${l}" href="${url(l)}">`).join('\n')}
<link rel="alternate" hreflang="x-default" href="${url('en')}">
</head>
<body>
<a class="skip" href="#main">${esc(t.skip)}</a>
<div class="banner" role="note">${esc(t.draftBanner)}</div>
<header class="bar">
<a class="logo" href="${href(t.lang, 'index')}">${config.productName}</a>
<nav class="desk" aria-label="Main">${links}</nav>
<div class="tools">
<details class="lang"><summary aria-label="${esc(t.nav.language)}: ${esc(t.label)}">${flags[t.lang]}</summary>
<ul>${Object.entries(langs).map(([k, v]) => `<li><a href="${url(k)}" hreflang="${k}" lang="${k}" aria-label="${esc(v.label)}"${k === t.lang ? ' aria-current="true"' : ''}>${flags[k]}</a></li>`).join('')}</ul></details>
<details class="menu"><summary aria-label="${esc(t.nav.menu)}"><span class="bars" aria-hidden="true"></span></summary>
<nav aria-label="${esc(t.nav.menu)}">${links}</nav></details>
</div>
</header>
<main id="main" class="wrap">
${body}
</main>
<footer class="wrap foot">
<span>${esc(t.meta.tagline)}</span>
<nav aria-label="${esc(footerOf(t).legal)}">${legalPages.map((p) => link(p, footerOf(t)[p])).join('')}<a href="${config.repoUrl}" rel="noopener noreferrer">${esc(t.footer.source)}</a></nav>
</footer>
${page === 'contact' && contactUrl && ts ? `<script src="${turnstile}/turnstile/v0/api.js" async defer></script>\n` : ''}<script src="${base}site.js" defer></script>
${cf ? `<script type="module" src="https://static.cloudflareinsights.com/beacon.min.js" data-cf-beacon='{"token": "${cf}"}'></script>\n` : ''}</body>
</html>
`;
}

const cards = (items) => `<div class="grid">${items.map(([h, p]) => `<section class="card"><h3>${esc(h)}</h3><p>${esc(p)}</p></section>`).join('')}</div>`;

const contourSvg = (n, cls) => `<svg class="contours ${cls}" viewBox="0 0 1200 600" preserveAspectRatio="none" aria-hidden="true">${Array.from({ length: n }, (_, i) => {
  const y = 40 + i * (520 / n);
  let d = `M0 ${y}`;
  for (let x = 100; x <= 1200; x += 100) d += ` L${x} ${(y + Math.sin(x / 190 + i * 0.35) * (30 + i * 2.2)).toFixed(1)}`;
  return `<path d="${d}"/>`;
}).join('')}</svg>`;
const pageHead = (idx, title, lead) => `<header class="ph"><p class="idx">(${idx})</p><h1 class="ph-h">${esc(title)}</h1>${lead ? `<p class="ph-lead">${esc(lead)}</p>` : ''}</header>`;
const ctaField = (t) => `<section class="field full final2"><div class="wrap">${contourSvg(18, 'c-b')}<h2 class="giant">${esc(t.landing.ctaTitle)}</h2><p>${esc(t.landing.ctaText)}</p><p class="cta"><a class="btn big light" href="${href(t.lang, 'demo')}">${esc(t.home.cta1)}</a> <a class="btn big ghost3" href="${href(t.lang, 'contact')}">${esc(t.home.cta2)}</a></p></div></section>`;


const mailto = (subject, body) => `mailto:${config.company.email}?subject=${encodeURIComponent(subject)}${body ? `&body=${encodeURIComponent(body)}` : ''}`;
const mailLink = (text, subject, body) => `<a class="btn" href="${esc(mailto(subject, body))}">${esc(text)}</a>`;
const privacyNote = (t, text) => `${esc(text)} <a href="${href(t.lang, 'privacy')}">${esc(t.footer.privacy)}</a>`;
const businessBlock = (t) => {
  const k = getCommerce(t).checkout;
  const buy = checkoutUrl
    ? `<a class="btn big" href="${esc(checkoutUrl)}" rel="noopener noreferrer">${esc(k.buy)}</a>`
    : '';
  return `<section class="blk buy"${commerceLang(t)}><h2 class="sub">${esc(k.heading)}</h2><p>${esc(k.text)}</p>
<p class="cta"><a class="btn big" href="${href(t.lang, 'trial')}">${esc(k.trial)}</a> ${buy} <a class="btn big ghost2" href="${href(t.lang, 'contact')}">${esc(k.talk)}</a></p>
<p class="fine">${esc(checkoutUrl ? k.buyNote : k.noBuy)}</p></section>`;
};

const render = {
  index: (t) => {
    const h = t.home, l = t.landing;
    const list = (items) => `<ul class="tlist">${items.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>`;
    const visual = {
      model: `<img src="${base}img/model.webp" width="1400" height="1001" loading="lazy" decoding="async" alt="">`,
      bars: `<img src="${base}img/chart.webp" width="1100" height="638" loading="lazy" decoding="async" alt="">`,
      shield: list(l.lists.sec),
      code: list(l.lists.dep),
    };

    const contour = (n, cls) => `<svg class="contours ${cls}" viewBox="0 0 1200 600" preserveAspectRatio="none" aria-hidden="true">${Array.from({ length: n }, (_, i) => {
      const y = 40 + i * (520 / n);
      let d = `M0 ${y}`;
      for (let x = 100; x <= 1200; x += 100) d += ` L${x} ${(y + Math.sin(x / 190 + i * 0.35) * (30 + i * 2.2)).toFixed(1)}`;
      return `<path d="${d}"/>`;
    }).join('')}</svg>`;
    const labels = l.labels;
    const marquee = [...l.trust, ...l.trust].map((x) => `<span>${esc(x)}</span>`).join('');
    return `<section class="hero3">
<h1 class="split"><span class="l"><i>${esc(l.h1a)}</i></span><span class="r"><i>${esc(l.h1b)}</i></span></h1>
<p class="cap c1">${esc(l.sub)}</p><p class="cap c2">${esc(l.badge)}</p>
<p class="cta"><a class="btn big" href="${href(t.lang, 'demo')}">${esc(h.cta1)}</a> <a class="btn big ghost2" href="${href(t.lang, 'contact')}">${esc(h.cta2)}</a></p>
<div class="shot"><img src="${base}img/hero-dark.webp" width="1600" height="1000" alt="${esc(l.shotAlt)}" fetchpriority="high"></div>
</section>
<div class="marquee" aria-hidden="true"><div class="track">${marquee}</div></div>
<ul class="sr">${l.trust.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
<section class="sec"><p class="idx">(01) ${esc(labels[0])}</p><h2 class="sec-h big">${esc(l.bentoTitle)}</h2>
<div class="bento">${l.bento.map(([a, b, v], i) => `<article class="tile t${i}"><span class="tn">0${i + 1}</span><div class="tv">${visual[v]}</div><h3>${esc(a)}</h3><p>${esc(b)}</p></article>`).join('')}</div></section>
<section class="field full"><div class="wrap">${contour(26, 'c-a')}<p class="idx">(02) ${esc(labels[1])}</p><h2 class="sec-h big">${esc(l.howTitle)}</h2>
<ol class="steps">${l.steps.map(([a, b], i) => `<li><span class="num">0${i + 1}</span><h3>${esc(a)}</h3><p>${esc(b)}</p></li>`).join('')}</ol></div></section>
<section class="sec"><p class="idx">(03) ${esc(labels[2])}</p><h2 class="sec-h big">${esc(l.cmpTitle)}</h2>
<div class="scroll"><table class="cmp"><thead><tr><th scope="col"><span class="sr">${esc(t.pricing.feature)}</span></th>${l.cmpCols.map((c, i) => `<th scope="col"${i === 0 ? ' class="us"' : ''}>${esc(c)}</th>`).join('')}</tr></thead><tbody>${l.cmpRows.map(([r, v]) => `<tr><th scope="row">${esc(r)}</th>${v.map((x, i) => `<td${i === 0 ? ' class="us"' : ''}><span class="m ${x}" >${esc(l.cmpLegend[x])}</span></td>`).join('')}</tr>`).join('')}</tbody></table></div>
<p class="fine">${esc(l.cmpNote)}</p></section>
<section class="field full final2"><div class="wrap">${contour(18, 'c-b')}<h2 class="giant">${esc(l.ctaTitle)}</h2><p>${esc(l.ctaText)}</p><p class="cta"><a class="btn big light" href="${href(t.lang, 'demo')}">${esc(h.cta1)}</a> <a class="btn big ghost3" href="${href(t.lang, 'contact')}">${esc(h.cta2)}</a></p></div></section>`;
  },
  features: (t) => {
    const f = t.features;
    const row = (m, i) => {
      const [h, p] = f.items[m.id];
      return `<li class="row"><span class="tn">${String(i + 1).padStart(2, '0')}</span><h3>${esc(h)}</h3><p>${esc(p)}</p></li>`;
    };
    const avail = matrix.filter((m) => m.status === 'available');
    const plan = matrix.filter((m) => m.status === 'planned');
    return `${pageHead('01', f.title, f.lead)}
<section class="blk"><h2 class="sub"><span class="tag available">${esc(f.available)}</span></h2><ol class="rows">${avail.map(row).join('')}</ol></section>
<section class="blk"><h2 class="sub"><span class="tag planned">${esc(f.planned)}</span></h2><ol class="rows">${plan.map((m, i) => row(m, i + avail.length)).join('')}</ol></section>
${ctaField(t)}`;
  },
  pricing: (t) => {
    const p = t.pricing;
    const show = config.showPlaceholderPrices;
    const plan = (id) => {
      const [name, price, desc] = p.plans[id];
      const extra = show && id !== 'community'
        ? `<p class="placeholder"><strong>${esc(p.placeholderNote)}</strong> ${esc(p[id](config.placeholderPrices[id]))}</p>` : '';
      return `<section class="plan${id === 'business' ? ' hot' : ''}"><h3>${esc(name)}</h3><p class="price">${esc(price)}</p><p>${esc(desc)}</p>${extra}</section>`;
    };
    const tiers = ['community', 'business', 'enterprise'];
    const rows = matrix.map((m) => `<tr><th scope="row">${esc(t.features.items[m.id][0])}${m.status === 'planned' ? ` <span class="tag planned">${esc(t.features.planned)}</span>` : ''}</th>${tiers.map((x) => {
      const on = m.tiers.includes(x);
      return `<td><span class="m ${on ? 'y' : 'n'}" >${esc(on ? p.yes : p.no)}</span></td>`;
    }).join('')}</tr>`).join('');
    return `${pageHead('02', p.title, p.lead)}
<div class="plans">${tiers.map(plan).join('')}</div>
<section class="blk"><h2 class="sub">${esc(p.matrix)}</h2>
<div class="scroll"><table class="cmp"><thead><tr><th scope="col"><span class="sr">${esc(p.feature)}</span></th>${tiers.map((x) => `<th scope="col">${esc(p.plans[x][0])}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table></div></section>
${businessBlock(t)}
<section class="blk"><h2 class="sub">${esc(p.faqTitle)}</h2>${p.faq.map(([q, a]) => `<details class="faq"><summary>${esc(q)}</summary><p>${esc(a)}</p></details>`).join('')}</section>
${ctaField(t)}`;
  },
  demo: (t) => {
    const d = t.demo;
    const action = config.demoUrl
      ? `<a class="btn big light" href="${esc(config.demoUrl)}" rel="noopener noreferrer">${esc(d.open)}</a>`
      : `<p class="soon">${esc(d.soon)}</p><a class="btn big light" href="${href(t.lang, 'contact')}">${esc(t.home.cta2)}</a>`;
    return `<section class="field full demo"><div class="wrap">${contourSvg(30, 'c-a')}<p class="idx">(03)</p><h1 class="giant">${esc(d.title)}</h1><p class="ph-lead">${esc(d.lead)}</p><div class="cta">${action}</div>${config.demoUrl ? `<p class="ph-lead">${esc(d.logins)}</p>` : ''}</div></section>`;
  },
  contact: (t) => {
    const c = t.contact, k = getCommerce(t).contact;
    const form = contactUrl
      ? `<form id="contact-form" data-kform="contact" data-sending="${esc(k.sending)}" data-done="${esc(k.done)}" data-invalid="${esc(k.errInvalid)}" data-error="${esc(k.errGeneric)}" action="${esc(contactUrl)}" method="post" novalidate class="uform">
<label>${esc(k.name)}<input name="name" autocomplete="name" required maxlength="200"></label>
<label>${esc(k.email)}<input name="email" type="email" autocomplete="email" required maxlength="254"></label>
<label>${esc(k.company)}<input name="company" autocomplete="organization" maxlength="200"></label>
<label>${esc(k.topic)}<select name="topic">${k.topics.map((x) => `<option>${esc(x)}</option>`).join('')}</select></label>
<label>${esc(k.message)}<textarea name="message" rows="5" required maxlength="5000"></textarea></label>
<label class="check"><input type="checkbox" name="consent" value="yes" required> <span>${privacyNote(t, k.consent)}</span></label>
<input class="hp" name="website" tabindex="-1" autocomplete="off" aria-hidden="true">
${ts ? `<div class="cf-turnstile" data-sitekey="${esc(ts)}"></div>` : ''}
<button class="btn big" type="submit">${esc(k.send)}</button>
<p class="kstatus" role="status" aria-live="polite"></p>
</form>`
      : `<div class="uform"><p>${esc(k.fallback)}</p><p>${mailLink(k.mailLink, k.mailSubject)} <span class="mailaddr">${esc(config.company.email)}</span></p></div>`;
    return `<div class="two"${commerceLang(t)}>${pageHead('04', c.title, c.lead)}
<div>${form}<p class="fine"><a href="${href(t.lang, 'trial')}">${esc(k.trialLink)}</a></p></div></div>`;
  },
  trial: (t) => {
    const k = getCommerce(t).trial;
    const form = licenseUrl
      ? `<form id="trial-form" data-kform="trial" data-endpoint="${esc(licenseUrl)}/v1/trial" data-sending="${esc(k.sending)}" data-done="${esc(k.done)}" data-invalid="${esc(k.errInvalid)}" data-rate="${esc(k.errRate)}" data-cap="${esc(k.errCap)}" data-error="${esc(k.errGeneric)}" novalidate class="uform">
<label>${esc(k.email)}<input name="email" type="email" autocomplete="email" required maxlength="254"></label>
<label>${esc(k.company)}<input name="company" autocomplete="organization" required maxlength="200"></label>
<label class="check"><input type="checkbox" name="consent" required> <span>${privacyNote(t, k.consent)}</span></label>
<input class="hp" name="website" tabindex="-1" autocomplete="off" aria-hidden="true">
<button class="btn big" type="submit">${esc(k.submit)}</button>
<p class="kstatus" role="status" aria-live="polite"></p>
<noscript><p>${esc(k.noscript)} ${mailLink(k.mailLink, k.mailSubject, k.mailBody)}</p></noscript>
</form>`
      : `<div class="uform"><p>${esc(k.fallback)}</p><p>${mailLink(k.mailLink, k.mailSubject, k.mailBody)} <span class="mailaddr">${esc(config.company.email)}</span></p></div>`;
    return `<div class="two"${commerceLang(t)}>${pageHead('05', k.title, k.lead)}${form}</div>`;
  },
};
const sources = {
  Metabase: 'https://www.metabase.com/pricing/',
  'Apache Superset': 'https://superset.apache.org/',
  'Microsoft Power BI': 'https://powerbi.microsoft.com/pricing/',
  Tableau: 'https://www.tableau.com/pricing',
};
const articleIdx = { product: '05', security: '06', compare: '07' };
for (const k of articlePages) {
  render[k] = (t) => {
    const a = t.articles[k];
    const extra = k === 'security' ? `<p><a class="btn" href="${config.repoUrl}/tree/main/docs/compliance" rel="noopener noreferrer">${esc(a.link)}</a></p>` : '';
    const src = (h) => (k === 'compare' && sources[h] ? ` <a href="${sources[h]}" rel="noopener noreferrer nofollow">${esc(a.sources)}</a>` : '');
    return `<article class="legal">${pageHead(articleIdx[k], a.title, a.lead)}<p class="notice">${esc(t.articles.notice)}</p>${a.sections.map(([h, p], i) => `<section class="ls"><h2><span class="tn">${String(i + 1).padStart(2, '0')}</span> ${esc(h)}</h2><p>${esc(p)}${src(h)}</p></section>`).join('')}${extra}${ctaField(t)}</article>`;
  };
}
const rich = (body) => {
  const items = Array.isArray(body) ? body : [body];
  let html = '', list = [];
  const flush = () => { if (list.length) { html += `<ul>${list.map((x) => `<li>${fill(x)}</li>`).join('')}</ul>`; list = []; } };
  for (const it of items) {
    if (typeof it === 'string' && it.startsWith('- ')) { list.push(it.slice(2)); continue; }
    flush();
    if (typeof it === 'string') html += `<p>${fill(it)}</p>`;
    else html += `<div class="scroll"><table class="cmp"><thead><tr>${it.table.head.map((h) => `<th scope="col">${fill(h)}</th>`).join('')}</tr></thead><tbody>${it.table.rows.map((r) => `<tr>${r.map((c, i) => (i === 0 ? `<th scope="row">${fill(c)}</th>` : `<td>${fill(c)}</td>`)).join('')}</tr>`).join('')}</tbody></table></div>`;
  }
  flush();
  return html;
};
for (const k of legalPages) {
  render[k] = (t) => {
    const set = getLegal(t);
    const l = set[k];
    const note = set === legalEn && t.lang !== 'en' ? `<p class="notice" lang="en">${esc(legalEn.fallbackNote)}</p>` : '';
    return `<article class="legal"${set === legalEn && t.lang !== 'en' ? ' lang="en"' : ''}>${pageHead('§', l.title, '')}<p class="notice draft-note">${esc(set.draft)}</p>${note}${l.sections.map(([h, p], i) => `<section class="ls"><h2><span class="tn">${String(i + 1).padStart(2, '0')}</span> ${esc(h)}</h2>${rich(p)}</section>`).join('')}</article>`;
  };
}

const out = 'dist';
rmSync(out, { recursive: true, force: true });
const write = (rel, data) => { mkdirSync(dirname(join(out, rel)), { recursive: true }); writeFileSync(join(out, rel), data); };
cpSync('static', out, { recursive: true });
for (const [lang, t] of Object.entries(langs)) {
  for (const p of pages) {
    const title = p === 'index' ? t.home.title : (p === 'trial' ? getCommerce(t).trial.title : (t[p]?.title ?? t.articles[p]?.title ?? getLegal(t)[p].title));
    write(`${lang}/${p === 'index' ? 'index' : p}.html`, layout(t, p, title, render[p](t)));
  }
}
// Root: no chooser page. English is the default; browsers set to another site language are sent there
// (language preference is read from the browser, nothing is stored).
const rootPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="${csp}"><meta name="robots" content="noindex"><title>${config.productName}</title>
${Object.keys(langs).map((l) => `<link rel="alternate" hreflang="${l}" href="${base}${l}/">`).join('')}<link rel="alternate" hreflang="x-default" href="${base}en/">
<noscript><meta http-equiv="refresh" content="0; url=${base}en/"></noscript>
<script src="${base}redirect.js" data-base="${base}" defer></script></head>
<body><p>${Object.entries(langs).map(([k, v]) => `<a href="${base}${k}/" lang="${k}">${v.label}</a>`).join(' · ')}</p></body></html>
`;
write('index.html', rootPage);
write('redirect.js', `// Pick the language from the browser setting. No cookies or storage.
const base = document.currentScript.dataset.base;
const preferred = (navigator.languages?.[0] ?? navigator.language ?? '').toLowerCase();
const lang = ['sv', 'de', 'fr', 'nl'].find((l) => preferred.startsWith(l)) ?? 'en';
location.replace(base + lang + '/');
`);
write('404.html', rootPage);
// sitemap.xml only when a public base URL is configured (relative URLs are not valid in a sitemap).
if (config.siteUrl) {
  const abs = (l, p) => config.siteUrl.replace(/\/$/, '') + href(l, p);
  const urls = pages.flatMap((p) => Object.keys(langs).map((l) => `<url><loc>${abs(l, p)}</loc>${Object.keys(langs).map((o) => `<xhtml:link rel="alternate" hreflang="${o}" href="${abs(o, p)}"/>`).join('')}</url>`));
  write('sitemap.xml', `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${urls.join('\n')}\n</urlset>\n`);
}

if (process.argv.includes('--check')) {
  // Configured endpoints (#192) are allowed as exact URLs; anything else external still fails.
  const allowed = (h) => [contactUrl, checkoutUrl, licenseUrl && `${licenseUrl}/v1/trial`].filter(Boolean).reduce((a, u) => a.split(esc(u)).join(''), h);
  let bad = 0;
  const fail = (m) => { console.error('FAIL', m); bad++; };
  const files = [...pages.flatMap((p) => Object.keys(langs).map((l) => `${l}/${p}.html`)), 'index.html'];
  for (const f of files) {
    const html = readFileSync(join(out, f), 'utf8');
    if (/<script(?![^>]*\bsrc=)/i.test(html) || /\sstyle=|\son[a-z]+=/i.test(html)) fail(`${f}: inline script/style/handler`);
    if (/https?:\/\/(?!github\.com\/AxelBroberg\/kpivia|demo\.kpivia\.com|www\.metabase\.com\/pricing\/|superset\.apache\.org\/|powerbi\.microsoft\.com\/pricing\/|www\.tableau\.com\/pricing|static\.cloudflareinsights\.com\/beacon\.min\.js|challenges\.cloudflare\.com\/turnstile\/v0\/api\.js)[^"' ]+/.test(allowed(html.replace(/<meta http-equiv[^>]*>/, '')))) fail(`${f}: external URL`);
    for (const m of html.matchAll(/(?:href|src)="([^"#]+)(?:#[^"]*)?"/g)) {
      if (/^(https?:|mailto:)/.test(m[1])) continue;
      let p = m[1].startsWith(base) ? m[1].slice(base.length) : m[1];
      if (p === '' || p.endsWith('/')) p += 'index.html';
      if (!existsSync(join(out, p))) fail(`${f}: broken link ${m[1]}`);
    }
  }
  if (bad) process.exit(1);
  console.log(`ok: ${files.length} pages checked`);
}
