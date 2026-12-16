// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import '@/i18n'

import { QuestionCardBody } from './question-card'

vi.mock('@/viz', () => ({ Visualization: () => <div>viz</div> }))

const result = (freshness?: object) => ({
  columns: [],
  data: [],
  rowCount: 0,
  truncated: false,
  freshness,
})

vi.mock('@/api/dashboards', () => ({
  questionViewOptions: (id: string) => ({
    queryKey: ['view', id],
    queryFn: () => Promise.resolve({ result: result({ mode: 'extract', refreshedAt: id }) }),
  }),
  questionRunOptions: (id: string) => ({
    queryKey: ['q', id],
    queryFn: () =>
      Promise.resolve({
        result: result(
          id === 'extract' ? { mode: 'extract', refreshedAt: '2026-01-02T03:04:05Z' } : undefined,
        ),
      }),
  }),
}))

function renderCard(id: string, stored = false) {
  const client = new QueryClient()
  render(
    <QueryClientProvider client={client}>
      <QuestionCardBody questionId={id} height={200} filters={[]} values={{}} stored={stored} />
    </QueryClientProvider>,
  )
}

describe('QuestionCardBody freshness', () => {
  it('shows an as-of badge for extract results', async () => {
    renderCard('extract')
    expect(await screen.findByText(/extract/i)).toBeTruthy()
  })
  it('shows no badge for live results', async () => {
    renderCard('live')
    await screen.findByText('viz')
    expect(screen.queryByText(/extract/i)).toBeNull()
  })
  it('runs the stored question through its own endpoint when asked to', async () => {
    renderCard('live', true)
    expect(await screen.findByText(/extract/i)).toBeTruthy()
  })
})
