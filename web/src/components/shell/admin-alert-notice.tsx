// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { statusQueryOptions } from '@/api/status'
import { myPermissionsQueryOptions } from '@/api/access'
import { Button } from '@/components/ui/button'

/**
 * Tells administrators that background jobs or scheduled deliveries failed
 * recently. People without the settings permission get a 403 and see nothing.
 */
export function AdminAlertNotice() {
  const { t } = useTranslation()
  const canManage = useQuery(myPermissionsQueryOptions).data?.includes('settings.manage') === true
  const status = useQuery({ ...statusQueryOptions, retry: false, enabled: canManage })
  const alerts = status.data?.alerts
  if (!alerts || alerts.length === 0) return null
  return (
    <section
      aria-label={t('status.alertRegion')}
      className="mb-3 flex items-center gap-3 rounded-lg border border-destructive/50 bg-destructive/5 px-3 py-2"
    >
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
      <p className="flex-1 pt-0.5 text-sm">
        {t('status.alertBanner', { count: alerts.reduce((n, a) => n + a.count, 0) })}
      </p>
      <Button asChild variant="outline" size="sm">
        <Link to="/admin/status">{t('status.alertView')}</Link>
      </Button>
    </section>
  )
}
