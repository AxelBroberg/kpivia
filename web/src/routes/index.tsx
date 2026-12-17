// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { ArrowRight, Compass, Database, LayoutDashboard, RefreshCw } from 'lucide-react'
import { Trans, useTranslation } from 'react-i18next'

import { versionQueryOptions } from '@/api/queries'
import { PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/')({
  component: HomePage,
})

const steps = [
  { to: '/data-sources', icon: Database, title: 'home.stepConnect', hint: 'home.stepConnectHint' },
  { to: '/documents/new', icon: Compass, title: 'home.stepExplore', hint: 'home.stepExploreHint' },
  {
    to: '/dashboards',
    icon: LayoutDashboard,
    title: 'home.stepDashboard',
    hint: 'home.stepDashboardHint',
  },
] as const

function HomePage() {
  const { t } = useTranslation()

  return (
    <>
      <PageHeader title={t('home.title')} description={t('home.subtitle')} />

      <section aria-labelledby="get-started" className="space-y-3">
        <h2 id="get-started" className="text-sm font-medium text-muted-foreground">
          {t('home.getStarted')}
        </h2>
        <ol className="grid gap-3 md:grid-cols-3">
          {steps.map(({ to, icon: Icon, title, hint }, index) => (
            <li key={to}>
              <Link
                to={to}
                className="group flex h-full flex-col gap-3 rounded-xl border bg-card p-5 text-card-foreground shadow-xs transition-[border-color,box-shadow] outline-none hover:border-brand/40 hover:shadow-sm focus-visible:ring-2 focus-visible:ring-ring"
              >
                <div className="flex items-center justify-between">
                  <span className="flex size-9 items-center justify-center rounded-lg bg-brand-subtle text-brand">
                    <Icon aria-hidden="true" className="size-4.5" />
                  </span>
                  <span
                    aria-hidden="true"
                    className="text-xs font-medium text-muted-foreground tabular-nums"
                  >
                    {index + 1}/3
                  </span>
                </div>
                <div className="space-y-1">
                  <h3 className="flex items-center gap-1.5 text-sm font-semibold">
                    {t(title)}
                    <ArrowRight
                      aria-hidden="true"
                      className="size-3.5 opacity-0 transition-[opacity,translate] group-hover:translate-x-0.5 group-hover:opacity-100 group-focus-visible:opacity-100"
                    />
                  </h3>
                  <p className="text-sm text-muted-foreground">{t(hint)}</p>
                </div>
              </Link>
            </li>
          ))}
        </ol>
      </section>

      <ServerStatus />
    </>
  )
}

function ServerStatus() {
  const { t } = useTranslation()
  const version = useQuery(versionQueryOptions)

  return (
    <section aria-labelledby="server-title" className="mt-10">
      <Card className="gap-4 py-5">
        <CardHeader className="px-5">
          <CardTitle className="flex items-center gap-2">
            <h2 id="server-title" className="text-sm">
              {t('home.server')}
            </h2>
            {version.isSuccess && <Badge variant="success">{t('home.serverOnline')}</Badge>}
            {version.isError && <Badge variant="destructive">{t('home.serverOffline')}</Badge>}
          </CardTitle>
          <CardDescription>{t('app.tagline')}</CardDescription>
          <CardAction>
            <Button
              variant="outline"
              size="sm"
              onClick={() => void version.refetch()}
              disabled={version.isFetching}
            >
              <RefreshCw aria-hidden="true" className={version.isFetching ? 'animate-spin' : ''} />
              {t('common.refresh')}
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent className="px-5" aria-live="polite">
          {version.isPending ? (
            <>
              <span className="sr-only">{t('home.serverChecking')}</span>
              <Skeleton aria-hidden="true" className="h-5 w-64" />
            </>
          ) : version.isError ? (
            <p role="alert" className="text-sm text-destructive">
              {t('home.serverError', { message: version.error.message })}
            </p>
          ) : (
            <p className="font-mono text-sm text-muted-foreground">
              <Trans
                i18nKey="home.serverVersion"
                values={{ version: version.data.version, commit: version.data.commit.slice(0, 12) }}
                components={{
                  version: <span data-testid="server-version" className="text-foreground" />,
                }}
              />
            </p>
          )}
        </CardContent>
      </Card>
    </section>
  )
}
