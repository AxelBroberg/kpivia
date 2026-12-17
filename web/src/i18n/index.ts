// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import i18n from 'i18next'
import { initReactI18next } from 'react-i18next'

import { en } from './locales/en'
import { registerRequiredSections } from './sections'
import { catalogueOf, LANGUAGES, loadLocale, type Language } from './locales/registry'

export { LANGUAGES, NATIVE_NAMES } from './locales/registry'
export type { Language } from './locales/registry'

/** localStorage key; public/theme-init.js reads the same key before first paint. */
export const LANGUAGE_STORAGE_KEY = 'kpivia-language'

export function isLanguage(value: unknown): value is Language {
  return typeof value === 'string' && (LANGUAGES as readonly string[]).includes(value)
}

/** Saved choice first, then the browser's preferred languages, then English. */
export function detectLanguage(): Language {
  try {
    const stored = localStorage.getItem(LANGUAGE_STORAGE_KEY)
    if (isLanguage(stored)) return stored
  } catch {
    // Storage unavailable.
  }
  for (const tag of navigator.languages) {
    // Exact regional match first (nl-BE), then the base language (nl-NL -> nl).
    const exact = LANGUAGES.find((l) => l.toLowerCase() === tag.toLowerCase())
    if (exact) return exact
    const base = tag.toLowerCase().split('-')[0]
    if (isLanguage(base)) return base
  }
  return 'en'
}

type LanguageSaver = (language: Language) => void
let languageSaver: LanguageSaver | undefined

/** Registers the function that also stores a chosen language on the server (set by the API layer to avoid an import cycle). */
export function setLanguageSaver(saver: LanguageSaver | undefined) {
  languageSaver = saver
}

export async function changeLanguage(language: Language, persist = true) {
  await ensureLoaded(language)
  try {
    if (persist) localStorage.setItem(LANGUAGE_STORAGE_KEY, language)
  } catch {
    // Not persisted; the choice still applies to this page.
  }
  if (persist) languageSaver?.(language)
  await i18n.changeLanguage(language)
}

/** Fetches the locale chunk (once) and registers it with i18next. */
async function ensureLoaded(language: Language) {
  const catalogue = catalogueOf(language)
  if (!i18n.hasResourceBundle(catalogue, 'translation')) {
    i18n.addResourceBundle(catalogue, 'translation', await loadLocale(catalogue), true, true)
  }
  // Lazy sections (see sections.ts) already needed by the open page.
  await registerRequiredSections(catalogue)
}

i18n.on('languageChanged', (language) => {
  document.documentElement.lang = language
})

// English is bundled (it is the fallback and the source of the keys); every
// other locale is a separate chunk loaded on demand, so adding languages does
// not grow the initial JS. `i18nReady` resolves once the detected language is
// loaded; main.tsx waits for it so the first render is already translated.
const initialLanguage = detectLanguage()

void i18n.use(initReactI18next).init({
  resources: { en: { translation: en } },
  lng: 'en',
  fallbackLng: 'en',
  supportedLngs: LANGUAGES,
  initAsync: false,
  interpolation: { escapeValue: false }, // React escapes output.
})

export const i18nReady: Promise<void> = changeLanguage(initialLanguage, false).catch(
  () => undefined,
)

export default i18n
