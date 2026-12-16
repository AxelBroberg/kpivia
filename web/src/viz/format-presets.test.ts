import { describe, expect, it } from 'vitest'

import { NUMBER_PRESETS, presetIdOf } from './format-presets'

describe('presets', () => {
  it('recognises every preset and treats the rest as custom', () => {
    for (const p of NUMBER_PRESETS) expect(presetIdOf(p.options)).toBe(p.id)
    expect(presetIdOf(undefined)).toBe('auto')
    expect(presetIdOf({ pattern: '0.0' })).toBe('custom')
    expect(presetIdOf({ style: 'currency', currency: 'NOK' })).toBe('custom')
  })
})
