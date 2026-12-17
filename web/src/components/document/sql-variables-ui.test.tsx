// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const sourceId = '01940000-0000-7000-8000-000000000010'
const extractId = '01940000-0000-7000-8000-0000000000e1'

const result = {
  queryId: 'q1',
  columns: [{ name: 'x', type: 'integer' }],
  data: [[7]],
  rowCount: 1,
  truncated: false,
  durationMs: 5,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Variables',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const sqlQuery = {
  id: 'q1',
  name: 'Rows',
  query: {
    kind: 'sql',
    dataSourceId: sourceId,
    sql: 'SELECT x FROM t WHERE x >= {{min}}',
    variables: [{ name: 'min', type: 'number', default: 5 }],
  },
}

const definition = {
  schemaVersion: 1,
  queries: [sqlQuery],
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [] }],
}

function setup(def: unknown, queryResult: unknown = result, refresh = 202) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    [`PUT /api/v1/documents/${id}`]: () => jsonResponse({ ...base, version: 3, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder', 'query.sql'].map(
          (key) => ({ key, description: key }),
        ),
      }),
    'GET /api/v1/semantic/models': () => jsonResponse([]),
    'GET /api/v1/datasources': () =>
      jsonResponse({ items: [{ id: sourceId, name: 'Warehouse', kind: 'postgres' }] }),
    [`GET /api/v1/datasources/${sourceId}/catalog`]: () => jsonResponse({ tables: [] }),
    'GET /api/v1/query-history': () => jsonResponse({ items: [] }),
    'POST /api/v1/queries': () => jsonResponse(queryResult),
    [`POST /api/v1/extracts/${extractId}/refresh`]: () => jsonResponse({}, refresh),
  })
}

const calls = (fetchMock: ReturnType<typeof mockApi>, method: string, path: string) =>
  fetchMock.mock.calls
    .map(([input]) => input as Request)
    .filter((r) => r.method === method && new URL(r.url).pathname === path)

async function openPanel(user: ReturnType<typeof userEvent.setup>) {
  await renderApp(`/documents/${id}`)
  const [open] = await screen.findAllByRole('button', { name: 'Edit queries…' })
  if (!open) throw new Error('no Edit queries button')
  await user.click(open)
  return screen.findByRole('dialog', { name: 'Queries' })
}

beforeEach(async () => {
  localStorage.clear()
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('SQL variables in the query panel', () => {
  it('shows the detected variable with its type and default, and previews with the default', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition)
    const dialog = await openPanel(user)

    const group = await within(dialog).findByRole('group', { name: 'Variables in the statement' })
    expect(within(group).getByText('min')).toBeVisible()
    expect(within(group).getByRole('combobox', { name: 'Type of min' })).toHaveValue('number')
    expect(within(group).getByRole('textbox', { name: 'Default for min' })).toHaveValue('5')
    expect(within(group).getByText('The data preview uses the defaults.')).toBeVisible()

    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    expect(await within(dialog).findByText('1 row in 5 ms')).toBeVisible()
    // The value is written out for the ad hoc preview only, from the default.
    const body = (await calls(fetchMock, 'POST', '/api/v1/queries')[0]?.json()) as { sql: string }
    expect(body.sql).toBe('SELECT x FROM t WHERE x >= 5')
    expect(await axeViolations()).toEqual([])
  })

  it('binds a variable to a new prompt and saves the declaration, not a value', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition)
    const dialog = await openPanel(user)

    await user.selectOptions(
      await within(dialog).findByRole('combobox', { name: 'Ask when opening, for min' }),
      'New prompt…',
    )
    expect(
      within(dialog).getByRole('combobox', { name: 'Ask when opening, for min' }),
    ).toHaveDisplayValue('Ask: min')
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)).toHaveLength(1)
    })
    const saved = (await calls(fetchMock, 'PUT', `/api/v1/documents/${id}`)[0]?.json()) as {
      definition: {
        prompts: { id: string; type: string }[]
        queries: { query: { sql: string; variables: unknown[] } }[]
      }
    }
    const prompt = saved.definition.prompts[0]
    expect(prompt).toMatchObject({ type: 'number' })
    expect(saved.definition.queries[0]?.query.sql).toBe('SELECT x FROM t WHERE x >= {{min}}')
    expect(saved.definition.queries[0]?.query.variables).toEqual([
      { name: 'min', type: 'number', default: 5, prompt: prompt?.id },
    ])
  })

  it('declares a new variable as typed, and asks for a value when it has none', async () => {
    const user = userEvent.setup()
    setup({
      ...definition,
      queries: [
        { ...sqlQuery, query: { kind: 'sql', dataSourceId: sourceId, sql: 'SELECT {{a}}' } },
      ],
    })
    const dialog = await openPanel(user)
    // Opening a statement with an undeclared variable declares it, as text.
    const type = await within(dialog).findByRole('combobox', { name: 'Type of a' })
    expect(type).toHaveValue('text')
    await user.selectOptions(type, 'Number')
    expect(within(dialog).getByRole('textbox', { name: 'Default for a' })).toHaveValue('0')
    await user.clear(within(dialog).getByRole('textbox', { name: 'Default for a' }))
    expect(await within(dialog).findByRole('alert')).toHaveTextContent(
      'Give a a default, or ask it when the document opens.',
    )
  })
})

describe('extract refresh in the query panel', () => {
  const extract = {
    ...result,
    freshness: { mode: 'extract', extractId, refreshedAt: '2026-01-01T00:00:00Z' },
  }

  it('offers a 44 px Refresh extract action when an extract answered, and requests it', async () => {
    const user = userEvent.setup()
    const fetchMock = setup(definition, extract)
    const dialog = await openPanel(user)
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))

    const button = await within(dialog).findByRole('button', { name: 'Refresh extract' })
    expect(button).toHaveClass('min-h-11')
    await user.click(button)
    await waitFor(() => {
      expect(calls(fetchMock, 'POST', `/api/v1/extracts/${extractId}/refresh`)).toHaveLength(1)
    })
    expect(await axeViolations()).toEqual([])
  })

  it('hides the action once the server says the caller may not refresh extracts', async () => {
    const user = userEvent.setup()
    setup(definition, extract, 403)
    const dialog = await openPanel(user)
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await user.click(await within(dialog).findByRole('button', { name: 'Refresh extract' }))
    await waitFor(() => {
      expect(within(dialog).queryByRole('button', { name: 'Refresh extract' })).toBeNull()
    })
  })

  it('does not show it for live results', async () => {
    const user = userEvent.setup()
    setup(definition)
    const dialog = await openPanel(user)
    await user.click(within(dialog).getByRole('button', { name: 'Run' }))
    await within(dialog).findByText('1 row in 5 ms')
    expect(within(dialog).queryByRole('button', { name: 'Refresh extract' })).toBeNull()
  })
})
