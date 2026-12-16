// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Verifies the built .sppkg: it exists, is a zip containing the web part
// manifest and bundle, and carries no tenant addresses or secrets.
import { execFileSync } from 'node:child_process'
import { existsSync, mkdtempSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(fileURLToPath(new URL('.', import.meta.url)), '..')
const pkg = join(root, 'sharepoint', 'solution', 'kpivia.sppkg')
if (!existsSync(pkg)) {
  console.error(`missing ${pkg}; run "npm run package" first`)
  process.exit(1)
}

const dir = mkdtempSync(join(tmpdir(), 'sppkg-'))
execFileSync('unzip', ['-q', pkg, '-d', dir])

const files = []
const walk = (d) => {
  for (const e of readdirSync(d)) {
    const p = join(d, e)
    statSync(p).isDirectory() ? walk(p) : files.push(p)
  }
}
walk(dir)

const problems = []
if (!files.some((f) => f.endsWith('AppManifest.xml'))) problems.push('AppManifest.xml missing')
if (!files.some((f) => /ClientSideAssets\/.*\.js$/.test(f))) problems.push('no JavaScript bundle')

const forbidden = [
  [/client_?secret/i, 'a client secret reference'],
  [/eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\./, 'something that looks like a token'],
  [/webApiPermissionRequests/, 'API permission requests (the package must request none)'],
]
for (const f of files) {
  if (!/\.(js|json|xml|txt)$/.test(f)) continue
  const text = readFileSync(f, 'utf8')
  for (const m of text.matchAll(/https?:\/\/([^/"'\s\\?#]+)/gi)) {
    const host = m[1].toLowerCase()
    if (host === 'sharepoint.com' || host.endsWith('.sharepoint.com')) {
      problems.push(`${f.slice(dir.length + 1)} contains a SharePoint tenant address`)
    }
  }
  for (const [re, what] of forbidden) {
    if (re.test(text)) problems.push(`${f.slice(dir.length + 1)} contains ${what}`)
  }
}

if (problems.length) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`${pkg} OK (${files.length} files)`)
