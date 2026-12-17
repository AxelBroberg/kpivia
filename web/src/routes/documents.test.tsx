// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const item = {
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
const document = {
  ...item,
  definition: {
    schemaVersion: 1,
    queries: [],
    reports: [
      {
        id: 'r1',
        name: 'Overview',
        layout: 'canvas',
        blocks: [
          { id: 'b1', type: 'cell', kind: 'formula', x: 16, y: 16, w: 160, h: 64, formula: '=1+1' },
        ],
      },
    ],
  },
}

function route(url: string, init?: RequestInit) {
  const path = new URL(url).pathname
  if (path === '/api/v1/collections') return jsonResponse({ items: [] })
  if (path === '/api/v1/permissions/mine') {
    return jsonResponse({
      permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
        key,
        description: key,
      })),
    })
  }
  if (path === '/api/v1/content') return jsonResponse({ items: [item] })
  if (path === `/api/v1/documents/${id}`) {
    if (init?.method === 'PUT') return jsonResponse({ ...document, version: 3 })
    return jsonResponse(document)
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  globalThis.history.replaceState(null, '', '/')
  // The side panels sit beside the page from 1280 px.
  vi.stubGlobal('matchMedia', (query: string) => ({
    matches: query.includes('1280px'),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }))
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) =>
    Promise.resolve(route(input instanceof Request ? input.url : String(input), init)),
  )
})

