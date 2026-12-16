// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { visibleTo } from './apps'

describe('visibleTo', () => {
  it('shows everything without a list', () => {
    expect(visibleTo(undefined, ['viewer'])).toBe(true)
    expect(visibleTo([], [])).toBe(true)
  })

  it('needs one of the listed roles', () => {
    expect(visibleTo(['editor', 'admin'], ['viewer'])).toBe(false)
    expect(visibleTo(['editor', 'admin'], ['viewer', 'admin'])).toBe(true)
  })
})
