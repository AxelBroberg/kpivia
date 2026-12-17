// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { fitScale } from './shape'

describe('fitScale', () => {
  it('scales a wide page down while reading', () => {
    expect(fitScale(true, 1000, 500)).toBe(0.5)
  })
  it('never goes below 40 percent', () => {
    expect(fitScale(true, 4000, 500)).toBe(0.4)
  })
  it('leaves a page that fits alone', () => {
    expect(fitScale(true, 400, 500)).toBe(1)
  })
  it('keeps full size while designing so touch targets stay usable', () => {
    expect(fitScale(false, 1000, 500)).toBe(1)
  })
})
