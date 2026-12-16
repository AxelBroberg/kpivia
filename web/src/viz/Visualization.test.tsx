// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, describe, expect, it } from 'vitest'

import { SAMPLES } from './__fixtures__/samples'
import { fromRows } from './result'
import { Visualization } from './Visualization'

const sample = (id: string) => {
  const s = SAMPLES.find((x) => x.id === id)
  if (!s) throw new Error(id)
  return s
}

// jsdom has no layout; give elements a size so the virtualised table and
// ECharts have something to fill.
beforeAll(() => {
  Object.defineProperty(HTMLElement.prototype, 'clientHeight', {
    configurable: true,
    get: () => 400,
  })
  Object.defineProperty(HTMLElement.prototype, 'clientWidth', {
    configurable: true,
    get: () => 800,
  })
})

describe('Visualization', () => {
  it('renders a sortable table with formatted values and status labels', async () => {
    const s = sample('table')
    render(
      <Visualization
        result={s.result}
        type="table"
        settings={s.settings}
        locale="en-US"
        theme="light"
      />,
    )
    const table = await screen.findByRole('table')
    const amount = within(table).getByRole('columnheader', { name: /Amount/ })
    expect(amount).toHaveAttribute('aria-sort', 'none')
    await userEvent.click(within(amount).getByRole('button'))
    expect(amount).toHaveAttribute('aria-sort', 'ascending')
    expect(within(table).getAllByText(/^€/).length).toBeGreaterThan(0)
    expect(within(table).getAllByText(/critical:/).length).toBeGreaterThan(0)
  })

  it('styles table columns: hidden column, alignment and a totals row', async () => {
    const s = sample('table')
    const first = s.result.columns[0]?.name ?? ''
    const amount = s.result.columns.find((c) => c.name.toLowerCase().includes('amount'))?.name ?? ''
    render(
      <Visualization
        result={s.result}
        type="table"
        settings={{
          ...s.settings,
          columnStyle: { [first]: { hidden: true }, [amount]: { align: 'left', bold: true } },
          totalsRow: true,
        }}
        locale="en-US"
        theme="light"
      />,
    )
    const table = await screen.findByRole('table')
    expect(within(table).queryByRole('columnheader', { name: new RegExp(first) })).toBeNull()
    expect(within(table).getByRole('columnheader', { name: /Amount/ })).toHaveClass('text-left')
    expect(table.querySelector('tfoot')).not.toBeNull()
  })

  it('renders a KPI with its change and comparison', async () => {
    const s = sample('kpi-target')
    render(
      <Visualization
        result={s.result}
        type="kpi"
        settings={s.settings}
        locale="en-US"
        theme="light"
      />,
    )
    expect(await screen.findByText('3.4%')).toBeInTheDocument()
    expect(screen.getByText('Up 14%')).toBeInTheDocument()
    expect(screen.getByText(/vs target/)).toBeInTheDocument()
    expect(screen.getByText('good:')).toBeInTheDocument()
  })

  it('renders a pivot table with totals', async () => {
    const s = sample('pivot')
    render(
      <Visualization
        result={s.result}
        type="pivot"
        settings={s.settings}
        locale="en-US"
        theme="light"
      />,
    )
    const table = await screen.findByRole('table')
    expect(within(table).getAllByText('Total')).toHaveLength(2)
    expect(within(table).getByRole('rowheader', { name: 'North' })).toBeInTheDocument()
  })

  it('draws an ECharts chart and can switch to a table', async () => {
    const s = sample('bar')
    const { container } = render(
      <Visualization
        result={s.result}
        type="bar"
        settings={s.settings}
        locale="en-US"
        theme="light"
        renderer="svg"
      />,
    )
    await screen.findByRole('button', { name: 'Show as table' })
    await new Promise((r) => setTimeout(r, 50))
    await userEvent.click(screen.getByRole('button', { name: 'Show as table' }))
    expect(await screen.findByRole('table')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Show as chart' })).toHaveAttribute(
      'aria-pressed',
      'true',
    )
    expect(container.textContent).toContain('North')
  })

  it('picks a chart automatically when no type is given', async () => {
    const r = fromRows([{ name: 'n', type: 'integer', label: 'Orders' }], [[1234]])
    render(<Visualization result={r} locale="en-US" theme="light" />)
    expect(await screen.findByText('1,234')).toBeInTheDocument()
  })

  it('explains missing settings and empty results', async () => {
    const s = sample('bar')
    const { rerender } = render(
      <Visualization result={s.result} type="pie" settings={{}} locale="en-US" />,
    )
    expect(await screen.findByRole('alert')).toHaveTextContent('Choose a category column')
    rerender(<Visualization result={fromRows(s.result.columns, [])} type="bar" locale="sv-SE" />)
    expect(screen.getByText('Inga data att visa')).toBeInTheDocument()
  })
})
