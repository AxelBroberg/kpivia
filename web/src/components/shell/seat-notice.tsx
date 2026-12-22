// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { Users } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { myPermissionsQueryOptions } from '@/api/access'
import { licenseSeatsQueryOptions } from '@/api/license'

/**
 * Tells administrators that the seats of the license are all used or
 * exceeded. The meter is advisory: it never locks out an existing user and
 * only the activation of new people is refused, after a courtesy period.
 * People without the settings permission see nothing.
 */
export function SeatNotice() {
  const { t, i18n } = useTranslation()
  const canManage = useQuery(myPermissionsQueryOptions).data?.includes('settings.manage') === true
  const seats = useQuery({ ...licenseSeatsQueryOptions, enabled: canManage }).data
  // The license page shows the same facts in full.
  const onLicensePage = useRouterState({ select: (s) => s.location.pathname === '/admin/license' })
  if (onLicensePage || !seats?.enforced || !seats.atLimit) return null

  const message = seats.blocking
    ? t('license.seats.blocking')
    : seats.overLimit
      ? t('license.seats.over', {
          named: seats.named,
          viewers: seats.viewers,
          date: seats.courtesyEnds
            ? new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(
                new Date(seats.courtesyEnds),
              )
            : '',
        })
      : t('license.seats.atLimit', { named: seats.named, viewers: seats.viewers })
  return (
    <section
      aria-label={t('license.seats.region')}
      className={`mb-3 rounded-lg border px-3 py-2 ${seats.blocking ? 'border-destructive/50 bg-destructive/5' : 'bg-card'}`}
    >
      <div className="flex items-start gap-3">
        <Users aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <p className="min-w-0 flex-1 text-sm">{message}</p>
      </div>
    </section>
  )
}
