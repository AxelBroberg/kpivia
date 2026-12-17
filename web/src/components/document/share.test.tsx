// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const doc = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Q4 sales review',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
  definition: {
    schemaVersion: 1,
    prompts: [],
    queries: [],
    reports: [{ id: 'r1', name: 'Overview', layout: 'canvas', blocks: [] }],
  },
}

const user = '0190f2f0-0000-7000-8000-0000000000a1'

function setup(access: () => Response) {
  return mockApi({
    [`GET /api/v1/documents/${id}`]: () => jsonResponse(doc),
    'GET /api/v1/permissions/mine': () =>
      jsonResponse({
        permissions: ['content.read', 'content.create', 'content.share'].map((key) => ({
          key,
          description: key,
        })),
      }),
    'GET /api/v1/semantic/models': () => jsonResponse([]),
    [`GET /api/v1/documents/${id}/access`]: access,
    [`PUT /api/v1/documents/${id}/access`]: () => new Response(null, { status: 204 }),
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

describe('Share document', () => {
  it('shows the link and who has access', async () => {
    setup(() =>
      jsonResponse({ grants: [{ principal: { type: 'user', id: user }, level: 'edit' }] }),
    )
    await renderApp(`/documents/${id}`)
    await userEvent.click(await screen.findByRole('button', { name: /Share/ }))
    const link = await screen.findByLabelText('Link to this document')
    expect(link).toHaveValue(`${window.location.origin}/documents/${id}`)
    expect(await screen.findByLabelText(/Access level for/)).toHaveValue('edit')
    expect(await axeViolations(document.body)).toEqual([])
  })

  it('explains a refusal for people who cannot manage the document', async () => {
    setup(() => problemResponse(403, 'Forbidden'))
    await renderApp(`/documents/${id}`)
    await userEvent.click(await screen.findByRole('button', { name: /Share/ }))
    expect(
      await screen.findByText('Only people who manage this document can change who has access.'),
    ).toBeInTheDocument()
  })
})
