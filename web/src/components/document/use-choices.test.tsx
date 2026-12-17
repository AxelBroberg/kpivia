// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { emptyDocument } from './model'
import type { DocumentPrompt } from './prompts'
import { useChoices } from './use-choices'
import { SavedDocumentContext, savedDocument } from './use-results'

const get = vi.hoisted(() => vi.fn())
const canQuery = vi.hoisted(() => ({ value: false }))

vi.mock('@/api/client', async (orig) => ({
  ...(await orig<typeof import('@/api/client')>()),
  api: { GET: get },
}))
vi.mock('./use-results', async (orig) => ({
  ...(await orig<typeof import('./use-results')>()),
  useCanQuery: () => canQuery.value,
}))

const region: DocumentPrompt = {
  id: 'region',
  label: 'Region',
  type: 'text',
  multi: true,
  values: { kind: 'field', model: 'r', field: 'region' },
}
const city: DocumentPrompt = {
  id: 'city',
  label: 'City',
  type: 'text',
  dependsOn: 'region',
  values: { kind: 'field', model: 'r', field: 'city' },
}
const definition = { ...emptyDocument(), prompts: [region, city] }

function wrapper() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  const saved = savedDocument('doc-1', 1, [], [region, city])
  return ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>
      <SavedDocumentContext.Provider value={saved}>{children}</SavedDocumentContext.Provider>
    </QueryClientProvider>
  )
}

const fieldValueCalls = () =>
  get.mock.calls.filter(([path]) => path === '/api/v1/documents/{documentId}/field-values')

const queryOf = (call: number) =>
  (fieldValueCalls()[call]?.[1] as { params: { query: Record<string, unknown> } }).params.query

describe('useChoices for a viewer without the query builder', () => {
  beforeEach(() => {
    get.mockReset()
    canQuery.value = false
  })

  it('asks the saved document to narrow by the parent answer', async () => {
    get.mockResolvedValue({
      data: { columns: [{ name: 'r.city', type: 'string' }], data: [['Berlin', 'Paris']] },
      response: new Response(),
    })
    const { result: r } = renderHook(() => useChoices(city, definition, ['EU', "O'Brien 100%"]), {
      wrapper: wrapper(),
    })
    await waitFor(() => {
      expect(r.current?.status).toBe('ready')
    })
    expect(r.current?.items.map((i) => i.value)).toEqual(['Berlin', 'Paris'])
    expect(queryOf(0)).toEqual({
      field: 'r.city',
      promptId: 'city',
      parent: ['EU', "O'Brien 100%"],
    })
  })

  it('sends numbers and booleans of the parent answer as text', async () => {
    get.mockResolvedValue({
      data: { columns: [{ name: 'r.city', type: 'string' }], data: [['Berlin']] },
      response: new Response(),
    })
    const numeric = { ...region, type: 'number' as const, multi: false }
    const def = { ...emptyDocument(), prompts: [numeric, city] }
    const { result: r } = renderHook(() => useChoices(city, def, [12.5]), { wrapper: wrapper() })
    await waitFor(() => {
      expect(r.current?.status).toBe('ready')
    })
    expect(queryOf(0).parent).toEqual(['12.5'])
  })

  it('does not narrow while the parent has no answer, and refetches when it changes', async () => {
    get.mockResolvedValue({
      data: { columns: [{ name: 'r.city', type: 'string' }], data: [['Berlin']] },
      response: new Response(),
    })
    const w = wrapper()
    const { result: r, rerender } = renderHook(
      ({ answer }: { answer?: string[] }) => useChoices(city, definition, answer),
      { wrapper: w, initialProps: {} },
    )
    await waitFor(() => {
      expect(r.current?.status).toBe('ready')
    })
    expect(queryOf(0)).toEqual({ field: 'r.city' })
    rerender({ answer: ['EU'] })
    await waitFor(() => {
      expect(fieldValueCalls()).toHaveLength(2)
    })
    expect(queryOf(1)).toEqual({ field: 'r.city', promptId: 'city', parent: ['EU'] })
    rerender({ answer: ['US'] })
    await waitFor(() => {
      expect(fieldValueCalls()).toHaveLength(3)
    })
    expect(queryOf(2).parent).toEqual(['US'])
  })

  it('does not name a parent for a prompt that does not cascade', async () => {
    get.mockResolvedValue({
      data: { columns: [{ name: 'r.region', type: 'string' }], data: [['EU']] },
      response: new Response(),
    })
    const { result: r } = renderHook(() => useChoices(region, definition, ['x']), {
      wrapper: wrapper(),
    })
    await waitFor(() => {
      expect(r.current?.status).toBe('ready')
    })
    expect(queryOf(0)).toEqual({ field: 'r.region' })
  })
})
