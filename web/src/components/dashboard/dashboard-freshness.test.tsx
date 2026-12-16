// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import '@/i18n'
import { axeViolations } from '@/test/axe'

import { DashboardFreshness } from './dashboard-freshness'

const at: Record<string, string> = {
  a: '2026-01-02T03:04:05Z',
  b: '2026-01-01T00:00:00Z',
}

vi.mock('@/api/dashboards', () => ({
  questionRunOptions: (id: string) => ({
    queryKey: ['q', id],
    queryFn: () =>
      Promise.resolve({
        result: {
          freshness:
            id === 'live'
              ? { mode: 'live' }
              : { mode: 'extract', extractId: id, refreshedAt: at[id] },
        },
      }),
  }),
}))

const card = (questionId: string) =>
  ({ id: questionId, type: 'question', questionId, tab: 't', x: 0, y: 0, w: 1, h: 1 }) as never

function show(ids: string[]) {
  return render(
    <QueryClientProvider client={new QueryClient()}>
      <DashboardFreshness cards={ids.map(card)} filters={[]} values={{}} />
    </QueryClientProvider>,
  )
}

describe('DashboardFreshness', () => {
  it('shows the oldest extract tile and a refresh action', async () => {
    show(['a', 'b', 'live'])
    document.title = 'test'
    const status = await screen.findByRole('status')
    expect(status).toHaveTextContent(new Date(at.b ?? '').toLocaleString('en'))
    expect(screen.getByRole('button', { name: /refresh data/i })).toBeVisible()
    expect(await axeViolations()).toEqual([])
  })

  it('renders nothing when every tile is live', async () => {
    const { container } = show(['live'])
    await new Promise((r) => setTimeout(r, 20))
    expect(container).toBeEmptyDOMElement()
  })
})
