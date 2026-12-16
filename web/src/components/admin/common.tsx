// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { FormError } from '@/components/auth/fields'
import { EmptyState } from '@/components/shell/page'

/** Shows a friendly notice for 403 and the problem details otherwise. */
export function QueryError({
  error,
  icon,
  title,
  permission,
}: {
  error: unknown
  icon: LucideIcon
  title: string
  permission: string
}) {
  const { t } = useTranslation()
  if (error instanceof ApiError && error.status === 403) {
    return (
      <EmptyState icon={icon} title={title}>
        {t('access.forbidden', { permission })}
      </EmptyState>
    )
  }
  return <FormError error={error} />
}
