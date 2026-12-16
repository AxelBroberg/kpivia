// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { changeLanguage, isLanguage, LANGUAGE_STORAGE_KEY } from '.'

/**
 * Applies the instance default language (KPIVIA_DEFAULT_LANGUAGE) for people
 * who have not chosen one. Runs after the first render, so it never delays
 * start-up; the default is not stored, so changing it on the server takes
 * effect for everyone who never picked a language.
 */
export async function applyInstanceDefault(fetcher: typeof fetch = fetch): Promise<void> {
  try {
    if (localStorage.getItem(LANGUAGE_STORAGE_KEY)) return
    const res = await fetcher('/api/v1/auth/setup', { headers: { Accept: 'application/json' } })
    if (!res.ok) return
    const body = (await res.json()) as { defaultLanguage?: unknown }
    if (isLanguage(body.defaultLanguage)) await changeLanguage(body.defaultLanguage, false)
  } catch {
    // Offline, storage blocked or unexpected payload: keep the detected language.
  }
}
