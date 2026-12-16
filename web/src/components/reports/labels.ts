import i18n from '@/i18n'

/**
 * Translates a key built at run time (band, element and option names). The
 * calling component also uses `useTranslation`, so it re-renders when the
 * language changes.
 */
export function tl(key: string, options?: Record<string, unknown>): string {
  return String(i18n.t(key as never, options as never))
}
