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
    [`POST /api/v1/documents/${id}/export/preview`]: () =>
      jsonResponse({
        truncated: false,
        pages: [
          {
            number: 1,
            width: 210,
            height: 297,
            items: [{ kind: 'text', x: 15, y: 15, w: 50, h: 6, text: 'Laid out' }],
          },
        ],
      }),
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

function stubDownloads() {
  const names: string[] = []
  vi.stubGlobal(
    'URL',
    Object.assign(URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() }),
  )
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
    this: HTMLAnchorElement,
  ) {
    names.push(this.download)
  })
  return names
}

/** The requests that change or export, in order, and the body of the export. */
const sent = (spy: ReturnType<typeof setup>) =>
  spy.mock.calls
    .map(([r]) => r)
    .filter((r): r is Request => r instanceof Request && r.method !== 'GET')
    .filter((r) => !r.url.endsWith('/preview'))
const exported = async (spy: ReturnType<typeof setup>) =>
  (await sent(spy)
    .find((r) => r.url.endsWith('/export'))
    ?.clone()
    .json()) as Record<string, unknown>

async function openExport(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('button', { name: 'Export' }))
  return screen.findByRole('dialog', { name: 'Export Sales review' })
}

describe('Export', () => {
  it('is hidden without the right to download', async () => {
    setup(['content.read'])
    await renderApp(`/documents/${id}?mode=read`)
    await screen.findByRole('tab', { name: 'Overview' })
    expect(screen.queryByRole('button', { name: 'Export' })).toBeNull()
  })

  it('previews the open tab and downloads it as a PDF in one press', async () => {
    const spy = setup(['content.read', 'export.download'])
    const names = stubDownloads()
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    await user.click(await screen.findByRole('tab', { name: 'Detail' }))
    const dialog = await openExport(user)
    expect(await within(dialog).findByTestId('preview-page')).toHaveTextContent('Laid out')
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Download' }))
    await waitFor(() => {
      expect(names).toEqual(['Sales review - Detail.pdf'])
    })
    const body = await exported(spy)
    expect(body).toMatchObject({ reportId: 'r2', reportIds: ['r2'], format: 'pdf' })
    expect(body).toMatchObject({ prompts: [{ id: 'p1', values: ['north'] }] })
    expect(body).not.toHaveProperty('setup')
  })

  it('sends changed settings and more tabs', async () => {
    const spy = setup(['content.read', 'export.download'])
    const names = stubDownloads()
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    const dialog = await openExport(user)
    await user.click(within(dialog).getByRole('checkbox', { name: 'Detail' }))
    await user.selectOptions(within(dialog).getByLabelText('Orientation'), 'landscape')
    await user.click(within(dialog).getByRole('button', { name: 'Download' }))
    await waitFor(() => {
      expect(names).toEqual(['Sales review.pdf'])
    })
    expect(await exported(spy)).toMatchObject({
      reportIds: ['r1', 'r2'],
      setup: { page: { size: 'A4', orientation: 'landscape' } },
    })
  })

  it('exports the data as Excel', async () => {
    const spy = setup(['content.read', 'export.download'])
    const names = stubDownloads()
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    const dialog = await openExport(user)
    await user.click(within(dialog).getByRole('button', { name: 'Excel' }))
    // The mocked tab has no tables, so there is nothing to choose.
    expect(within(dialog).getByRole('button', { name: 'Download' })).toBeDisabled()
    expect(names).toEqual([])
    expect(sent(spy)).toEqual([])
  })

  it('tells the person when the server refuses', async () => {
    setup(['content.read', 'export.download'], () =>
      problemResponse(422, 'Unprocessable', { detail: 'A query has too many rows.' }),
    )
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    const dialog = await openExport(user)
    await user.click(within(dialog).getByRole('button', { name: 'Download' }))
    expect(await screen.findByText(/could not be created/)).toBeInTheDocument()
  })

  it('saves unsaved changes before exporting, so the file shows them', async () => {
    const spy = setup(['content.read', 'content.create', 'export.download'])
    stubDownloads()
    const user = userEvent.setup()
    await renderApp(`/documents/${id}?mode=read`)
    await user.click(await screen.findByRole('button', { name: 'Design' }))
    await user.click(await screen.findByRole('button', { name: 'Page setup' }))
    const setupDialog = await screen.findByRole('dialog', { name: /Page setup/ })
    await user.selectOptions(within(setupDialog).getByLabelText('Orientation'), 'landscape')
    await user.click(within(setupDialog).getByRole('button', { name: 'Apply' }))
    const dialog = await openExport(user)
    expect(within(dialog).getByRole('button', { name: 'Save and preview' })).toBeEnabled()
    await user.click(within(dialog).getByRole('button', { name: 'Save and export' }))
    await waitFor(() => {
      expect(sent(spy).map((r) => r.method)).toEqual(['PUT', 'POST'])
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
