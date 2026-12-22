// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { setupStatusQueryOptions } from '@/api/auth'
import { ApiError } from '@/api/client'

/** Translates an API error using its stable problem code. */
export function useErrorMessage() {
  const { t, i18n } = useTranslation()
  return (error: unknown): string => {
    if (error instanceof ApiError) {
      // A 413 without problem details comes from a proxy, not from Kpivia.
      if (error.status === 413 && !error.problem) return t('auth.errors.requestTooLarge')
      const code = error.problem?.code
      const key = `auth.errors.${code ?? ''}`
      if (code && i18n.exists(key)) {
        return t(key as 'auth.errors.generic', {
          ...(error.problem as Record<string, unknown>),
          message: error.message,
        })
      }
      return t('auth.errors.generic', { message: error.message })
    }
    return t('auth.errors.generic', { message: error instanceof Error ? error.message : '' })
  }
}

/** Minimum password length of this server (from the setup status). */
export function usePasswordMinLength(): number {
  const { data } = useQuery(setupStatusQueryOptions)
  return data?.passwordMinLength ?? 12
}
