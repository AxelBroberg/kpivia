// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { CloudOff, LayoutDashboard } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { DashboardCanvas } from '@/components/dashboard/canvas'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { type DashboardSnapshot, openExistingSnapshotStore } from '@/lib/offline/service'
import { Visualization } from '@/viz'

export const Route = createFileRoute('/offline')({
  validateSearch: (search: Record<string, unknown>): { d?: string } =>
    typeof search.d === 'string' ? { d: search.d } : {},
  component: OfflinePage,
})

const snapshots = {
  queryKey: ['offline', 'snapshots'],
  queryFn: async () => (await (await openExistingSnapshotStore())?.list<DashboardSnapshot>()) ?? [],
  // Reads local data only; never ask the network, never keep it in memory longer than needed.
  networkMode: 'always' as const,
  gcTime: 0,
  retry: false,
}

/**
 * Saved dashboards, readable without a connection. Public like the sign-in
 * page: no session can be checked offline, and what is shown is only what an
 * administrator allowed this device to keep and what is still within its
 * retention period. Signing out removes all of it.
 */
function OfflinePage() {
  const { t, i18n } = useTranslation()
  const { d } = Route.useSearch()
  const list = useQuery(snapshots)
  const when = (ms: number) =>
    new Intl.DateTimeFormat(i18n.language, { dateStyle: 'medium', timeStyle: 'short' }).format(ms)

  const back = (
    <Button asChild variant="outline">
      <a href="/">{t('offline.reconnect')}</a>
    </Button>
  )

  if (list.isPending) return <Skeleton className="m-6 h-96" />
  const all = list.data ?? []
  const open = d ? all.find((s) => s.id === d) : undefined

  if (!open) {
    return (
      <main className="mx-auto w-full max-w-3xl px-4 py-6">
        <PageHeader
          title={t('offline.title')}
          description={t('offline.description')}
          actions={back}
        />
        {all.length === 0 ? (
          <EmptyState icon={CloudOff} title={t('offline.none')}>
            {t('offline.noneBody')}
          </EmptyState>
        ) : (
          <ul className="divide-y rounded-md border">
            {all.map((s) => (
              <li key={s.id}>
                <Link
                  to="/offline"
                  search={{ d: s.id }}
                  className="flex min-h-11 items-center gap-3 px-3 py-2 hover:bg-accent"
                >
                  <LayoutDashboard aria-hidden="true" className="size-4 text-muted-foreground" />
                  <span className="min-w-0 flex-1 truncate font-medium">
                    {s.payload.dashboard.name}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {t('offline.savedAt', { time: when(s.savedAt) })}
                  </span>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </main>
    )
  }

  const { dashboard, cards: runs } = open.payload
  const def = dashboard.definition
  const tab = def.tabs[0]?.id
  const cards = def.cards.filter((c) => c.tab === tab)
  return (
    <main className="mx-auto w-full max-w-7xl px-4 py-6">
      <PageHeader
        title={dashboard.name}
        description={t('offline.copyNote', { time: when(open.savedAt) })}
        actions={
          <>
            <Button asChild variant="outline">
              <Link to="/offline" search={{}}>
                {t('offline.all')}
              </Link>
            </Button>
            {back}
          </>
        }
      />
      <DashboardCanvas
        cards={cards}
        filters={[]}
        values={{}}
        editable={false}
        onLayout={() => undefined}
        onDuplicate={() => undefined}
        onRemove={() => undefined}
        onEditText={() => undefined}
        custom={(card) => {
          if (card.type !== 'question') return null
          const run = runs[card.id]
          if (!run)
            return <p className="p-2 text-sm text-muted-foreground">{t('offline.cardMissing')}</p>
          return (
            <Visualization
              result={run.result}
              type={run.type}
              settings={run.settings}
              tableToggle={run.type !== 'kpi'}
              height={Math.max(120, card.h * 72 - 136)}
            />
          )
        }}
      />
    </main>
  )
}
