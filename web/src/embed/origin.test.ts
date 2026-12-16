// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { originAllowed } from './origin'

const patterns = [
  'https://contoso.sharepoint.com',
  'https://*.teams.microsoft.com',
  'https://app.example.com:8443',
]

describe('originAllowed', () => {
  it('accepts listed origins and wildcard subdomains', () => {
    expect(originAllowed('https://contoso.sharepoint.com', patterns)).toBe(true)
    expect(originAllowed('https://x.teams.microsoft.com', patterns)).toBe(true)
    expect(originAllowed('https://a.b.teams.microsoft.com', patterns)).toBe(true)
    expect(originAllowed('https://app.example.com:8443', patterns)).toBe(true)
  })

  it('rejects everything else', () => {
    for (const origin of [
      'https://teams.microsoft.com', // the wildcard needs a label
      'https://evilteams.microsoft.com',
      'https://teams.microsoft.com.evil.example',
      'https://evil-contoso.sharepoint.com',
      'https://contoso.sharepoint.com.evil.example',
      'http://contoso.sharepoint.com',
      'https://contoso.sharepoint.com:444',
      'https://app.example.com',
      'https://contoso.sharepoint.com/',
      'https://user@contoso.sharepoint.com',
      'null',
      '',
      '*',
    ]) {
      expect(originAllowed(origin, patterns), origin).toBe(false)
    }
  })

  it('allows nothing without patterns', () => {
    expect(originAllowed('https://contoso.sharepoint.com', [])).toBe(false)
  })
})
