import type { Resources } from './en'

/**
 * Locale registry. To add a language: create `locales/<code>.ts` exporting a
 * `Resources` and add it here (code, native name, loader); it then becomes a
 * lazy chunk automatically. The i18n
 * catalogue test then enforces key and placeholder parity with English.
 */
export const LANGUAGES = ['en', 'sv'] as const
export type Language = (typeof LANGUAGES)[number]

/** Each language is labelled in itself so users can find theirs. */
export const NATIVE_NAMES: Record<Language, string> = {
  en: 'English',
  sv: 'Svenska',
}

const loaders: Record<Language, () => Promise<Resources>> = {
  en: async () => (await import('./en')).en,
  sv: async () => (await import('./sv')).sv,
}

export function loadLocale(language: Language): Promise<Resources> {
  return loaders[language]()
}
