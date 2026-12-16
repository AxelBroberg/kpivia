// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { isPublicPath, safeRedirect } from './safe-redirect'

describe('safeRedirect', () => {
  it.each([
    ['/dashboards?tab=1#x', '/dashboards?tab=1#x'],
    ['/', '/'],
    [undefined, '/'],
    ['https://evil.example/', '/'],
    ['//evil.example/', '/'],
    ['/\\evil.example', '/'],
    ['javascript:alert(1)', '/'],
    ['dashboards', '/'],
  ])('%s → %s', (input, expected) => {
    expect(safeRedirect(input)).toBe(expected)
  })
})

describe('isPublicPath', () => {
  it('matches sign-in pages only', () => {
    expect(isPublicPath('/login')).toBe(true)
    expect(isPublicPath('/reset-password')).toBe(true)
    expect(isPublicPath('/loginx')).toBe(false)
    expect(isPublicPath('/admin/users')).toBe(false)
  })
})
