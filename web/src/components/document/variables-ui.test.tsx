// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { toast } from 'sonner'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000f1'

const models = [
  {
    id: '01940000-0000-7000-8000-000000000041',
    version: 1,
    createdAt: '2026-01-01T00:00:00Z',
    updatedAt: '2026-01-01T00:00:00Z',
    model: {
      name: 'orders',
      label: 'Orders',
      data_source: 'dw',
      dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
      measures: [{ name: 'revenue', label: 'Revenue', agg: 'sum' }],
    },
  },
]

const sales = {
  queryId: 'q1',
  columns: [
    { name: 'region', type: 'string', label: 'Region', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'integer', label: 'Revenue', semantic: { role: 'measure' } },
    { name: 'units', type: 'integer', label: 'Units', semantic: { role: 'measure' } },
  ],
  data: [
    ['North', 'South', 'East'],
    [100, 60, 30],
    [4, 3, 5],
  ],
  rowCount: 3,
  truncated: false,
}

const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Sales',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}

const table = (assignment: unknown, type = 'table', kind = 'vertical') => ({
  id: 'b1',
  type,
  kind,
  queryId: 'q1',
  x: 16,
  y: 16,
  w: 420,
  h: 220,
  z: 0,
  assignment,
})

const definition = (blocks: unknown[], variables?: unknown[]) => ({
  schemaVersion: 1,
  queries: [
    {
      id: 'q1',
      name: 'Sales',
      query: {
        kind: 'semantic',
        measures: ['orders.revenue'],
        dimensions: [{ field: 'orders.region' }],
      },
    },
  ],
  ...(variables ? { variables } : {}),
  reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks }],
})

const price = { id: 'v1', name: 'Price', formula: '[Revenue] / [Units]' }
const total = { id: 'v2', name: 'Total', formula: 'SUM([Revenue])' }

function setup(def: unknown) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition: def }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
          key,
          description: key,
        })),
      }),
    [`POST /api/v1/documents/${id}/queries/q1/run`]: () => jsonResponse(sales),
    'GET /api/v1/semantic/models': () => jsonResponse(models),
  })
}

function must<T>(v: T | null | undefined): T {
  if (v === null || v === undefined) throw new Error('expected a value')
  return v
}

const column = (el: HTMLElement, index: number) =>
  [...el.querySelectorAll('tbody tr')].map(
    (r) => within(r as HTMLElement).getAllByRole('cell')[index]?.textContent ?? '',
  )

/** Types text that has brackets (which user-event reads as key names) by pasting it. */
async function enter(user: ReturnType<typeof userEvent.setup>, el: HTMLElement, text: string) {
  await user.click(el)
  await user.clear(el)
  await user.paste(text)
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
  toast.dismiss()
  vi.restoreAllMocks()
})

