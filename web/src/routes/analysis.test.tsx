// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, describe, expect, it } from 'vitest'

import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'
import { must } from '@/grid/util'

async function open() {
  const view = await renderApp('/analysis')
  await userEvent.click(await screen.findByRole('button', { name: 'Try the sample orders' }))
  await screen.findByRole('grid', { name: 'Data grid' })
  return view
}

// jsdom has no layout; give elements a size so the virtualised grid renders rows.
beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'clientHeight', {
    configurable: true,
    get: () => 460,
  })
  Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
    configurable: true,
    get: () => 900,
  })
})

describe('analysis grid', () => {
  it('renders the grid and has no axe violations', async () => {
    const { container } = await open()
    expect(screen.getByRole('heading', { level: 1, name: 'Analysis grid' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('adds a formula column with autocomplete and inline help', async () => {
    const user = userEvent.setup()
    await open()
    await user.type(screen.getByLabelText('New column'), 'Doubled')
    const formula = screen.getByRole('combobox', { name: /Formula/ })
    await user.type(formula, 'SU')
    expect(await screen.findByRole('option', { name: /^SUM(?!IFS)/ })).toBeInTheDocument()
    await user.keyboard('{Enter}')
    expect(formula).toHaveValue('SUM(')
    await user.type(formula, 'Revenue')
    // Inline help shows the signature of the function being typed.
    expect(screen.getByText(/Add up the values/)).toBeInTheDocument()
    await user.clear(formula)
    await user.type(formula, 'Revenue * 2')
    await user.click(screen.getByRole('button', { name: 'Add column' }))
    expect(await screen.findByRole('columnheader', { name: /Doubled/ })).toBeInTheDocument()
    expect(screen.getByText(/Add Doubled = Revenue \* 2/)).toBeInTheDocument()
  })

  it('explains formula mistakes', async () => {
    const user = userEvent.setup()
    await open()
    await user.type(screen.getByRole('combobox', { name: /Formula/ }), 'SUMM([Revenue])')
    expect(await screen.findByText(/Did you mean SUM/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add column' })).toBeDisabled()
  })

  it('groups and sums, keeping only groups above a threshold, then undoes', async () => {
    const user = userEvent.setup()
    await open()
    await user.click(screen.getByRole('button', { name: 'Group and sum' }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('checkbox', { name: 'Region' }))
    await user.selectOptions(within(dialog).getByLabelText('Calculate 1'), 'sum')
    await user.selectOptions(within(dialog).getByLabelText('Column 1'), 'Revenue')
    await user.selectOptions(within(dialog).getByLabelText('Keep only groups where'), '>')
    await user.type(within(dialog).getByLabelText('Threshold'), '1000000000')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    await waitFor(() => {
      expect(screen.getByText(/Sum Revenue by Region/)).toBeInTheDocument()
    })
    expect(screen.getByText(/Keep rows where \[Sum Revenue\] > 1000000000/)).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByText('No rows to show.')).toBeInTheDocument()
    })
    await user.click(screen.getByRole('button', { name: 'Undo' }))
    await waitFor(() => {
      expect(screen.getAllByRole('gridcell').length).toBeGreaterThan(0)
    })
  })

  it('buckets into threshold groups and totals each group in one dialog', async () => {
    const user = userEvent.setup()
    await open()
    await user.click(screen.getByRole('button', { name: 'Column menu for Revenue' }))
    await user.click(await screen.findByRole('menuitem', { name: /Bucket into ranges/ }))
    const dialog = await screen.findByRole('dialog')
    const edges = within(dialog).getByLabelText('Thresholds')
    await user.clear(edges)
    await user.type(edges, '100, 500')
    await user.selectOptions(within(dialog).getByLabelText('Then total each group'), 'sum')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    expect(await screen.findByRole('columnheader', { name: /Revenue group/ })).toBeInTheDocument()
    const cells = screen.getAllByRole('gridcell').map((c) => c.textContent)
    expect(cells).toContain('under 100')
    expect(cells).toContain('500 and over')
  })

  it('keeps the top groups and lumps the rest into Other', async () => {
    const user = userEvent.setup()
    await open()
    await user.click(screen.getByRole('button', { name: 'Column menu for Revenue' }))
    await user.click(await screen.findByRole('menuitem', { name: /Top or bottom N/ }))
    const dialog = await screen.findByRole('dialog')
    await user.clear(within(dialog).getByLabelText('How many'))
    await user.type(within(dialog).getByLabelText('How many'), '2')
    await user.click(within(dialog).getByRole('checkbox', { name: /Group the rest/ }))
    await user.selectOptions(within(dialog).getByLabelText('Group by'), 'Region')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    expect(
      await screen.findByRole('columnheader', { name: /Region \(top 2\)/ }),
    ).toBeInTheDocument()
    const cells = screen.getAllByRole('gridcell').map((c) => c.textContent)
    expect(cells).toContain('Other')
    // two named regions plus Other
    expect(screen.getAllByRole('row').length).toBeLessThanOrEqual(5)
  })

  it('creates custom IF-style tiers with an Everything-else label', async () => {
    const user = userEvent.setup()
    await open()
    await user.click(screen.getByRole('button', { name: 'Column menu for Revenue' }))
    await user.click(await screen.findByRole('menuitem', { name: /Bucket into ranges/ }))
    const dialog = await screen.findByRole('dialog')
    await user.selectOptions(within(dialog).getByLabelText('How to split'), 'conditions')
    const when = within(dialog).getByLabelText('When, tier 1')
    await user.clear(when)
    await user.click(when)
    await user.paste('[Revenue] >= 500')
    await user.type(within(dialog).getByLabelText('Label, tier 1'), 'Big')
    await user.type(within(dialog).getByLabelText('Everything else is called'), 'Small')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    expect(await screen.findByRole('columnheader', { name: /Revenue group/ })).toBeInTheDocument()
    const cells = screen.getAllByRole('gridcell').map((c) => c.textContent)
    expect(cells).toContain('Big')
    expect(cells).toContain('Small')
  })

  it('adds a running total ordered by date from the column menu', async () => {
    const user = userEvent.setup()
    await open()
    await user.click(screen.getByRole('button', { name: 'Column menu for Revenue' }))
    const sub = await screen.findByRole('menuitem', { name: 'Quick calculation' })
    sub.focus()
    await user.keyboard('{ArrowRight}')
    await user.click(await screen.findByRole('menuitem', { name: 'Running total' }))
    const dialog = await screen.findByRole('dialog')
    // Rows are ordered by the first date column unless the user picks another.
    expect(within(dialog).getByLabelText('Order rows by')).toHaveValue('Date')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    expect(
      await screen.findByRole('columnheader', { name: /Running total Revenue/ }),
    ).toBeInTheDocument()
    expect(screen.getByText(/RUNNING_SUM\(\[Revenue\] ORDER BY \[Date\]\)/)).toBeInTheDocument()
  })

  it('adds a year-to-date total from the column menu', async () => {
    const user = userEvent.setup()
    await open()
    await user.click(screen.getByRole('button', { name: 'Column menu for Revenue' }))
    const sub = await screen.findByRole('menuitem', { name: 'Quick calculation' })
    sub.focus()
    await user.keyboard('{ArrowRight}')
    await user.click(await screen.findByRole('menuitem', { name: 'Year to date' }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    expect(
      await screen.findByRole('columnheader', { name: /Year to date Revenue/ }),
    ).toBeInTheDocument()
    expect(screen.getByText(/BY YEAR\(\[Date\]\)/)).toBeInTheDocument()
  })

  it('moves through cells with the keyboard', async () => {
    const user = userEvent.setup()
    await open()
    const first = must(document.querySelector<HTMLElement>('[data-cell="0:0"]'))
    first.focus()
    await user.keyboard('{ArrowDown}{ArrowRight}')
    await waitFor(() => {
      expect(document.activeElement).toHaveAttribute('data-cell', '1:1')
    })
  })
})

describe('analysis grid on the server engine', () => {
  it('runs the picked fields through /grid/query and shows server formula checks', async () => {
    const user = userEvent.setup()
    const result = {
      columns: [
        { name: 'region', type: 'string' },
        { name: 'revenue', type: 'integer' },
      ],
      data: [
        ['north', 'south'],
        [10, 20],
      ],
      rowCount: 2,
      truncated: false,
    }
    const spy = mockApi({
      'GET /api/v1/semantic/models': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-000000000001',
            version: 1,
            createdAt: '2026-01-01T00:00:00Z',
            updatedAt: '2026-01-01T00:00:00Z',
            model: {
              name: 'orders',
              label: 'Orders',
              dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
              measures: [
                { name: 'revenue', label: 'Revenue', type: 'decimal', aggregation: 'sum' },
              ],
            },
          },
        ]),
      'GET /api/v1/grid/functions': () =>
        jsonResponse({
          version: '1',
          functions: [
            {
              name: 'ZEBRA',
              category: 'math',
              kind: 'row',
              summary: 'Stripes things.',
              signature: 'ZEBRA(x)',
              args: [{ name: 'x', type: 'number' }],
              examples: [{ formula: 'ZEBRA(revenue)' }],
            },
          ],
        }),
      'POST /api/v1/grid/query': () =>
        jsonResponse({
          result,
          columns: [
            { name: 'region', type: 'string', origin: 'base' },
            { name: 'revenue', type: 'integer', origin: 'base' },
          ],
          steps: [],
          totalRows: 2,
        }),
      'POST /api/v1/grid/formulas/check': () =>
        jsonResponse({ valid: true, diagnostics: [], explanation: 'Revenue times two.' }),
    })
    await renderApp('/analysis')
    await user.click(await screen.findByRole('checkbox', { name: /Region/ }))
    await user.click(screen.getByRole('checkbox', { name: /Revenue/ }))
    await user.click(screen.getByRole('button', { name: 'Open in the grid' }))
    expect(await screen.findByRole('grid', { name: 'Data grid' })).toBeInTheDocument()
    expect(screen.getAllByRole('gridcell').map((c) => c.textContent)).toContain('north')
    const body: unknown = await spy.mock.calls
      .map(([input, init]) => (input instanceof Request ? input : new Request(String(input), init)))
      .find((r) => r.url.endsWith('/grid/query'))
      ?.clone()
      .json()
    expect(body).toMatchObject({ base: { measures: ['orders.revenue'] }, steps: [] })

    // Autocomplete uses the server's function library, and the check explains the formula.
    const formula = screen.getByRole('combobox', { name: /Formula/ })
    await user.type(formula, 'ZEB')
    expect(await screen.findByRole('option', { name: /^ZEBRA/ })).toBeInTheDocument()
    await user.type(formula, 'RA(revenue) * 2')
    expect(await screen.findByText('Revenue times two.')).toBeInTheDocument()
  })

  it('saves the steps as an analysis and opens a saved one', async () => {
    const user = userEvent.setup()
    const result = {
      columns: [{ name: 'region', type: 'string' }],
      data: [['north']],
      rowCount: 1,
      truncated: false,
    }
    const gridResult = {
      result,
      columns: [{ name: 'region', type: 'string', origin: 'base' }],
      steps: [],
      totalRows: 1,
    }
    const saved = {
      id: '01940000-0000-7000-8000-0000000000aa',
      kind: 'analysis',
      collectionId: null,
      name: 'Regions',
      description: '',
      version: 1,
      createdBy: 'u',
      updatedBy: 'u',
      createdAt: '2026-01-01T00:00:00Z',
      updatedAt: '2026-01-01T00:00:00Z',
      definition: {
        schemaVersion: 1,
        query: {
          base: { dimensions: [{ field: 'orders.region' }] },
          steps: [
            {
              id: 's_1',
              op: 'filter',
              filter: { expression: '[region] = "north"' },
            },
          ],
          offset: 0,
          totals: false,
          explain: false,
        },
      },
    }
    const spy = mockApi({
      'GET /api/v1/semantic/models': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-000000000001',
            version: 1,
            createdAt: '2026-01-01T00:00:00Z',
            updatedAt: '2026-01-01T00:00:00Z',
            model: {
              name: 'orders',
              dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
              measures: [],
            },
          },
        ]),
      'GET /api/v1/grid/functions': () => jsonResponse({ version: '1', functions: [] }),
      'POST /api/v1/grid/query': () => jsonResponse(gridResult),
      'POST /api/v1/analyses': () => jsonResponse(saved, 201),
      'GET /api/v1/content': () => jsonResponse({ items: [saved] }),
      [`GET /api/v1/analyses/${saved.id}`]: () => jsonResponse(saved),
    })
    await renderApp('/analysis')
    await user.click(await screen.findByRole('checkbox', { name: /Region/ }))
    await user.click(screen.getByRole('button', { name: 'Open in the grid' }))
    await screen.findByRole('grid', { name: 'Data grid' })

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await user.type(await screen.findByLabelText('Name'), 'Regions')
    await user.click(within(screen.getByRole('dialog')).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(
        spy.mock.calls.some(([i]) =>
          String(i instanceof Request ? i.url : i).endsWith('/analyses'),
        ),
      ).toBe(true)
    })
    const post = spy.mock.calls
      .map(([input, init]) => (input instanceof Request ? input : new Request(String(input), init)))
      .find((r) => r.method === 'POST' && r.url.endsWith('/api/v1/analyses'))
    const body: unknown = await post?.clone().json()
    expect(body).toMatchObject({
      name: 'Regions',
      definition: {
        schemaVersion: 1,
        query: { base: { dimensions: [{ field: 'orders.region' }] } },
      },
    })

    // Opening a saved analysis restores its steps.
    await user.click(screen.getByRole('button', { name: 'Open' }))
    await user.click(await screen.findByRole('button', { name: 'Regions' }))
    expect(await screen.findByText(/Keep rows where \[region\] = "north"/)).toBeInTheDocument()
  })
  it('pivots on the server as a step', async () => {
    const user = userEvent.setup()
    const result = {
      columns: [
        { name: 'region', type: 'string' },
        { name: 'revenue', type: 'integer' },
      ],
      data: [
        ['north', 'south'],
        [10, 20],
      ],
      rowCount: 2,
      truncated: false,
    }
    const gridResult = {
      result,
      columns: [
        { name: 'region', type: 'string', origin: 'base' },
        { name: 'revenue', type: 'integer', origin: 'base' },
      ],
      steps: [],
      totalRows: 2,
      pivot: {
        rowColumns: ['region'],
        cells: [{ column: 'revenue', value: 'Sum revenue', key: [2024] }],
        truncatedColumns: 3,
      },
    }
    const spy = mockApi({
      'GET /api/v1/semantic/models': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-000000000001',
            version: 1,
            createdAt: '2026-01-01T00:00:00Z',
            updatedAt: '2026-01-01T00:00:00Z',
            model: {
              name: 'orders',
              label: 'Orders',
              dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
              measures: [
                { name: 'revenue', label: 'Revenue', type: 'decimal', aggregation: 'sum' },
              ],
            },
          },
        ]),
      'GET /api/v1/grid/functions': () => jsonResponse({ version: '1', functions: [] }),
      'POST /api/v1/grid/query': () => jsonResponse(gridResult),
    })
    await renderApp('/analysis')
    await user.click(await screen.findByRole('checkbox', { name: /Region/ }))
    await user.click(screen.getByRole('checkbox', { name: /Revenue/ }))
    await user.click(screen.getByRole('button', { name: 'Open in the grid' }))
    await screen.findByRole('grid', { name: 'Data grid' })
    await user.click(screen.getByRole('button', { name: 'Pivot' }))
    const dialog = await screen.findByRole('dialog')
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    const queryBodies = async () =>
      Promise.all(
        spy.mock.calls
          .map(([input, init]) =>
            input instanceof Request ? input : new Request(String(input), init),
          )
          .filter((r) => r.url.endsWith('/grid/query'))
          .map((r) => r.clone().json() as Promise<{ steps: { op: string }[] }>),
      )
    await waitFor(async () => {
      expect((await queryBodies()).at(-1)?.steps[0]?.op).toBe('pivot')
    })
    const bodies = await queryBodies()
    expect(await screen.findByText('2024')).toBeInTheDocument()
    expect(screen.getByText('Sum revenue')).toBeInTheDocument()
    expect(screen.getByText(/3 more pivot columns/)).toBeInTheDocument()
    const last = must(bodies.at(-1))
    expect(last.steps[0]).toMatchObject({
      op: 'pivot',
      pivot: { rows: ['region'], values: [{ expression: 'SUM([revenue])', showAs: 'normal' }] },
    })
  })
  it('pages through large results and shows the compiled SQL', async () => {
    const user = userEvent.setup()
    const spy = mockApi({
      'GET /api/v1/semantic/models': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-000000000001',
            version: 1,
            createdAt: '2026-01-01T00:00:00Z',
            updatedAt: '2026-01-01T00:00:00Z',
            model: {
              name: 'orders',
              label: 'Orders',
              dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
              measures: [],
            },
          },
        ]),
      'GET /api/v1/grid/functions': () => jsonResponse({ version: '1', functions: [] }),
      'POST /api/v1/grid/query': () =>
        jsonResponse({
          result: {
            columns: [{ name: 'region', type: 'string' }],
            data: [['north', 'south']],
            rowCount: 2,
            truncated: false,
          },
          columns: [{ name: 'region', type: 'string', origin: 'base' }],
          steps: [],
          totalRows: 2500,
          plan: { execution: 'database', sql: 'SELECT region FROM orders' },
        }),
    })
    await renderApp('/analysis')
    await user.click(await screen.findByRole('checkbox', { name: /Region/ }))
    await user.click(screen.getByRole('button', { name: 'Open in the grid' }))
    expect(await screen.findByText('Rows 1–2 of 2500')).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Next page' }))
    expect(await screen.findByText(/Rows 1001/)).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Show SQL' }))
    expect(await screen.findByText('SELECT region FROM orders')).toBeInTheDocument()
    const bodies = await Promise.all(
      spy.mock.calls
        .map(([input, init]) =>
          input instanceof Request ? input : new Request(String(input), init),
        )
        .filter((r) => r.url.endsWith('/grid/query'))
        .map(
          (r) => r.clone().json() as Promise<{ offset: number; limit: number; explain: boolean }>,
        ),
    )
    expect(bodies).toContainEqual(expect.objectContaining({ offset: 1000, limit: 1000 }))
    expect(must(bodies.at(-1)).explain).toBe(true)
  })

  it('builds a multi-level pivot by dragging fields', async () => {
    const user = userEvent.setup()
    const result = {
      columns: [
        { name: 'region', type: 'string' },
        { name: 'revenue', type: 'integer' },
      ],
      data: [
        ['north', 'south'],
        [10, 20],
      ],
      rowCount: 2,
      truncated: false,
    }
    const gridResult = {
      result,
      columns: [
        { name: 'region', type: 'string', origin: 'base' },
        { name: 'revenue', type: 'integer', origin: 'base' },
      ],
      steps: [],
      totalRows: 2,
      pivot: {
        rowColumns: ['region'],
        cells: [{ column: 'revenue', value: 'Sum revenue', key: [2024] }],
        truncatedColumns: 3,
      },
    }
    const spy = mockApi({
      'GET /api/v1/semantic/models': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-000000000001',
            version: 1,
            createdAt: '2026-01-01T00:00:00Z',
            updatedAt: '2026-01-01T00:00:00Z',
            model: {
              name: 'orders',
              label: 'Orders',
              dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
              measures: [
                { name: 'revenue', label: 'Revenue', type: 'decimal', aggregation: 'sum' },
              ],
            },
          },
        ]),
      'GET /api/v1/grid/functions': () => jsonResponse({ version: '1', functions: [] }),
      'POST /api/v1/grid/query': () => jsonResponse(gridResult),
    })
    await renderApp('/analysis')
    await user.click(await screen.findByRole('checkbox', { name: /Region/ }))
    await user.click(screen.getByRole('checkbox', { name: /Revenue/ }))
    await user.click(screen.getByRole('button', { name: 'Open in the grid' }))
    await screen.findByRole('grid', { name: 'Data grid' })
    await user.click(screen.getByRole('button', { name: 'Pivot' }))
    const dialog = await screen.findByRole('dialog')
    const rowsZone = within(dialog).getByRole('group', { name: 'Rows' })
    const chip = within(dialog).getByText('revenue', { selector: '[data-field]' })
    fireEvent.drop(rowsZone, { dataTransfer: { getData: () => 'revenue' } })
    expect(chip).toBeDefined()
    await user.selectOptions(within(dialog).getByLabelText('Add to Columns'), 'region')
    await user.click(within(dialog).getByRole('button', { name: 'Add value' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    const queryBodies = async () =>
      Promise.all(
        spy.mock.calls
          .map(([input, init]) =>
            input instanceof Request ? input : new Request(String(input), init),
          )
          .filter((r) => r.url.endsWith('/grid/query'))
          .map(
            (r) =>
              r.clone().json() as Promise<{
                steps: {
                  op: string
                  pivot?: { rows: string[]; columns: string[]; values: unknown[] }
                }[]
              }>,
          ),
      )
    await waitFor(async () => {
      expect((await queryBodies()).at(-1)?.steps[0]?.op).toBe('pivot')
    })
    const pv = must((await queryBodies()).at(-1)?.steps[0]?.pivot)
    expect(pv.rows).toEqual(['revenue'])
    expect(pv.columns).toEqual(['region'])
    expect(pv.values).toHaveLength(2)
  })

  it('places pivot fields with a tap, no dragging', async () => {
    const user = userEvent.setup()
    const result = {
      columns: [
        { name: 'region', type: 'string' },
        { name: 'revenue', type: 'integer' },
      ],
      data: [
        ['north', 'south'],
        [10, 20],
      ],
      rowCount: 2,
      truncated: false,
    }
    const gridResult = {
      result,
      columns: [
        { name: 'region', type: 'string', origin: 'base' },
        { name: 'revenue', type: 'integer', origin: 'base' },
      ],
      steps: [],
      totalRows: 2,
      pivot: {
        rowColumns: ['region'],
        cells: [{ column: 'revenue', value: 'Sum revenue', key: [2024] }],
        truncatedColumns: 3,
      },
    }
    const spy = mockApi({
      'GET /api/v1/semantic/models': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-000000000001',
            version: 1,
            createdAt: '2026-01-01T00:00:00Z',
            updatedAt: '2026-01-01T00:00:00Z',
            model: {
              name: 'orders',
              label: 'Orders',
              dimensions: [{ name: 'region', label: 'Region', type: 'string' }],
              measures: [
                { name: 'revenue', label: 'Revenue', type: 'decimal', aggregation: 'sum' },
              ],
            },
          },
        ]),
      'GET /api/v1/grid/functions': () => jsonResponse({ version: '1', functions: [] }),
      'POST /api/v1/grid/query': () => jsonResponse(gridResult),
    })
    await renderApp('/analysis')
    await user.click(await screen.findByRole('checkbox', { name: /Region/ }))
    await user.click(screen.getByRole('checkbox', { name: /Revenue/ }))
    await user.click(screen.getByRole('button', { name: 'Open in the grid' }))
    await screen.findByRole('grid', { name: 'Data grid' })
    await user.click(screen.getByRole('button', { name: 'Pivot' }))
    const dialog = await screen.findByRole('dialog')
    const rowsZone = within(dialog).getByRole('group', { name: 'Rows' })
    expect(rowsZone).toBeDefined()
    await user.click(
      within(dialog).getByRole('button', { name: 'Move revenue to rows or columns' }),
    )
    await user.click(await screen.findByRole('menuitem', { name: 'Add to Rows' }))
    expect(
      within(within(dialog).getByRole('group', { name: 'Rows' })).getByText('revenue', {
        selector: '[data-field]',
      }),
    ).toBeDefined()
    await user.selectOptions(within(dialog).getByLabelText('Add to Columns'), 'region')
    await user.click(within(dialog).getByRole('button', { name: 'Add value' }))
    await user.click(within(dialog).getByRole('button', { name: 'Add step' }))
    const queryBodies = async () =>
      Promise.all(
        spy.mock.calls
          .map(([input, init]) =>
            input instanceof Request ? input : new Request(String(input), init),
          )
          .filter((r) => r.url.endsWith('/grid/query'))
          .map(
            (r) =>
              r.clone().json() as Promise<{
                steps: {
                  op: string
                  pivot?: { rows: string[]; columns: string[]; values: unknown[] }
                }[]
              }>,
          ),
      )
    await waitFor(async () => {
      expect((await queryBodies()).at(-1)?.steps[0]?.op).toBe('pivot')
    })
    const pv = must((await queryBodies()).at(-1)?.steps[0]?.pivot)
    expect(pv.rows).toEqual(['revenue'])
    expect(pv.columns).toEqual(['region'])
    expect(pv.values).toHaveLength(2)
  })
})
