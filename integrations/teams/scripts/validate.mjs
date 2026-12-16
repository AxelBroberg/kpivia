#!/usr/bin/env node
// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Renders the manifest template with sample values and validates it; run in CI
// so that a change to the template cannot break uploads. Exit code 1 on problems.
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

import { readIcons, renderManifest, resolveOptions, validateManifest } from '../lib.mjs'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const options = resolveOptions({
  url: 'https://bi.example.com',
  appId: '3f1d2c4b-5a6e-4f70-8a91-b2c3d4e5f607',
  clientId: '7c1f2b0e-5c43-4f36-8a2a-3b2f6d6e9c10',
})
const manifest = renderManifest(readFileSync(join(root, 'manifest.template.json'), 'utf8'), options)
const problems = validateManifest(manifest, readIcons(join(root, 'icons'), manifest))
if (problems.length > 0) {
  console.error('Teams manifest problems:\n- ' + problems.join('\n- '))
  process.exit(1)
}
console.log('Teams manifest is valid.')
