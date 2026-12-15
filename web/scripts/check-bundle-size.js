// Fails when the JavaScript the browser must load before the first render
// exceeds the budget (gzip). "Initial" means the entry scripts and the chunks
// Vite preloads for them, as listed in dist/index.html; lazily loaded route
// chunks are not counted.
//
// Usage (after `pnpm build`): node scripts/check-bundle-size.js
// The budget defaults to 250 KiB and can be overridden with BUNDLE_BUDGET_KB.
import console from 'node:console'
import { readFileSync } from 'node:fs'
import { join } from 'node:path'
import process from 'node:process'
import { gzipSync } from 'node:zlib'

const distDir = join(import.meta.dirname, '..', 'dist')
const budgetKiB = Number(process.env.BUNDLE_BUDGET_KB ?? '250')

const html = readFileSync(join(distDir, 'index.html'), 'utf8')
const refs = new Set()
for (const tag of html.match(/<(script|link)\b[^>]*>/gi) ?? []) {
  const name = tag.slice(1, 7).toLowerCase()
  const isEntry = name === 'script' && /\btype="module"/i.test(tag)
  const isPreload = name.startsWith('link') && /\brel="modulepreload"/i.test(tag)
  const url = /\b(?:src|href)="([^"]+)"/i.exec(tag)?.[1]
  if ((isEntry || isPreload) && url && !/^[a-z]+:\/\//i.test(url)) {
    refs.add(url.replace(/^\//, ''))
  }
}

if (refs.size === 0) {
  console.error('check-bundle-size: no module scripts found in dist/index.html; run `pnpm build`')
  process.exit(1)
}

let total = 0
for (const ref of [...refs].sort()) {
  const size = gzipSync(readFileSync(join(distDir, ref)), { level: 9 }).length
  total += size
  console.log(`${(size / 1024).toFixed(1).padStart(8)} KiB  ${ref}`)
}

const totalKiB = total / 1024
const summary = `Initial JS: ${totalKiB.toFixed(1)} KiB gzip (budget ${budgetKiB} KiB)`
if (totalKiB > budgetKiB) {
  console.error(`${summary}: over budget by ${(totalKiB - budgetKiB).toFixed(1)} KiB`)
  process.exit(1)
}
console.log(summary)
