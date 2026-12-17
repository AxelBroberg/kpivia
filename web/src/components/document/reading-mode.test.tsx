// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

import { answerSummary, modeFromSearch, searchWithMode } from './reading-mode'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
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
  prompts: [{ id: 'p1', label: 'Region', type: 'text', optional: true, default: 'north' }],
  queries: [
    {
      id: 'q1',
      name: 'Revenue',
      query: {
        kind: 'semantic',
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.region' }],
        filters: [{ field: 'orders.region', op: 'eq', prompt: 'p1' }],
      },
    },
  ],
  reports: [
    {
      id: 'r1',
      name: 'Overview',
      layout: 'canvas',
      blocks: [
        {
          id: 'b1',
          type: 'table',
          kind: 'vertical',
          queryId: 'q1',
          x: 16,
          y: 16,
          w: 360,
          h: 220,
          assignment: { fields: ['orders.region'] },
        },
      ],
    },
    { id: 'r2', name: 'Detail', layout: 'canvas', blocks: [] },
  ],
}
const result = {
  queryId: 'q1',
  columns: [
    { name: 'orders.region', type: 'string' },
    { name: 'orders.revenue', type: 'decimal' },
  ],
  data: [['north'], ['10.00']],
  rowCount: 1,
  truncated: false,
  durationMs: 1,
}

function setup(permissions: string[]) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({ permissions: permissions.map((key) => ({ key, description: key })) }),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(result),
    'GET /api/v1/semantic/models': () => jsonResponse([]),
    'POST /api/v1/semantic/query': () => jsonResponse(result),
  })
}

beforeEach(async () => {
  globalThis.history.replaceState(null, '', '/')
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
})

describe('mode in the address', () => {
  it('reads and writes ?mode without losing other parameters', () => {
    expect(modeFromSearch('?mode=read')).toBe('reading')
    expect(modeFromSearch('?mode=design&x=1')).toBe('design')
    expect(modeFromSearch('?p.p1=a')).toBeUndefined()
    expect(searchWithMode('?p.p1=a', 'reading')).toBe('?p.p1=a&mode=read')
    expect(searchWithMode('?mode=read&p.p1=a', 'design')).toBe('?p.p1=a')
    expect(searchWithMode('?mode=read', 'design')).toBe('')
  })

  it('summarises an answer', () => {
    const p = { id: 'p1', label: 'R', type: 'text' as const }
    expect(answerSummary(p, {})).toBeUndefined()
    expect(answerSummary(p, { p1: ['a', 'b'] })).toBe('a, b')
    expect(answerSummary(p, { p1: ['a', 'b', 'c', 'd', 'e'] })).toBe('a, b, c +2')
    expect(answerSummary({ ...p, type: 'boolean' }, { p1: [true] })).toBe('true')
  })
})

describe('Reading mode', () => {
  it('is the only mode without edit rights: no Design, ribbon, panels or save', async () => {
    setup(['content.read'])
    const { container } = await renderApp(`/documents/${id}`)
    await screen.findByRole('tab', { name: 'Overview' })
    expect(screen.getByRole('tab', { name: 'Detail' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Refresh document' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Design' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Save' })).toBeNull()
    expect(screen.queryByRole('toolbar', { name: 'Ribbon' })).toBeNull()
    expect(screen.queryByRole('list', { name: 'Document structure' })).toBeNull()
    expect(screen.queryByRole('textbox', { name: 'Formula' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Add report' })).toBeNull()
    expect(await axeViolations(container)).toEqual([])
  })

  it('shows the page filters with their answers and opens them for change', async () => {
    setup(['content.read'])
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    const filters = await screen.findByRole('group', { name: 'Filters and prompts' })
    // The only prompt is optional with a default: Reading opens straight onto the data.
    expect(screen.queryByRole('dialog')).toBeNull()
    const button = filters.querySelector('button')
    expect(button?.textContent).toContain('Region')
    expect(button?.textContent).toContain('north')
    expect(button?.className).toContain('min-h-11')
    await user.click(button as HTMLElement)
    expect(await screen.findByRole('dialog', { name: 'Prompts' })).toBeInTheDocument()
  })

  it('opens from ?mode=read for an editor, who can switch to Design and back', async () => {
    setup(['content.read', 'content.create', 'query.builder'])
    const user = userEvent.setup()
    globalThis.history.replaceState(null, '', '/?mode=read')
    await renderApp(`/documents/${id}?mode=read`)
    const reading = await screen.findByRole('button', { name: 'Reading' })
    expect(reading).toHaveAttribute('aria-pressed', 'true')
    expect(reading.className).toContain('min-h-11')
    expect(screen.queryByRole('toolbar', { name: 'Ribbon' })).toBeNull()

    await user.click(screen.getByRole('button', { name: 'Design' }))
    expect(await screen.findByRole('toolbar', { name: 'Ribbon' })).toBeInTheDocument()
    expect(globalThis.location.search).toBe('')

    await user.click(screen.getByRole('button', { name: 'Reading' }))
    expect(screen.queryByRole('toolbar', { name: 'Ribbon' })).toBeNull()
    expect(globalThis.location.search).toBe('?mode=read')
  })

  it('opens in Design for an editor without ?mode', async () => {
    setup(['content.read', 'content.create', 'query.builder'])
    await renderApp(`/documents/${id}`)
    // Design asks the prompts first, as before; the page behind the dialog is still the editor.
    expect(await screen.findByRole('dialog', { name: 'Prompts' })).toBeInTheDocument()
    expect(screen.getByRole('toolbar', { name: 'Ribbon', hidden: true })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Design', hidden: true })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
  })
})
