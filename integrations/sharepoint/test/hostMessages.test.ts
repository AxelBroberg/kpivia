// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import assert from 'node:assert/strict'
import { test } from 'node:test'

import { localeMessage, parsePageMessage, themeMessage, tokenMessage } from '../src/webparts/kpiviaEmbed/hostMessages.ts'

test('valid page messages are understood', () => {
  assert.deepEqual(parsePageMessage({ source: 'kpivia-embed', type: 'ready', version: 1, nonce: 'abc' }), { type: 'ready' })
  assert.deepEqual(parsePageMessage({ source: 'kpivia-embed', type: 'token-request', nonce: 'a'.repeat(32) }), { type: 'token-request', nonce: 'a'.repeat(32) })
  assert.deepEqual(parsePageMessage({ source: 'kpivia-embed', type: 'resize', height: 480 }), { type: 'resize', height: 480 })
  assert.deepEqual(parsePageMessage({ source: 'kpivia-embed', type: 'error', code: 'token-rejected' }), { type: 'error', code: 'token-rejected' })
})

test('anything else is ignored', () => {
  for (const data of [
    null, 'x', 5, {}, { type: 'ready', version: 1 }, { source: 'other', type: 'ready', version: 1 },
    { source: 'kpivia-embed', type: 'ready', version: 2 },
    { source: 'kpivia-embed', type: 'token-request' },
    { source: 'kpivia-embed', type: 'token-request', nonce: 'short' },
    { source: 'kpivia-embed', type: 'token-request', nonce: '<script>'.repeat(10) },
    { source: 'kpivia-embed', type: 'resize', height: 'tall' },
    { source: 'kpivia-embed', type: 'resize', height: Infinity },
    { source: 'kpivia-embed', type: 'eval', code: 'x' },
  ]) {
    assert.equal(parsePageMessage(data), undefined, JSON.stringify(data))
  }
})

test('host messages have the documented shape', () => {
  assert.deepEqual(tokenMessage('n', 't'), { source: 'kpivia-host', type: 'token', nonce: 'n', accessToken: 't' })
  assert.deepEqual(themeMessage('dark'), { source: 'kpivia-host', type: 'theme', theme: 'dark' })
  assert.deepEqual(localeMessage('sv-SE'), { source: 'kpivia-host', type: 'locale', locale: 'sv-SE' })
})
