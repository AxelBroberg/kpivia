// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute, Outlet } from '@tanstack/react-router'

import { EmbedProvider } from '@/embed/connection'
import { EmbedGate } from '@/embed/gate'

function text(value: unknown): string | undefined {
  return typeof value === 'string' && value !== '' && value.length <= 2048 ? value : undefined
}

/**
 * Pages in /embed run inside Microsoft 365 (Teams, SharePoint). They have no
 * sign-in page and no app shell: the host supplies the identity (ADR-0022).
 * The search parameters hold no secrets.
 */
export const Route = createFileRoute('/embed')({
  validateSearch: (
    search: Record<string, unknown>,
  ): {
    host?: string
    hostOrigin?: string
    title?: boolean
    filters?: string
    tab?: string
  } => ({
    host: text(search.host),
    hostOrigin: text(search.hostOrigin),
    title:
      search.title === false || search.title === 'false' || search.title === '0'
        ? false
        : undefined,
    filters: text(search.filters),
    tab: text(search.tab),
  }),
  component: EmbedLayout,
})

function EmbedLayout() {
  const search = Route.useSearch()
  return (
    <EmbedProvider search={search}>
      <EmbedGate>
        <main id="main" className="p-3">
          <Outlet />
        </main>
      </EmbedGate>
    </EmbedProvider>
  )
}
