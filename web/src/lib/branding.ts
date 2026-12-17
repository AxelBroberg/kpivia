// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Font presets of the instance branding; the stacks live in index.css (`html[data-font]`). */
export const FONT_PRESETS = ['system', 'humanist', 'serif', 'mono'] as const
export type FontPreset = (typeof FONT_PRESETS)[number]

const HEX = /^#[0-9a-f]{6}$/i

/** Returns "#rrggbb" for a colour written with or without the hash, else undefined. */
export function normalizeColor(value: string | undefined): string | undefined {
  if (!value) return undefined
  const v = value.startsWith('#') ? value : `#${value}`
  return HEX.test(v) ? v.toLowerCase() : undefined
}

export function isFontPreset(value: string | undefined): value is FontPreset {
  return FONT_PRESETS.includes(value as FontPreset)
}

function channels(hex: string): [number, number, number] {
  return [1, 3, 5].map((i) => Number.parseInt(hex.slice(i, i + 2), 16)) as [number, number, number]
}

function toHex(rgb: readonly number[]): string {
  return `#${rgb.map((c) => Math.round(c).toString(16).padStart(2, '0')).join('')}`
}

/** WCAG relative luminance of "#rrggbb". */
export function luminance(hex: string): number {
  const [r, g, b] = channels(hex).map((c) => {
    const s = c / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  }) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

/** Black or white, whichever reads better on the colour. */
export function foregroundFor(hex: string): string {
  // Contrast with white is 1.05 / (L + 0.05); with near-black (L = 0.004) it is (L + 0.05) / 0.054.
  const l = luminance(hex)
  return 1.05 / (l + 0.05) >= (l + 0.05) / 0.054 ? '#ffffff' : '#0a0a0a'
}

/** Mixes the colour with white, for a variant that stands out on dark surfaces. */
export function lighten(hex: string, amount: number): string {
  return toHex(channels(hex).map((c) => c + (255 - c) * amount))
}

export interface BrandColors {
  light: { brand: string; foreground: string }
  dark: { brand: string; foreground: string }
}

/** The colours to apply for a brand colour and an optional dark-theme colour. */
export function brandColors(primary: string, primaryDark?: string): BrandColors {
  const dark = primaryDark ?? lighten(primary, 0.25)
  return {
    light: { brand: primary, foreground: foregroundFor(primary) },
    dark: { brand: dark, foreground: foregroundFor(dark) },
  }
}

export interface BrandingSettings {
  primaryColor?: string
  primaryColorDark?: string
  font?: string
}

const VARS = [
  '--brand-custom',
  '--brand-custom-foreground',
  '--brand-custom-dark',
  '--brand-custom-dark-foreground',
] as const

/**
 * Applies the branding to the document: custom properties set through the
 * CSSOM (the strict CSP forbids inline styles but not this), a `branded`
 * class that makes index.css use them, and a font preset attribute.
 */
export function applyBranding(root: HTMLElement, settings: BrandingSettings) {
  const primary = normalizeColor(settings.primaryColor)
  if (primary) {
    const c = brandColors(primary, normalizeColor(settings.primaryColorDark))
    root.style.setProperty('--brand-custom', c.light.brand)
    root.style.setProperty('--brand-custom-foreground', c.light.foreground)
    root.style.setProperty('--brand-custom-dark', c.dark.brand)
    root.style.setProperty('--brand-custom-dark-foreground', c.dark.foreground)
    root.classList.add('branded')
  } else {
    for (const v of VARS) root.style.removeProperty(v)
    root.classList.remove('branded')
  }
  if (isFontPreset(settings.font)) root.dataset.font = settings.font
  else delete root.dataset.font
}
