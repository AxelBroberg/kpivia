// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'

const models = [
  {
    id: '01940000-0000-7000-8000-000000000030',
    version: 1,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [{ name: 'status', label: 'Status', type: 'string' }],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Q4 sales review',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}
const definition = {
  schemaVersion: 1,
  queries: [],
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [] }],
}

function setup(ai: unknown, answer: () => Response = () => problemResponse(500, 'unused')) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
          key,
          description: key,
        })),
      }),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
    'GET /api/v1/ai/status': () => jsonResponse(ai),
    'POST /api/v1/ai/question': answer,
  })
}

async function openDesigner() {
  const user = userEvent.setup()
  await renderApp(`/documents/${id}`)
  const [open] = await screen.findAllByRole('button', { name: 'Edit queries…' })
  if (!open) throw new Error('no button')
  await user.click(open)
  const dialog = await screen.findByRole('dialog', { name: 'Queries' })
  await user.click(within(dialog).getByRole('button', { name: 'Add query' }))
  await within(dialog).findByTestId('query-designer')
  return { user, dialog }
}

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (q: string) => ({
    matches: q.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})
afterEach(() => {
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
})

describe('ask a question', () => {
  it('is hidden while the assistant is off', async () => {
    const fetchMock = setup({ enabled: false })
    const { dialog } = await openDesigner()
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(
          ([r]) => new URL((r as Request).url).pathname === '/api/v1/ai/status',
        ),
      ).toBe(true)
    })
    expect(within(dialog).queryByRole('form', { name: 'Ask a question' })).toBeNull()
  })

  it('fills in the query from the answer and says where the question goes', async () => {
    let asked = ''
    setup({ enabled: true, provider: 'ollama:11434/llama3' }, () =>
      jsonResponse({
        query: {
          measures: ['orders.revenue'],
          dimensions: [{ field: 'orders.status' }],
          limit: 100,
        },
        explanation: 'Revenue per status.',
        provider: 'ollama:11434/llama3',
      }),
    )
    const { user, dialog } = await openDesigner()
    const form = await within(dialog).findByRole('form', { name: 'Ask a question' })
    expect(within(form).getByText(/sent to ollama:11434\/llama3/)).toBeTruthy()
    const box = within(form).getByRole('textbox')
    await user.type(box, 'revenue by status')
    asked = (box as HTMLInputElement).value
    await user.click(within(form).getByRole('button', { name: 'Ask' }))
    expect(await within(form).findByText('Revenue per status.')).toBeTruthy()
    expect(asked).toBe('revenue by status')
    // The designer now holds the generated query.
    expect((await within(dialog).findAllByText('Revenue')).length).toBeGreaterThan(0)
  })

  it('shows the reason when the question cannot be answered', async () => {
    setup({ enabled: true, provider: 'h/m' }, () =>
      problemResponse(
        422,
        'The assistant cannot answer that with the available data: no such field',
      ),
    )
    const { user, dialog } = await openDesigner()
    const form = await within(dialog).findByRole('form', { name: 'Ask a question' })
    await user.type(within(form).getByRole('textbox'), 'salaries')
    await user.click(within(form).getByRole('button', { name: 'Ask' }))
    expect(await within(form).findByRole('alert')).toBeTruthy()
  })
})
