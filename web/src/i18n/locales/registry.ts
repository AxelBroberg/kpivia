import type { PartialResources } from './en'

/**
 * Locale registry. To add a language: create `locales/<code>.ts` exporting a
 * `Resources` and add it here (code, native name, loader); it then becomes a
 * lazy chunk automatically. The i18n
 * catalogue test then enforces key and placeholder parity with English.
 */
export const LANGUAGES = ['en', 'sv', 'de', 'fr', 'nl'] as const
export type Language = (typeof LANGUAGES)[number]

/** Each language is labelled in itself so users can find theirs. */
export const NATIVE_NAMES: Record<Language, string> = {
  en: 'English',
  sv: 'Svenska',
  de: 'Deutsch',
  fr: 'Français',
  nl: 'Nederlands',
}

const loaders: Record<Language, () => Promise<PartialResources>> = {
  en: async () => (await import('./en')).en,
  sv: async () => (await import('./sv')).sv,
  de: async () => (await import('./de')).de,
  fr: async () => (await import('./fr')).fr,
  nl: async () => (await import('./nl')).nl,
}

export function loadLocale(language: Language): Promise<PartialResources> {
  return loaders[language]()
}
