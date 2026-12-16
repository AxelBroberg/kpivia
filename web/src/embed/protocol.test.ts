// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { newNonce, parseHostMessage } from './protocol'

describe('parseHostMessage', () => {
  it('accepts well-formed messages', () => {
    expect(
      parseHostMessage({ source: 'kpivia-host', type: 'token', nonce: 'n', accessToken: 't' }),
    ).toEqual({
      source: 'kpivia-host',
      type: 'token',
      nonce: 'n',
      accessToken: 't',
    })
    expect(
      parseHostMessage({ source: 'kpivia-host', type: 'theme', theme: 'contrast' })?.type,
    ).toBe('theme')
    expect(parseHostMessage({ source: 'kpivia-host', type: 'locale', locale: 'sv-SE' })?.type).toBe(
      'locale',
    )
  })

  it('ignores anything else', () => {
    for (const data of [
      null,
      'x',
      {},
      { type: 'token', nonce: 'n', accessToken: 't' }, // no source
      { source: 'other', type: 'token', nonce: 'n', accessToken: 't' },
      { source: 'kpivia-host', type: 'token', nonce: 'n' },
      { source: 'kpivia-host', type: 'token', nonce: 1, accessToken: 't' },
      { source: 'kpivia-host', type: 'token', nonce: 'n', accessToken: '' },
      { source: 'kpivia-host', type: 'token', nonce: 'n', accessToken: 'x'.repeat(20000) },
      { source: 'kpivia-host', type: 'theme', theme: 'pink' },
      { source: 'kpivia-host', type: 'locale', locale: 'x'.repeat(100) },
      { source: 'kpivia-host', type: 'run-script' },
    ]) {
      expect(parseHostMessage(data), JSON.stringify(data)).toBeUndefined()
    }
  })
})

describe('newNonce', () => {
  it('is random and long enough', () => {
    expect(newNonce()).toMatch(/^[0-9a-f]{32}$/)
    expect(newNonce()).not.toBe(newNonce())
  })
})
