// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute, Outlet } from '@tanstack/react-router'
import { useEffect } from 'react'

import { EmbedProvider } from '@/embed/connection'
import { isFontPreset, normalizeColor } from '@/lib/branding'
import { useBranding } from '@/lib/branding-provider'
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
    accent?: string
    font?: string
  } => ({
    host: text(search.host),
    hostOrigin: text(search.hostOrigin),
    title:
      search.title === false || search.title === 'false' || search.title === '0'
        ? false
        : undefined,
    filters: text(search.filters),
    tab: text(search.tab),
    // The host's branding: an accent colour (#rrggbb, the hash optional) and a font preset.
    // The router parses an all-digit value such as 123456 as a number.
    accent: normalizeColor(
      typeof search.accent === 'number' ? String(search.accent) : text(search.accent),
    ),
    font: isFontPreset(text(search.font)) ? text(search.font) : undefined,
  }),
  component: EmbedLayout,
})

function EmbedLayout() {
  const search = Route.useSearch()
  const { setOverrides } = useBranding()
  useEffect(() => {
    setOverrides({ primaryColor: search.accent, font: search.font })
    return () => {
      setOverrides({})
    }
  }, [search.accent, search.font, setOverrides])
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
