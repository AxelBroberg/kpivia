import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeAll, describe, expect, it } from 'vitest'

import { axeViolations } from '@/test/axe'
import { renderApp } from '@/test/render'
import { must } from '@/grid/util'

async function open() {
  const view = await renderApp('/analysis')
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
