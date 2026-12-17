// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, describe, expect, it } from 'vitest'

import { setFormatRegion } from './format-region'
import { formatDateTime } from './format-time'

describe('formatDateTime', () => {
  afterEach(() => {
    setFormatRegion('')
  })

  it('follows the interface language without a format region', () => {
    setFormatRegion('')
    expect(formatDateTime('2026-12-15T20:15:00Z', 'en-US')).toMatch(/Dec/)
  })

  it('follows the format region over the interface language', () => {
    setFormatRegion('de-DE')
    expect(formatDateTime('2026-12-15T20:15:00Z', 'en-US')).toMatch(/^15\.12\.2026/)
  })
})
