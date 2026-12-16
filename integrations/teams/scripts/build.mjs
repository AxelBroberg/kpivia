#!/usr/bin/env node
// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Builds kpivia-teams.zip, the Teams app package for one Kpivia server.
//
//   node integrations/teams/scripts/build.mjs \
//     --url https://bi.example.com \
//     --app-id <new GUID for the Teams app> \
//     --client-id <Entra application (client) ID> \
//     [--version 1.0.0] [--developer "Contoso IT"] \
//     [--privacy-url https://...] [--terms-url https://...] [--out kpivia-teams.zip]
//
// The package holds no secrets: the addresses and IDs are public by nature.
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'

import { readIcons, renderManifest, resolveOptions, validateManifest, zip } from '../lib.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const { values } = parseArgs({
  options: {
    url: { type: 'string' },
    'app-id': { type: 'string' },
    'client-id': { type: 'string' },
    version: { type: 'string' },
    developer: { type: 'string' },
    'privacy-url': { type: 'string' },
    'terms-url': { type: 'string' },
    out: { type: 'string', default: 'kpivia-teams.zip' },
  },
})

try {
  const options = resolveOptions({
    url: values.url,
    appId: values['app-id'],
    clientId: values['client-id'],
    version: values.version,
    developer: values.developer,
    privacyUrl: values['privacy-url'],
    termsUrl: values['terms-url'],
  })
  const manifest = renderManifest(readFileSync(join(root, 'manifest.template.json'), 'utf8'), options)
  const icons = readIcons(join(root, 'icons'), manifest)
  const problems = validateManifest(manifest, icons)
  if (problems.length > 0) {
    console.error('The Teams app manifest is not valid:\n- ' + problems.join('\n- '))
    process.exit(1)
  }
  const files = { 'manifest.json': Buffer.from(JSON.stringify(manifest, null, 2) + '\n'), ...icons }
  writeFileSync(values.out, zip(files))
  console.log(`Wrote ${values.out} for ${options.KPIVIA_URL}`)
} catch (e) {
  console.error(e instanceof Error ? e.message : String(e))
  process.exit(1)
}
