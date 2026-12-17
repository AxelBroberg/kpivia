// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, describe, expect, it } from 'vitest'

import {
  applyBranding,
  brandColors,
  foregroundFor,
  isFontPreset,
  lighten,
  normalizeColor,
} from './branding'

afterEach(() => {
  document.documentElement.removeAttribute('style')
  document.documentElement.className = ''
  delete document.documentElement.dataset.font
})

describe('branding colours', () => {
  it('accepts #rrggbb with or without the hash and rejects anything else', () => {
    expect(normalizeColor('0A7D5A')).toBe('#0a7d5a')
    expect(normalizeColor('#0A7D5A')).toBe('#0a7d5a')
    expect(normalizeColor('red')).toBeUndefined()
    expect(normalizeColor('#abc')).toBeUndefined()
    expect(normalizeColor('url(javascript:1)')).toBeUndefined()
    expect(normalizeColor('')).toBeUndefined()
  })

  it('picks a readable foreground', () => {
    expect(foregroundFor('#ffffff')).toBe('#0a0a0a')
    expect(foregroundFor('#000000')).toBe('#ffffff')
    expect(foregroundFor('#0a7d5a')).toBe('#ffffff')
    expect(foregroundFor('#ffd400')).toBe('#0a0a0a')
  })

  it('derives a lighter dark-theme colour unless one is given', () => {
    expect(lighten('#000000', 0.5)).toBe('#808080')
    expect(brandColors('#102030').dark.brand).toBe(lighten('#102030', 0.25))
    expect(brandColors('#102030', '#abcdef').dark.brand).toBe('#abcdef')
  })

  it('knows the font presets', () => {
    expect(isFontPreset('serif')).toBe(true)
    expect(isFontPreset('comic')).toBe(false)
  })
})

describe('applyBranding', () => {
  it('sets and clears the custom properties, class and font', () => {
    const root = document.documentElement
    applyBranding(root, { primaryColor: '#0a7d5a', font: 'serif' })
    expect(root.classList.contains('branded')).toBe(true)
    expect(root.style.getPropertyValue('--brand-custom')).toBe('#0a7d5a')
    expect(root.style.getPropertyValue('--brand-custom-foreground')).toBe('#ffffff')
    expect(root.dataset.font).toBe('serif')
    applyBranding(root, {})
    expect(root.classList.contains('branded')).toBe(false)
    expect(root.style.getPropertyValue('--brand-custom')).toBe('')
    expect(root.dataset.font).toBeUndefined()
  })

  it('ignores invalid colours', () => {
    applyBranding(document.documentElement, { primaryColor: 'expression(alert(1))' })
    expect(document.documentElement.classList.contains('branded')).toBe(false)
  })
})
