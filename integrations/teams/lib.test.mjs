// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'

import { readIcons, renderManifest, resolveOptions, validateManifest, zip } from './lib.mjs'

const dir = dirname(fileURLToPath(import.meta.url))
const template = readFileSync(join(dir, 'manifest.template.json'), 'utf8')
const base = {
  url: 'https://bi.example.com',
  appId: '3f1d2c4b-5a6e-4f70-8a91-b2c3d4e5f607',
  clientId: '7c1f2b0e-5c43-4f36-8a2a-3b2f6d6e9c10',
}
const build = (over = {}) => renderManifest(template, resolveOptions({ ...base, ...over }))
const icons = () => readIcons(join(dir, 'icons'), build())

test('the sample manifest is valid', () => {
  assert.deepEqual(validateManifest(build(), icons()), [])
})

test('single sign-on resource and tab addresses follow the Kpivia address', () => {
  const m = build({ url: 'https://kpivia.contoso.com' })
  assert.deepEqual(m.validDomains, ['kpivia.contoso.com'])
  assert.equal(m.webApplicationInfo.resource, `api://kpivia.contoso.com/${base.clientId}`)
  assert.equal(m.staticTabs[0].contentUrl, 'https://kpivia.contoso.com/embed/home?host=teams')
  assert.equal(m.configurableTabs[0].configurationUrl, 'https://kpivia.contoso.com/embed/teams/configure?host=teams')
  assert.deepEqual(validateManifest(m, icons()), [])
})

test('a port stays part of the domain', () => {
  const m = build({ url: 'https://bi.example.com:8443' })
  assert.deepEqual(m.validDomains, ['bi.example.com:8443'])
  assert.deepEqual(validateManifest(m, icons()), [])
})

test('addresses that are not a plain https origin are refused', () => {
  for (const url of ['http://bi.example.com', 'https://bi.example.com/app', 'https://u:p@bi.example.com', 'https://bi.example.com?x=1', 'bi.example.com', '']) {
    assert.throws(() => resolveOptions({ ...base, url }), undefined, url)
  }
})

test('invalid IDs and missing icons are reported', () => {
  const problems = validateManifest(build({ appId: 'nope', clientId: 'also-not' }), {})
  assert.ok(problems.some((p) => p.includes('Teams app ID')))
  assert.ok(problems.some((p) => p.includes('Entra client ID')))
  assert.ok(problems.some((p) => p.includes('icons.color')))
})

test('a tab on another domain is refused', () => {
  const m = build()
  m.staticTabs[0].contentUrl = 'https://evil.example.net/embed/home'
  assert.ok(validateManifest(m, icons()).some((p) => p.includes('not on a domain in validDomains')))
  const n = build()
  n.staticTabs[0].contentUrl = 'http://bi.example.com/embed/home'
  assert.ok(validateManifest(n, icons()).some((p) => p.includes('https')))
})

test('the sign-in resource must match the domain and client ID', () => {
  const m = build()
  m.webApplicationInfo.resource = `api://other.example.com/${base.clientId}`
  assert.ok(validateManifest(m, icons()).some((p) => p.includes('webApplicationInfo.resource')))
})

test('unused capabilities cannot sneak in', () => {
  const m = build()
  m.bots = [{ botId: base.appId, scopes: ['personal'] }]
  m.permissions = ['identity', 'messageTeamMembers', 'x']
  const problems = validateManifest(m, icons())
  assert.ok(problems.some((p) => p.includes('bots')))
  assert.ok(problems.some((p) => p.includes('permissions')))
})

test('values are escaped into the JSON', () => {
  const m = build({ developer: 'Evil "Corp" \\ \n x' })
  assert.equal(m.developer.name, 'Evil "Corp" \\ \n x')
})

test('the zip has the entries and valid structure', () => {
  const files = { 'manifest.json': Buffer.from('{}'), 'color.png': Buffer.from([1, 2, 3]) }
  const z = zip(files)
  assert.equal(z.readUInt32LE(0), 0x04034b50)
  const end = z.length - 22
  assert.equal(z.readUInt32LE(end), 0x06054b50)
  assert.equal(z.readUInt16LE(end + 10), 2)
  const cdOffset = z.readUInt32LE(end + 16)
  assert.equal(z.readUInt32LE(cdOffset), 0x02014b50)
})
