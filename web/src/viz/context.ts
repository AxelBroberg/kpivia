// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFormatters } from './format'
import { createTranslator, defaultLocale, interfaceLocale } from './i18n'
import { getVizPalette, type ThemeMode } from './palette'
import type { VizSettings } from './settings'
import type { QueryResult } from './types'
import type { VizContext } from './visualization'

export interface ContextOptions {
  locale?: string
  /** Locale for numbers and dates when it differs from the interface language. */
  formatLocale?: string
  theme?: ThemeMode
  decal?: boolean
  reducedMotion?: boolean
}

function prefersReducedMotion(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
    : true
}

function prefersPatterns(): boolean {
  return typeof window !== 'undefined' && typeof window.matchMedia === 'function'
    ? window.matchMedia('(forced-colors: active)').matches
    : false
}

export function createVizContext(
  result: QueryResult,
  settings: VizSettings,
  opts: ContextOptions = {},
): VizContext {
  const locale = opts.formatLocale ?? opts.locale ?? defaultLocale()
  return {
    result,
    settings,
    palette: getVizPalette(opts.theme),
    locale,
    // Words follow the interface language; numbers and dates follow the region.
    t: createTranslator(opts.locale ?? interfaceLocale()),
    formatters: createFormatters(result, locale, settings.format),
    decal: opts.decal ?? prefersPatterns(),
    reducedMotion: opts.reducedMotion ?? prefersReducedMotion(),
  }
}
