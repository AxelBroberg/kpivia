// Dependency-free static site generator. `node build.mjs` writes dist/;
// `--check` builds and validates (internal links, hreflang, no inline code).
import { mkdirSync, rmSync, writeFileSync, cpSync, readFileSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { config } from './config.mjs';
import { matrix } from './content/matrix.mjs';
import en from './content/en.mjs';
import sv from './content/sv.mjs';

const langs = { en, sv };
const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
const base = config.basePath.replace(/\/?$/, '/');
const pages = ['index', 'features', 'pricing', 'demo', 'contact', 'privacy', 'cookies', 'terms'];
const href = (lang, page) => `${base}${lang}/${page === 'index' ? '' : page + '.html'}`;

// Strict CSP: no inline script/style, no third-party origins, no framing.
const csp = "default-src 'none'; img-src 'self'; style-src 'self'; script-src 'self'; connect-src 'none'; form-action 'none'; base-uri 'none'";

function layout(t, page, title, body) {
  const url = (l) => href(l, page);
  const link = (p, label) => `<a href="${href(t.lang, p)}"${p === page ? ' aria-current="page"' : ''}>${esc(label)}</a>`;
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
<link rel="alternate" hreflang="en" href="${url('en')}">
<link rel="alternate" hreflang="sv" href="${url('sv')}">
<link rel="alternate" hreflang="x-default" href="${url('en')}">
</head>
<body>
<a class="skip" href="#main">${esc(t.skip)}</a>
<div class="banner" role="note">${esc(t.draftBanner)}</div>
<header class="wrap bar">
<a class="logo" href="${href(t.lang, 'index')}">${config.productName}</a>
<nav aria-label="Main">${link('features', t.nav.features)}${link('pricing', t.nav.pricing)}${link('demo', t.nav.demo)}${link('contact', t.nav.contact)}
<a href="${url(t.other)}" hreflang="${t.other}" lang="${t.other}">${esc(t.footer.lang)}</a></nav>
</header>
<main id="main" class="wrap">
${body}
</main>
<footer class="wrap foot">
<span>${esc(t.meta.tagline)}</span>
<nav aria-label="${esc(t.footer.legal)}">${link('privacy', t.footer.privacy)}${link('cookies', t.footer.cookies)}${link('terms', t.footer.terms)}<a href="${config.repoUrl}" rel="noopener noreferrer">${esc(t.footer.source)}</a></nav>
</footer>
<script src="${base}site.js" defer></script>
</body>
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

const render = {
  index: (t) => {
    const h = t.home, l = t.landing;
    const mark = { y: '✓', n: '✗', p: '◐' };
    const visual = {
      model: `<img src="${base}img/model.webp" width="1400" height="1001" loading="lazy" decoding="async" alt="">`,
      bars: `<svg viewBox="0 0 220 110" aria-hidden="true" class="viz">${[40, 62, 48, 80, 66, 94].map((v, i) => `<rect x="${12 + i * 34}" y="${104 - v}" width="22" height="${v}" rx="4" class="bar b${i % 3}"/>`).join('')}<path d="M10 70 L50 52 L84 60 L118 34 L152 42 L206 14" class="line"/></svg>`,
      shield: `<svg viewBox="0 0 120 110" aria-hidden="true" class="viz"><path d="M60 8 100 24v30c0 26-18 42-40 50C38 96 20 80 20 54V24z" class="shield"/><path d="m42 56 13 13 24-28" class="tick"/></svg>`,
      code: `<pre class="viz code" aria-hidden="true"><span class="c"># one container + PostgreSQL</span>\n$ docker compose up -d\n<span class="ok">✓</span> kpivia ready on :8080</pre>`,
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
<h1 class="split"><span class="l">${esc(l.h1a)}</span><span class="r">${esc(l.h1b)}</span></h1>
<p class="cap c1">${esc(l.sub)}</p><p class="cap c2">${esc(l.badge)}</p>
<p class="cta"><a class="btn big" href="${href(t.lang, 'demo')}">${esc(h.cta1)}</a> <a class="btn big ghost2" href="${href(t.lang, 'contact')}">${esc(h.cta2)}</a></p>
<div class="shot"><img src="${base}img/hero-dark.webp" width="1600" height="1000" alt="${esc(l.shotAlt)}" fetchpriority="high"></div>
</section>
<div class="marquee" aria-hidden="true"><div class="track">${marquee}</div></div>
<ul class="sr">${l.trust.map((x) => `<li>${esc(x)}</li>`).join('')}</ul>
<section class="sec"><p class="idx">(01) ${esc(labels[0])}</p><h2 class="sec-h big">${esc(l.bentoTitle)}</h2>
<div class="bento">${l.bento.map(([a, b, v], i) => `<article class="tile t${i} reveal"><span class="tn">0${i + 1}</span><div class="tv">${visual[v]}</div><h3>${esc(a)}</h3><p>${esc(b)}</p></article>`).join('')}</div></section>
<section class="field full"><div class="wrap">${contour(26, 'c-a')}<p class="idx">(02) ${esc(labels[1])}</p><h2 class="sec-h big">${esc(l.howTitle)}</h2>
<ol class="steps">${l.steps.map(([a, b], i) => `<li class="reveal"><span class="num">0${i + 1}</span><h3>${esc(a)}</h3><p>${esc(b)}</p></li>`).join('')}</ol></div></section>
<section class="sec"><p class="idx">(03) ${esc(labels[2])}</p><h2 class="sec-h big">${esc(l.cmpTitle)}</h2>
<div class="scroll"><table class="cmp"><thead><tr><th scope="col"><span class="sr">${esc(t.pricing.feature)}</span></th>${l.cmpCols.map((c, i) => `<th scope="col"${i === 0 ? ' class="us"' : ''}>${esc(c)}</th>`).join('')}</tr></thead><tbody>${l.cmpRows.map(([r, v]) => `<tr><th scope="row">${esc(r)}</th>${v.map((x, i) => `<td${i === 0 ? ' class="us"' : ''}><span class="m ${x}" aria-label="${esc(l.cmpLegend[x])}">${mark[x]}</span></td>`).join('')}</tr>`).join('')}</tbody></table></div>
<p class="fine">${esc(l.cmpNote)}</p></section>
<section class="sec"><p class="idx">(04) ${esc(labels[3])}</p><h2 class="sec-h big">${esc(l.socialTitle)}</h2>
<div class="grid">${l.quotes.map(([q, a]) => `<figure class="card quote reveal"><blockquote>${esc(q)}</blockquote><figcaption>${esc(a)}</figcaption></figure>`).join('')}</div>
<p class="fine">${esc(l.socialNote)}</p></section>
<section class="field full final2"><div class="wrap">${contour(18, 'c-b')}<h2 class="giant">${esc(l.ctaTitle)}</h2><p>${esc(l.ctaText)}</p><p class="cta"><a class="btn big light" href="${href(t.lang, 'demo')}">${esc(h.cta1)}</a> <a class="btn big ghost3" href="${href(t.lang, 'contact')}">${esc(h.cta2)}</a></p></div></section>`;
  },
  features: (t) => {
    const f = t.features;
    const row = (m, i) => {
      const [h, p] = f.items[m.id];
      return `<li class="row reveal"><span class="tn">${String(i + 1).padStart(2, '0')}</span><h3>${esc(h)}</h3><p>${esc(p)}</p></li>`;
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
      return `<section class="plan${id === 'business' ? ' hot' : ''} reveal"><h3>${esc(name)}</h3><p class="price">${esc(price)}</p><p>${esc(desc)}</p>${extra}</section>`;
    };
    const tiers = ['community', 'business', 'enterprise'];
    const rows = matrix.map((m) => `<tr><th scope="row">${esc(t.features.items[m.id][0])}${m.status === 'planned' ? ` <span class="tag planned">${esc(t.features.planned)}</span>` : ''}</th>${tiers.map((x) => {
      const on = m.tiers.includes(x);
      return `<td><span class="m ${on ? 'y' : 'n'}" aria-label="${esc(on ? p.yes : p.no)}">${on ? '✓' : '–'}</span></td>`;
    }).join('')}</tr>`).join('');
    return `${pageHead('02', p.title, p.lead)}
<div class="plans">${tiers.map(plan).join('')}</div>
<section class="blk"><h2 class="sub">${esc(p.matrix)}</h2>
<div class="scroll"><table class="cmp"><thead><tr><th scope="col"><span class="sr">${esc(p.feature)}</span></th>${tiers.map((x) => `<th scope="col">${esc(p.plans[x][0])}</th>`).join('')}</tr></thead><tbody>${rows}</tbody></table></div></section>
<section class="blk"><h2 class="sub">${esc(p.faqTitle)}</h2>${p.faq.map(([q, a]) => `<details class="faq"><summary>${esc(q)}</summary><p>${esc(a)}</p></details>`).join('')}</section>
${ctaField(t)}`;
  },
  demo: (t) => {
    const d = t.demo;
    const action = config.demoUrl
      ? `<a class="btn big light" href="${esc(config.demoUrl)}" rel="noopener noreferrer">${esc(d.open)}</a>`
      : `<p class="soon">${esc(d.soon)}</p><a class="btn big light" href="${href(t.lang, 'contact')}">${esc(t.home.cta2)}</a>`;
    return `<section class="field full demo"><div class="wrap">${contourSvg(30, 'c-a')}<p class="idx">(03)</p><h1 class="giant">${esc(d.title)}</h1><p class="ph-lead">${esc(d.lead)}</p><div class="cta">${action}</div></div></section>`;
  },
  contact: (t) => {
    const c = t.contact;
    return `<div class="two">${pageHead('04', c.title, c.lead)}
<form id="contact-form" novalidate class="uform">
<p class="notice">${esc(c.notice)}</p>
<label>${esc(c.name)}<input name="name" autocomplete="name" required></label>
<label>${esc(c.email)}<input name="email" type="email" autocomplete="email" required></label>
<label>${esc(c.company)}<input name="company" autocomplete="organization"></label>
<label>${esc(c.topic)}<select name="topic">${c.topics.map((x) => `<option>${esc(x)}</option>`).join('')}</select></label>
<label>${esc(c.message)}<textarea name="message" rows="5"></textarea></label>
<label class="check"><input type="checkbox" name="consent" required> <span>${esc(c.consent)} <a href="${href(t.lang, 'privacy')}">${esc(t.footer.privacy)}</a></span></label>
<input class="hp" name="website" tabindex="-1" autocomplete="off" aria-hidden="true">
<button class="btn big" type="submit">${esc(c.send)}</button>
<p id="form-status" role="status" data-done="${esc(c.done)}"></p>
</form></div>`;
  },
};
for (const k of ['privacy', 'cookies', 'terms']) {
  render[k] = (t) => {
    const l = t.legal[k];
    return `<article class="legal">${pageHead('§', l.title, '')}<p class="notice">${esc(t.legal.draft)}</p>${l.sections.map(([h, p], i) => `<section class="ls"><h2><span class="tn">${String(i + 1).padStart(2, '0')}</span> ${esc(h)}</h2><p>${esc(p)}</p></section>`).join('')}</article>`;
  };
}

const out = 'dist';
rmSync(out, { recursive: true, force: true });
const write = (rel, data) => { mkdirSync(dirname(join(out, rel)), { recursive: true }); writeFileSync(join(out, rel), data); };
cpSync('static', out, { recursive: true });
for (const [lang, t] of Object.entries(langs)) {
  for (const p of pages) {
    const title = p === 'index' ? t.home.title : (t[p]?.title ?? t.legal[p].title);
    write(`${lang}/${p === 'index' ? 'index' : p}.html`, layout(t, p, title, render[p](t)));
  }
}
// Root: no chooser page. English is the default; Swedish browsers are sent to /sv/
// (language preference is read from the browser, nothing is stored).
const rootPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="${csp}"><meta name="robots" content="noindex"><title>${config.productName}</title>
<link rel="alternate" hreflang="en" href="${base}en/"><link rel="alternate" hreflang="sv" href="${base}sv/"><link rel="alternate" hreflang="x-default" href="${base}en/">
<noscript><meta http-equiv="refresh" content="0; url=${base}en/"></noscript>
<script src="${base}redirect.js" data-base="${base}" defer></script></head>
<body><p><a href="${base}en/">English</a> · <a href="${base}sv/" lang="sv">Svenska</a></p></body></html>
`;
write('index.html', rootPage);
write('redirect.js', `// Pick the language from the browser setting. No cookies or storage.
const base = document.currentScript.dataset.base;
const sv = (navigator.languages?.[0] ?? navigator.language ?? '').toLowerCase().startsWith('sv');
location.replace(base + (sv ? 'sv/' : 'en/'));
`);
write('404.html', rootPage);

if (process.argv.includes('--check')) {
  let bad = 0;
  const fail = (m) => { console.error('FAIL', m); bad++; };
  const files = [...pages.flatMap((p) => ['en', 'sv'].map((l) => `${l}/${p}.html`)), 'index.html'];
  for (const f of files) {
    const html = readFileSync(join(out, f), 'utf8');
    if (/<script(?![^>]*\bsrc=)/i.test(html) || /\sstyle=|\son[a-z]+=/i.test(html)) fail(`${f}: inline script/style/handler`);
    if (/https?:\/\/(?!github\.com\/AxelBroberg\/kpivia)[^"' ]+/.test(html.replace(/<meta http-equiv[^>]*>/, ''))) fail(`${f}: external URL`);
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