describe('variables in the document editor', () => {
  it('shows a calculated column worked out from the rows, and an aggregate in the footer', async () => {
    setup(definition([table({ fields: ['region', 'v:v1', 'v:v2'] })], [price, total]))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByRole('columnheader', { name: 'Price' })
    await waitFor(() => {
      expect(column(el, 1)).toEqual(['25', '20', '6'])
    })
    // The aggregate is also the footer of the table.
    const footer = within(el).getAllByRole('row').at(-1)
    expect(footer).toHaveTextContent('190')
  })

  it('shows an inline error for a broken formula and keeps the block', async () => {
    setup(
      definition(
        [table({ fields: ['region', 'v:v1'] })],
        [{ id: 'v1', name: 'Price', formula: '[Revenue] / [Nope]' }],
      ),
    )
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    const alert = await within(el).findByRole('alert')
    expect(alert).toHaveTextContent(/Price/)
    expect(alert).toHaveTextContent(/Nope/)
    expect(within(el).getByRole('columnheader', { name: 'Region' })).toBeVisible()
  })

  it('lists variables in the data panel and adds one to the selected block by tap', async () => {
    const user = userEvent.setup()
    setup(definition([table({ fields: ['region', 'revenue'] })], [price]))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    const panel = await screen.findByTestId('document-variables')
    const add = within(panel).getByRole('button', {
      name: 'Add variable Price to the selected block',
    })
    expect(add.className).toMatch(/min-h-11/)
    await user.click(el)
    await user.click(add)
    await within(el).findByRole('columnheader', { name: 'Price' })
    await waitFor(() => {
      expect(column(el, 2)).toEqual(['25', '20', '6'])
    })
    expect(await axeViolations(panel)).toEqual([])
  })

  it('creates, renames, edits and deletes a variable in a dialog', async () => {
    const user = userEvent.setup()
    setup(definition([table({ fields: ['region', 'revenue'] })]))
    await renderApp(`/documents/${id}`)
    await screen.findByTestId('block-b1')
    await user.click(await screen.findByRole('button', { name: 'Variables…' }))
    const dialog = await screen.findByRole('dialog', { name: 'Variables' })
    const save = within(dialog).getByRole('button', { name: 'Create variable' })
    expect(save).toBeDisabled()
    await user.type(within(dialog).getByLabelText('Name'), 'Price')
    // An invalid formula shows its error and cannot be saved.
    const formula = within(dialog).getByLabelText(/Formula/)
    await enter(user, formula, '[Revenue] +')
    expect(await within(dialog).findByRole('alert')).toBeVisible()
    expect(save).toBeDisabled()
    await enter(user, formula, '[Revenue] / [Units]')
    await waitFor(() => {
      expect(save).toBeEnabled()
    })
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(save)
    const list = within(dialog).getByRole('navigation', { name: 'Variables' })
    expect(within(list).getByRole('button', { name: 'Price' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )

    // Rename and edit.
    const name = within(dialog).getByLabelText('Name')
    await user.clear(name)
    await user.type(name, 'Unit price')
    await user.click(within(dialog).getByRole('button', { name: 'Save variable' }))
    expect(within(list).getByRole('button', { name: 'Unit price' })).toBeVisible()

    // A name another variable has is refused.
    await user.click(within(dialog).getByRole('button', { name: 'New variable' }))
    await user.type(within(dialog).getByLabelText('Name'), 'unit price')
    expect(await within(dialog).findByText('Another variable has this name.')).toBeVisible()

    // Delete.
    await user.click(within(list).getByRole('button', { name: 'Unit price' }))
    await user.click(within(dialog).getByRole('button', { name: 'Delete variable' }))
    expect(within(list).queryByRole('button', { name: 'Unit price' })).toBeNull()
    await user.click(within(dialog).getByRole('button', { name: 'Done' }))
    const panel = screen.getByTestId('document-variables')
    expect(within(panel).getByText('No variables yet.')).toBeVisible()
  })

  it('edits a calculated column in the formula bar, with an inline error for a bad formula', async () => {
    const user = userEvent.setup()
    setup(definition([table({ fields: ['region', 'v:v1'] })], [price]))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await waitFor(() => {
      expect(column(el, 1)).toEqual(['25', '20', '6'])
    })
    await user.click(el)
    const target = await screen.findByLabelText('Calculated column')
    await user.selectOptions(target, 'v1')
    const fx = screen.getByRole('textbox', { name: 'Formula' })
    expect(fx).toHaveValue('[Revenue] / [Units]')
    await enter(user, fx, '[Revenue] *')
    expect(await screen.findByRole('alert')).toBeVisible()
    // The invalid formula is not stored: the block still shows the old values.
    expect(column(el, 1)).toEqual(['25', '20', '6'])
    await enter(user, fx, '[Revenue] * 2')
    await waitFor(() => {
      expect(column(el, 1)).toEqual(['200', '120', '60'])
    })
    expect(screen.queryByRole('alert')).toBeNull()
  })

  it('adds a new calculated column from the formula bar', async () => {
    const user = userEvent.setup()
    setup(definition([table({ fields: ['region', 'revenue'] })]))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await within(el).findByRole('columnheader', { name: 'Region' })
    await user.click(el)
    const fx = await screen.findByRole('textbox', { name: 'Formula' })
    await enter(user, fx, '[Revenue] - [Units]')
    await user.click(screen.getByRole('button', { name: 'Add column' }))
    await within(el).findByRole('columnheader', { name: 'Calculation 1' })
    await waitFor(() => {
      expect(column(el, 2)).toEqual(['96', '57', '25'])
    })
    const panel = screen.getByTestId('document-variables')
    expect(
      within(panel).getByRole('button', {
        name: 'Add variable Calculation 1 to the selected block',
      }),
    ).toBeVisible()
  })

  it('shows a number cell with an aggregate variable once, not summed over the rows', async () => {
    setup(definition([table({ values: ['v:v2'] }, 'cell', 'number')], [total]))
    await renderApp(`/documents/${id}`)
    const value = await screen.findByTestId('number-value')
    await waitFor(() => {
      expect(value).toHaveTextContent('190')
    })
  })

  it('has no accessibility violations in Swedish', async () => {
    await changeLanguage('sv')
    setup(definition([table({ fields: ['region', 'v:v1'] })], [price]))
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    await userEvent.setup().click(el)
    const panel = await screen.findByTestId('document-variables')
    expect(within(panel).getByRole('button', { name: /Price/ })).toBeVisible()
    expect(await axeViolations(panel)).toEqual([])
    expect(
      await axeViolations(must(screen.getByRole('textbox', { name: 'Formel' }).parentElement)),
    ).toEqual([])
  })
})
