// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { LayoutDashboard } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { type Dashboard, dashboardOptions } from '@/api/dashboards'
import { DashboardCanvas } from '@/components/dashboard/canvas'
import { DashboardFreshness } from '@/components/dashboard/dashboard-freshness'
import { FilterBar } from '@/components/dashboard/filter-bar'
import { crossFilterValues, type FilterValues } from '@/components/dashboard/filters'
import { EmptyState } from '@/components/shell/page'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { embedFilterValues } from '@/embed/filters'
import { useDocumentTitle } from '@/lib/use-document-title'

export const Route = createFileRoute('/embed/dashboards/$dashboardId')({
  component: EmbeddedDashboard,
})

function EmbeddedDashboard() {
  const { t } = useTranslation()
  const { dashboardId } = Route.useParams()
  const dashboard = useQuery(dashboardOptions(dashboardId))

  if (dashboard.isPending) return <Skeleton className="h-96 w-full" />
  if (dashboard.isError) {
    return (
      <EmptyState icon={LayoutDashboard} title={t('dashboards.notFound')}>
        {dashboard.error instanceof ApiError && dashboard.error.status === 403
          ? t('embed.forbidden')
          : ''}
      </EmptyState>
    )
  }
  return (
    <DashboardBody
      key={`${dashboard.data.id}:${String(dashboard.data.version)}`}
      dashboard={dashboard.data}
    />
  )
}

/** A dashboard for reading: no editing, sharing or deleting, whatever the person's roles. */
function DashboardBody({ dashboard }: { dashboard: Dashboard }) {
  const { t } = useTranslation()
  const search = Route.useSearch()
  useDocumentTitle(dashboard.name)
  const def = dashboard.definition
  const filters = def.filters ?? []
  const [values, setValues] = useState<FilterValues>(() =>
    embedFilterValues(filters, search.filters),
  )
  const [tabId, setTabId] = useState(() =>
    def.tabs.some((x) => x.id === search.tab) ? (search.tab ?? '') : (def.tabs[0]?.id ?? ''),
  )
  const activeTab = def.tabs.some((x) => x.id === tabId) ? tabId : (def.tabs[0]?.id ?? '')
  const cards = def.cards.filter((c) => c.tab === activeTab)

  return (
    <>
      {search.title !== false && (
        <div className="mb-3 flex items-start justify-between gap-2">
          <div className="min-w-0">
            <h1 className="truncate text-lg font-semibold">{dashboard.name}</h1>
            {dashboard.description && (
              <p className="text-sm text-muted-foreground">{dashboard.description}</p>
            )}
          </div>
          <DashboardFreshness
            dashboardId={dashboard.id}
            cards={cards}
            filters={filters}
            values={values}
          />
        </div>
      )}
      <FilterBar
        filters={filters}
        values={values}
        onChange={(id, v) => {
          setValues((cur) => ({ ...cur, [id]: v }))
        }}
        onClear={() => {
          setValues({})
        }}
      />
      <Tabs value={activeTab} onValueChange={setTabId} className="gap-0">
        {def.tabs.length > 1 && (
          <TabsList aria-label={t('dashboards.tabs')} className="mb-3">
            {def.tabs.map((x) => (
              <TabsTrigger key={x.id} value={x.id}>
                {x.name}
              </TabsTrigger>
            ))}
          </TabsList>
        )}
        <TabsContent value={activeTab}>
          {cards.length === 0 ? (
            <EmptyState icon={LayoutDashboard} title={t('dashboards.emptyTab')}>
              {t('dashboards.emptyTabBody')}
            </EmptyState>
          ) : (
            <DashboardCanvas
              dashboardId={dashboard.id}
              cards={cards}
              filters={filters}
              values={values}
              editable={false}
              onCrossFilter={(source, mark) => {
                setValues((cur) => crossFilterValues(filters, cur, source, mark) ?? cur)
              }}
              onLayout={noop}
              onDuplicate={noop}
              onRemove={noop}
              onEditText={noop}
            />
          )}
        </TabsContent>
      </Tabs>
    </>
  )
}

function noop() {
  // Embedded dashboards are read-only.
}
