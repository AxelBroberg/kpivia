// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d2'
const base = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Sales review',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}
const definition = {
  schemaVersion: 1,
  prompts: [{ id: 'p1', label: 'Region', type: 'text', optional: true, default: 'north' }],
  queries: [],
  reports: [
    { id: 'r1', name: 'Overview', layout: 'print', blocks: [] },
    { id: 'r2', name: 'Detail', layout: 'print', blocks: [] },
  ],
}

function setup(permissions: string[], exportResponse?: () => Response) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition }),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({ permissions: permissions.map((key) => ({ key, description: key })) }),
    [`POST /api/v1/documents/${id}/export`]: () =>
      exportResponse?.() ??
      new Response('%PDF-1.4', { status: 200, headers: { 'Content-Type': 'application/pdf' } }),
    [`PUT /api/v1/documents/${id}`]: () => jsonResponse({ ...base, definition, version: 2 }),
    'GET /api/v1/semantic/models': () => jsonResponse([]),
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

describe('Export PDF', () => {
  it('is hidden without the right to download', async () => {
    setup(['content.read'])
    await renderApp(`/documents/${id}?mode=read`)
    await screen.findByRole('tab', { name: 'Overview' })
    expect(screen.queryByRole('button', { name: 'Export PDF' })).toBeNull()
  })

  it('sends the active tab and the answers, and downloads the file', async () => {
    const spy = setup(['content.read', 'export.download'])
    const created = vi.fn(() => 'blob:pdf')
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: created, revokeObjectURL: vi.fn() }))
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const user = userEvent.setup()
    const { container } = await renderApp(`/documents/${id}?mode=read`)
    const button = await screen.findByRole('button', { name: 'Export PDF' })
    expect(button.className).toContain('min-h-11')
    expect(await axeViolations(container)).toEqual([])
    await user.click(screen.getByRole('tab', { name: 'Detail' }))
    await user.click(button)
    await waitFor(() => {
      expect(click).toHaveBeenCalled()
    })
    const call = spy.mock.calls
      .map(([input]) => input)
      .find((r): r is Request => r instanceof Request && r.url.endsWith('/export'))
    if (!call) throw new Error('no export request')
    expect(await call.json()).toEqual({
      reportId: 'r2',
      format: 'pdf',
      prompts: [{ id: 'p1', values: ['north'] }],
    })
    expect(created).toHaveBeenCalled()
  })

  it('tells the person when the server refuses', async () => {
    setup(['content.read', 'export.download'], () =>
      problemResponse(422, 'Unprocessable', { detail: 'A query has too many rows.' }),
    )
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    await user.click(await screen.findByRole('button', { name: 'Export PDF' }))
    expect(await screen.findByText(/could not be created/)).toBeInTheDocument()
  })

  it('saves unsaved changes before printing, so the PDF shows them', async () => {
    const spy = setup(['content.read', 'content.create', 'export.download'])
    vi.stubGlobal(
      'URL',
      Object.assign(URL, { createObjectURL: vi.fn(() => 'blob:pdf'), revokeObjectURL: vi.fn() }),
    )
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined)
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    await user.click(await screen.findByRole('button', { name: 'Design' }))
    await user.click(await screen.findByRole('button', { name: 'Page setup' }))
    const setupDialog = await screen.findByRole('dialog', { name: /Page setup/ })
    await user.selectOptions(within(setupDialog).getByLabelText('Orientation'), 'landscape')
    await user.click(within(setupDialog).getByRole('button', { name: 'Apply' }))
    await user.click(screen.getByRole('button', { name: 'Export PDF' }))
    const dialog = await screen.findByRole('dialog', { name: 'Save before exporting?' })
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Save and export' }))
    const sent = () =>
      spy.mock.calls
        .map(([r]) => r)
        .filter((r): r is Request => r instanceof Request && r.method !== 'GET')
        .map((r) => r.method)
    await waitFor(() => {
      expect(sent()).toEqual(['PUT', 'POST'])
    })
  })
})

describe('Page setup', () => {
  it('edits the print object of the tab and marks the document changed', async () => {
    setup(['content.read', 'content.create', 'query.builder'])
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    await user.click(await screen.findByRole('button', { name: 'Design' }))
    await user.click(await screen.findByRole('button', { name: 'Page setup' }))
    const dialog = await screen.findByRole('dialog', { name: /Page setup/ })
    expect(await axeViolations(dialog)).toEqual([])
    await user.selectOptions(within(dialog).getByLabelText('Orientation'), 'landscape')
    await user.selectOptions(within(dialog).getByLabelText('Page size'), 'Letter')
    await user.click(within(dialog).getByRole('button', { name: 'Apply' }))
    expect(screen.queryByRole('dialog', { name: /Page setup/ })).toBeNull()
    expect(screen.getByRole('button', { name: 'Save' })).toBeEnabled()
  })
})
