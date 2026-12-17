// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { NUMBER_PRESETS, presetIdOf } from './format-presets'

describe('presets', () => {
  it('recognises every preset and treats the rest as custom', () => {
    for (const p of NUMBER_PRESETS) expect(presetIdOf(p.options)).toBe(p.id)
    // The thousands switch does not change which preset a format is.
    expect(presetIdOf({ thousands: false })).toBe('auto')
    expect(presetIdOf({ style: 'number', decimals: 0, thousands: true })).toBe('integer')
    expect(presetIdOf(undefined)).toBe('auto')
    expect(presetIdOf({ pattern: '0.0' })).toBe('custom')
    expect(presetIdOf({ style: 'currency', currency: 'NOK' })).toBe('custom')
  })
})
