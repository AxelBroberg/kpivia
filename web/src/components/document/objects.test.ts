// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'
import { readableName } from './objects'

describe('readableName', () => {
  it('turns grain columns and snake case into readable text', () => {
    expect(readableName('orders.ordered_at__month')).toBe('Ordered at (month)')
    expect(readableName('country')).toBe('Country')
  })
})
