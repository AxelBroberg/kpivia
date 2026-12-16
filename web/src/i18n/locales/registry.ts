// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { PartialResources } from './en'

/**
 * Locale registry. To add a language: create `locales/<code>.ts` exporting a
 * `Resources` and add it here (code, native name, loader); it then becomes a
 * lazy chunk automatically. The i18n
 * catalogue test then enforces key and placeholder parity with English.
 */
/** Languages with their own catalogue. */
export const CATALOGUE_LANGUAGES = ['en', 'sv', 'de', 'fr', 'nl'] as const
export type CatalogueLanguage = (typeof CATALOGUE_LANGUAGES)[number]

/**
 * Regional variants: they reuse the parent catalogue (i18next falls back
 * nl-BE -> nl -> en) and differ in Intl formats (dates, numbers, currency,
 * week start), which follow the full BCP 47 tag.
 */
export const REGIONAL_PARENTS = { 'nl-BE': 'nl', 'fr-BE': 'fr', 'de-BE': 'de' } as const
export type RegionalLanguage = keyof typeof REGIONAL_PARENTS

export const LANGUAGES = [
  ...CATALOGUE_LANGUAGES,
  ...(Object.keys(REGIONAL_PARENTS) as RegionalLanguage[]),
] as const
export type Language = (typeof LANGUAGES)[number]

export function catalogueOf(language: Language): CatalogueLanguage {
  return language in REGIONAL_PARENTS
    ? REGIONAL_PARENTS[language as RegionalLanguage]
    : (language as CatalogueLanguage)
}

/** Each language is labelled in itself so users can find theirs. */
export const NATIVE_NAMES: Record<Language, string> = {
  en: 'English',
  sv: 'Svenska',
  de: 'Deutsch',
  fr: 'Français',
  nl: 'Nederlands',
  'nl-BE': 'Nederlands (België)',
  'fr-BE': 'Français (Belgique)',
  'de-BE': 'Deutsch (Belgien)',
}

const loaders: Record<CatalogueLanguage, () => Promise<PartialResources>> = {
  en: async () => (await import('./en')).en,
  sv: async () => (await import('./sv')).sv,
  de: async () => (await import('./de')).de,
  fr: async () => (await import('./fr')).fr,
  nl: async () => (await import('./nl')).nl,
}

export function loadLocale(language: Language): Promise<PartialResources> {
  return loaders[catalogueOf(language)]()
}
