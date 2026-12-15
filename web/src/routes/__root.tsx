import type { QueryClient } from '@tanstack/react-query'
import { createRootRouteWithContext, Link, Outlet } from '@tanstack/react-router'
import { ArrowLeft, SearchX } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { AppShell } from '@/components/shell/app-shell'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

export interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  component: RootLayout,
  notFoundComponent: NotFound,
  pendingComponent: PagePending,
})

function RootLayout() {
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  )
}

function NotFound() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('pages.notFound.title')} />
      <EmptyState
        icon={SearchX}
        title={t('pages.notFound.title')}
        action={
          <Button asChild variant="outline">
            <Link to="/">
              <ArrowLeft aria-hidden="true" />
              {t('pages.notFound.action')}
            </Link>
          </Button>
        }
      >
        {t('pages.notFound.body')}
      </EmptyState>
    </>
  )
}

/** Shown while a lazily loaded route chunk is fetched (after a short delay). */
function PagePending() {
  return (
    <div aria-hidden="true" className="space-y-4">
      <Skeleton className="h-8 w-48" />
      <Skeleton className="h-4 w-96 max-w-full" />
      <Skeleton className="mt-8 h-64 w-full" />
    </div>
  )
}