describe('documents', () => {
  it('lists documents and has no axe violations', async () => {
    await renderApp('/documents')
    await screen.findByRole('heading', { level: 1, name: 'Documents' })
    expect(await screen.findByRole('link', { name: 'Q4 sales review' })).toHaveAttribute(
      'href',
      `/documents/${id}`,
    )
    expect(screen.getByRole('link', { name: 'Documents' })).toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
  })

  it('opens the editor with ribbon, panels and tabs, and no axe violations', async () => {
    await renderApp(`/documents/${id}`)
    const toolbar = await screen.findByRole('toolbar', { name: 'Ribbon' })
    for (const name of [
      'Vertical',
      'Cross table',
      'Column',
      'Waterfall',
      'Pie',
      'Section',
      'Front',
    ]) {
      expect(within(toolbar).getByRole('button', { name })).toBeInTheDocument()
    }
    expect(screen.getByRole('textbox', { name: 'Formula' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Filter the page' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Overview', selected: true })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Dimensions' })).toBeInTheDocument()
    expect(screen.getAllByText('No data yet').length).toBeGreaterThan(0)
    expect(screen.getByTestId('format-slot')).toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
  })

  it('adds a block from the ribbon to the structure tree, and undoes it', async () => {
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    const toolbar = await screen.findByRole('toolbar', { name: 'Ribbon' })
    const tree = screen.getByRole('list', { name: 'Document structure' })
    expect(within(tree).getAllByRole('button')).toHaveLength(3) // report + the formula cell + its delete

    await user.click(within(toolbar).getByRole('button', { name: 'Pie' }))
    expect(within(tree).getByRole('button', { name: 'Pie chart (b2)' })).toHaveAttribute(
      'aria-current',
      'true',
    )
    expect(screen.getByTestId('block-b2')).toBeInTheDocument()
    expect(screen.getByRole('combobox', { name: 'Turn into' })).toHaveValue('chart:pie')

    await user.click(screen.getByRole('button', { name: 'Undo' }))
    expect(within(tree).queryByRole('button', { name: 'Pie chart (b2)' })).toBeNull()
    expect(screen.queryByTestId('block-b2')).toBeNull()

    await user.click(screen.getByRole('button', { name: 'Redo' }))
    expect(screen.getByTestId('block-b2')).toBeInTheDocument()
  })

  it('selects from the tree, turns a block into another kind and edits a cell in the fx bar', async () => {
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    const tree = await screen.findByRole('list', { name: 'Document structure' })
    const fx = screen.getByRole('textbox', { name: 'Formula' })
    expect(fx).toBeDisabled()
    await user.click(within(tree).getByRole('button', { name: 'Formula cell (b1)' }))
    expect(fx).toHaveValue('=1+1')
    await user.clear(fx)
    await user.type(fx, '=2*3')
    expect(screen.getByTestId('block-b1')).toHaveTextContent('=2*3')

    await user.selectOptions(screen.getByRole('combobox', { name: 'Turn into' }), 'table:cross')
    expect(within(tree).getByRole('button', { name: 'Cross table (b1)' })).toBeInTheDocument()
    // A table takes calculated columns: the bar now writes those instead of cell text.
    expect(screen.getByRole('textbox', { name: 'Formula' })).toHaveAttribute(
      'placeholder',
      expect.stringContaining('Write a formula'),
    )
  })

  it('moves and resizes with the pointer and nudges with arrow keys', async () => {
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    const el = await screen.findByTestId('block-b1')
    el.setPointerCapture = vi.fn()
    fireEvent.pointerDown(el, { clientX: 100, clientY: 100, pointerId: 1 })
    fireEvent.pointerMove(el, { clientX: 140, clientY: 100, pointerId: 1 })
    fireEvent.pointerUp(el, { pointerId: 1 })
    expect(el.style.left).toBe('56px')
    expect(screen.getByTestId('resize-handle')).toBeInTheDocument()

    el.focus()
    await user.keyboard('{ArrowRight}{ArrowDown}')
    expect(el.style.left).toBe('64px')
    expect(el.style.top).toBe('24px')
    await user.keyboard('{Alt>}{ArrowRight}{/Alt}')
    expect(el.style.width).toBe('168px')

    // The whole drag is one undo step: drag, two nudges and the resize make four.
    for (let i = 0; i < 4; i++) await user.click(screen.getByRole('button', { name: 'Undo' }))
    expect(el.style.left).toBe('16px')
  })

  it('adds, renames and deletes report tabs', async () => {
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    await screen.findByRole('toolbar', { name: 'Ribbon' })
    expect(screen.getByRole('button', { name: 'Delete report' })).toBeDisabled()
    await user.click(screen.getByRole('button', { name: 'Add report' }))
    expect(screen.getByRole('tab', { name: 'Report 2', selected: true })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Rename report' }))
    const input = screen.getByRole('textbox', { name: 'Report name' })
    await user.clear(input)
    await user.type(input, 'Detail{Enter}')
    expect(screen.getByRole('tab', { name: 'Detail' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Delete report' }))
    expect(screen.queryByRole('tab', { name: 'Detail' })).toBeNull()
    expect(screen.getByRole('tab', { name: 'Overview', selected: true })).toBeInTheDocument()
  })

  it('switches to reading mode and saves with the version it loaded', async () => {
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    const save = await screen.findByRole('button', { name: 'Save' })
    expect(save).toBeDisabled()
    const toolbar = screen.getByRole('toolbar', { name: 'Ribbon' })
    await user.click(within(toolbar).getByRole('button', { name: 'Pie' }))
    expect(save).toBeEnabled()
    await user.click(save)
    await waitFor(() => {
      const put = vi
        .mocked(globalThis.fetch)
        .mock.calls.find(([req]) => req instanceof Request && req.method === 'PUT')
      expect(put).toBeDefined()
    })
    const put = vi
      .mocked(globalThis.fetch)
      .mock.calls.map(([req]) => req)
      .find((req): req is Request => req instanceof Request && req.method === 'PUT')
    const body = (await put?.json()) as {
      version: number
      definition: { reports: { blocks: unknown[] }[] }
    }
    expect(body.version).toBe(2)
    expect(body.definition.reports[0]?.blocks).toHaveLength(2)

    await user.click(screen.getByRole('button', { name: 'Reading' }))
    expect(screen.queryByRole('toolbar', { name: 'Ribbon' })).toBeNull()
  })

  it('collapses and restores the side panels with toggle buttons', async () => {
    const user = userEvent.setup()
    await renderApp(`/documents/${id}`)
    await screen.findByRole('toolbar', { name: 'Ribbon' })
    expect(screen.getByRole('list', { name: 'Document structure' })).toBeInTheDocument()
    expect(screen.getByRole('tab', { name: 'Dimensions' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Hide properties' }))
    expect(screen.queryByRole('list', { name: 'Document structure' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Hide data objects' }))
    expect(screen.queryByRole('tab', { name: 'Dimensions' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Show properties' }))
    expect(screen.getByRole('list', { name: 'Document structure' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Show data objects' }))
    expect(screen.getByRole('tab', { name: 'Dimensions' })).toBeInTheDocument()
  })

  it('puts the panels in a bottom sheet below 1280 px', async () => {
    const user = userEvent.setup()
    vi.stubGlobal(
      'matchMedia',
      vi.fn().mockReturnValue({
        matches: false,
        addEventListener: vi.fn(),
        removeEventListener: vi.fn(),
      }),
    )
    await renderApp(`/documents/${id}`)
    await screen.findByRole('toolbar', { name: 'Ribbon' })
    expect(screen.queryByRole('list', { name: 'Document structure' })).toBeNull()
    await user.click(screen.getByRole('button', { name: 'Properties' }))
    const dialog = await screen.findByRole('dialog')
    expect(within(dialog).getByRole('list', { name: 'Document structure' })).toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
    vi.unstubAllGlobals()
  })
})
