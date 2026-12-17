// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { type QueryClient, useQueryClient } from '@tanstack/react-query'
import {
  createRootRouteWithContext,
  Link,
  Outlet,
  redirect,
  useNavigate,
  useRouterState,
} from '@tanstack/react-router'
import { ArrowLeft, SearchX } from 'lucide-react'
import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import {
  sessionQueryOptions,
  setupStatusQueryOptions,
  signedOut,
  UNAUTHENTICATED_EVENT,
} from '@/api/auth'

import { AppShell } from '@/components/shell/app-shell'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Toaster } from '@/components/ui/sonner'
import { offlineSupported } from '@/lib/offline/idb'
import { isPublicPath } from '@/lib/safe-redirect'

export interface RouterContext {
  queryClient: QueryClient
}

export const Route = createRootRouteWithContext<RouterContext>()({
  // Every page except the sign-in pages needs a session. Without one, go to
  // first-run setup (no users yet) or to the sign-in page, which returns here.
  beforeLoad: async ({ context, location }) => {
    if (isPublicPath(location.pathname)) return
    // A paused query never answers, so a device that knows it is offline goes straight to its saved copies.
    if (!navigator.onLine && offlineSupported()) {
      redirect({ to: '/offline', search: {}, throw: true })
    }
    let session
    try {
      session = await context.queryClient.query({ ...sessionQueryOptions, staleTime: 'static' })
    } catch (error) {
      // No connection (not an answer from the server): saved dashboards still open.
      if (!(error instanceof ApiError) && offlineSupported()) {
        redirect({ to: '/offline', search: {}, throw: true })
      }
      throw error
    }
    if (session) {
      // The MFA policy requires this user to enrol: nothing else works yet.
      if (session.mfaEnrolmentRequired && location.pathname !== '/account/security') {
        redirect({ to: '/account/security', throw: true })
      }
      return
    }
    const setup = await context.queryClient.query(setupStatusQueryOptions)
    if (setup.required) redirect({ to: '/setup', throw: true })
    redirect({ to: '/login', search: { redirect: location.href }, throw: true })
  },
  component: RootLayout,
  notFoundComponent: NotFound,
  pendingComponent: PagePending,
})

function RootLayout() {
  const pathname = useRouterState({ select: (s) => s.location.pathname })
  const href = useRouterState({ select: (s) => s.location.href })
  const queryClient = useQueryClient()
  const navigate = useNavigate()

  // An API call answered 401: the session expired or was ended elsewhere.
  useEffect(() => {
    const onUnauthenticated = () => {
      if (isPublicPath(globalThis.location.pathname)) return
      signedOut(queryClient)
      void navigate({ to: '/login', search: { redirect: href } })
    }
    globalThis.addEventListener(UNAUTHENTICATED_EVENT, onUnauthenticated)
    return () => {
      globalThis.removeEventListener(UNAUTHENTICATED_EVENT, onUnauthenticated)
    }
  }, [queryClient, navigate, href])

  if (isPublicPath(pathname)) {
    return (
      <>
        <Outlet />
        <Toaster />
      </>
    )
  }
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
