import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { TriangleAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { statusQueryOptions } from '@/api/status'

/**
 * Tells administrators that background jobs or scheduled deliveries failed
 * recently. People without the settings permission get a 403 and see nothing.
 */
export function AdminAlertNotice() {
  const { t } = useTranslation()
  const status = useQuery({ ...statusQueryOptions, retry: false })
  const alerts = status.data?.alerts
  if (!alerts || alerts.length === 0) return null
  return (
    <section
      aria-label={t('status.alertRegion')}
      className="mb-6 flex items-start gap-3 rounded-xl border border-destructive/50 bg-destructive/5 p-4"
    >
      <TriangleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
      <p className="text-sm">
        {t('status.alertBanner', { count: alerts.reduce((n, a) => n + a.count, 0) })}{' '}
        <Link to="/admin/status" className="underline underline-offset-4">
          {t('status.alertView')}
        </Link>
      </p>
    </section>
  )
}
