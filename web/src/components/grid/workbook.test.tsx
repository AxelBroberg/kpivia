// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import { beforeAll, describe, expect, it, vi } from 'vitest'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'
import type { GridEngine, GridQuery, GridResult } from '@/grid/contract'

import { Workbook } from './workbook'

// jsdom has no layout, so the virtualiser would render no rows.
vi.mock('@tanstack/react-virtual', () => ({
  useVirtualizer: () => ({
    getVirtualItems: () => [{ index: 0, start: 0, end: 32 }],
    getTotalSize: () => 32,
    scrollToIndex: () => undefined,
  }),
}))

beforeAll(async () => {
  await ensureSections('grid', 'format')
})

function renderWithProviders(ui: React.ReactElement) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(<QueryClientProvider client={client}>{ui}</QueryClientProvider>)
}

const answer = (value: number, extra: Partial<GridResult> = {}): GridResult => ({
  result: {
    columns: [{ name: 'revenue', type: 'float' }],
    data: [[value]],
    rowCount: 1,
    truncated: false,
  },
  columns: [{ name: 'revenue', type: 'float', origin: 'base' }],
  steps: [],
  ...extra,
})

describe('Workbook previews', () => {
  it('shows the sampled preview first and replaces it with the exact result', async () => {
    let finishExact: (r: GridResult) => void = () => undefined
    const calls: GridQuery[] = []
    const engine: GridEngine = {
      run(q) {
        calls.push(q)
        if (q.preview) return Promise.resolve(answer(111, { approximate: true }))
        return new Promise((resolve) => {
          finishExact = resolve
        })
      },
    }
    renderWithProviders(
      <Workbook engine={engine} base={{ measures: [], dimensions: [] }} serverPivot explainable />,
    )
    expect(await screen.findByText(/111/)).toBeInTheDocument()
    expect(screen.getByText(/quick estimate from a sample/i)).toBeInTheDocument()
    finishExact(answer(222, { servedFrom: 'extract' }))
    expect(await screen.findByText(/222/)).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.queryByText(/quick estimate from a sample/i)).not.toBeInTheDocument()
    })
    expect(screen.getByText(/extract of the data/i)).toBeInTheDocument()
    expect(calls.some((c) => c.preview)).toBe(true)
    expect(calls.some((c) => !c.preview)).toBe(true)
  })

  it('does not ask for a preview without the server engine', async () => {
    const calls: GridQuery[] = []
    const engine: GridEngine = {
      run(q) {
        calls.push(q)
        return Promise.resolve(answer(5))
      },
    }
    renderWithProviders(<Workbook engine={engine} base={{ measures: [], dimensions: [] }} />)
    expect(await screen.findByText(/5/)).toBeInTheDocument()
    expect(calls.every((c) => !c.preview)).toBe(true)
  })
})
