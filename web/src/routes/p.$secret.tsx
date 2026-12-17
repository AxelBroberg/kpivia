// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { LayoutDashboard, Lock } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import type { Dashboard } from '@/api/dashboards'
import { publicDashboardOptions, type PublicLinkRef, unlockPublicLink } from '@/api/public-links'
import { DashboardCanvas } from '@/components/dashboard/canvas'
import { FilterBar } from '@/components/dashboard/filter-bar'
import { defaultValues, type FilterValues } from '@/components/dashboard/filters'
import { EmptyState } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useDocumentTitle } from '@/lib/use-document-title'
import type { VizSettings, VizType } from '@/viz'

export const Route = createFileRoute('/p/$secret')({
  component: PublicDashboardPage,
})

const noop = () => {
  // A public dashboard is read-only.
}

/** A dashboard opened through a public link: no sign-in and no app shell. */
function PublicDashboardPage() {
  const { t } = useTranslation()
  const { secret } = Route.useParams()
  const [unlock, setUnlock] = useState<string>()
  const dashboard = useQuery(publicDashboardOptions(secret, unlock))

  if (dashboard.isPending) {
    return (
      <main id="main" className="p-4">
        <Skeleton className="h-96 w-full" />
      </main>
    )
  }
  if (dashboard.isError) {
    return (
      <main id="main" className="mx-auto max-w-xl p-6">
        <EmptyState icon={LayoutDashboard} title={t('publicLinks.page.notFound')}>
          {t('publicLinks.page.notFoundBody')}
        </EmptyState>
      </main>
    )
  }
  const d = dashboard.data
  if (d.requiresPassword || !d.definition || !d.dashboardId) {
    return <PasswordForm secret={secret} onUnlocked={setUnlock} />
  }
  return (
    <main id="main" className="p-4">
      <PublicDashboard
        key={d.dashboardId}
        secret={secret}
        unlock={unlock}
        dashboardId={d.dashboardId}
        name={d.name ?? ''}
        definition={d.definition}
        cards={d.cards ?? []}
        expiresAt={d.expiresAt}
      />
    </main>
  )
}

function PasswordForm({
  secret,
  onUnlocked,
}: {
  secret: string
  onUnlocked: (token: string) => void
}) {
  const { t } = useTranslation()
  const [password, setPassword] = useState('')
  const unlock = useMutation({
    mutationFn: () => unlockPublicLink(secret, password),
    onSuccess: (r) => {
      onUnlocked(r.token)
    },
  })
  const error = unlock.error
  const message =
    error instanceof ApiError && error.status === 429
      ? t('publicLinks.page.locked')
      : error
        ? t('publicLinks.page.wrong')
        : ''
  return (
    <main id="main" className="mx-auto grid max-w-sm gap-4 p-6">
      <h1 className="flex items-center gap-2 text-lg font-semibold">
        <Lock aria-hidden="true" className="size-5" />
        {t('publicLinks.page.passwordTitle')}
      </h1>
      <form
        className="grid gap-3"
        onSubmit={(e) => {
          e.preventDefault()
          if (password !== '') unlock.mutate()
        }}
      >
        <div className="grid gap-1">
          <Label htmlFor="public-link-password">{t('publicLinks.page.passwordLabel')}</Label>
          <Input
            id="public-link-password"
            type="password"
            autoComplete="off"
            value={password}
            maxLength={512}
            aria-invalid={message !== ''}
            aria-describedby={message ? 'public-link-error' : undefined}
            onChange={(e) => {
              setPassword(e.currentTarget.value)
            }}
          />
          {message && (
            <p id="public-link-error" role="alert" className="text-sm text-destructive">
              {message}
            </p>
          )}
        </div>
        <Button type="submit" disabled={password === '' || unlock.isPending}>
          {t('publicLinks.page.open')}
        </Button>
      </form>
    </main>
  )
}

function PublicDashboard({
  secret,
  unlock,
  dashboardId,
  name,
  definition,
  cards: visualisations,
  expiresAt,
}: {
  secret: string
  unlock: string | undefined
  dashboardId: string
  name: string
  definition: Dashboard['definition']
  cards: { cardId: string; visualisation?: Record<string, unknown> }[]
  expiresAt?: string
}) {
  const { t, i18n } = useTranslation()
  useDocumentTitle(name)
  const filters = definition.filters ?? []
  const parameters = definition.parameters ?? []
  const [values, setValues] = useState<FilterValues>(() => defaultValues(filters))
  const [tabId, setTabId] = useState(definition.tabs[0]?.id ?? '')
  const activeTab = definition.tabs.some((x) => x.id === tabId)
    ? tabId
    : (definition.tabs[0]?.id ?? '')
  const cards = definition.cards.filter((c) => c.tab === activeTab)
  const ref = useMemo<PublicLinkRef>(
    () => ({
      secret,
      unlock,
      visualisations: Object.fromEntries(
        visualisations.map((c) => [
          c.cardId,
          c.visualisation as { type?: VizType; settings?: VizSettings } | undefined,
        ]),
      ),
    }),
    [secret, unlock, visualisations],
  )

  return (
    <>
      <div className="mb-3 min-w-0">
        <h1 className="truncate text-lg font-semibold">{name}</h1>
        {expiresAt && (
          <p className="text-sm text-muted-foreground">
            {t('publicLinks.page.expiresAt', {
              date: new Date(expiresAt).toLocaleString(i18n.language),
            })}
          </p>
        )}
      </div>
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
        {definition.tabs.length > 1 && (
          <TabsList aria-label={t('dashboards.tabs')} className="mb-3">
            {definition.tabs.map((x) => (
              <TabsTrigger key={x.id} value={x.id}>
                {x.name}
              </TabsTrigger>
            ))}
          </TabsList>
        )}
        <TabsContent value={activeTab}>
          <DashboardCanvas
            dashboardId={dashboardId}
            publicLink={ref}
            cards={cards}
            filters={filters}
            values={values}
            parameters={parameters}
            editable={false}
            onLayout={noop}
            onDuplicate={noop}
            onRemove={noop}
            onEditText={noop}
          />
        </TabsContent>
      </Tabs>
    </>
  )
}
