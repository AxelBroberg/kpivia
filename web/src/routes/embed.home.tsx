// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { LayoutDashboard } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { contentListOptions } from '@/api/dashboards'
import { EmptyState } from '@/components/shell/page'
import { Card, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/embed/home')({
  component: EmbeddedHome,
})

/** The personal tab: the dashboards this person can open. */
function EmbeddedHome() {
  const { t } = useTranslation()
  const search = Route.useSearch()
  const list = useQuery(contentListOptions('dashboard'))

  if (list.isPending) return <Skeleton className="h-40 w-full" />
  if (list.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t('dashboards.loadError')}
      </p>
    )
  }
  if (list.data.length === 0) {
    return (
      <EmptyState icon={LayoutDashboard} title={t('embed.home.empty')}>
        {t('embed.home.emptyBody')}
      </EmptyState>
    )
  }
  return (
    <>
      <h1 className="mb-3 text-lg font-semibold">{t('embed.home.title')}</h1>
      <ul className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
        {list.data.map((d) => (
          <li key={d.id}>
            <Card className="h-full transition-colors hover:bg-accent">
              <CardHeader>
                <CardTitle className="text-base">
                  <Link
                    to="/embed/dashboards/$dashboardId"
                    params={{ dashboardId: d.id }}
                    search={{ host: search.host, hostOrigin: search.hostOrigin }}
                  >
                    {d.name}
                  </Link>
                </CardTitle>
                {d.description && <CardDescription>{d.description}</CardDescription>}
              </CardHeader>
            </Card>
          </li>
        ))}
      </ul>
    </>
  )
}
