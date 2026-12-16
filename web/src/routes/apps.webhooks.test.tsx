// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const appId = '0190f2f0-0000-7000-8000-0000000000e1'

const app = {
  id: appId,
  kind: 'app',
  collectionId: null,
  name: 'Budget approvals',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
  definition: {
    schemaVersion: 1,
    pages: [{ id: 'main', name: 'Requests' }],
    webhooks: [{ id: 'erp', name: 'ERP', url: 'https://erp.example.com/hook' }],
  },
}

let signed = false
const calls: string[] = []

function route(req: Request): Response | Promise<Response> {
  const url = new URL(req.url)
  const base = `/api/v1/data-apps/${appId}`
  if (url.pathname === base) return jsonResponse(app)
  if (url.pathname === `${base}/viewer`) return jsonResponse({ roles: ['admin'] })
  if (url.pathname === `${base}/webhooks`) {
    return jsonResponse({ items: [{ id: 'erp', name: 'ERP', signed }] })
  }
  if (url.pathname === `${base}/webhooks/erp/secret`) {
    calls.push(req.method)
    if (req.method === 'PUT') {
      signed = true
      return jsonResponse({ secret: 'whsec_abc123' })
    }
    signed = false
    return new Response(null, { status: 204 })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  signed = false
  calls.length = 0
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    Promise.resolve(route(input instanceof Request ? input : new Request(String(input)))),
  )
})

describe('data app webhooks', () => {
  it('creates a secret that is shown once, then removes it', { timeout: 20_000 }, async () => {
    const user = userEvent.setup()
    await renderApp(`/apps/${appId}`)
    await user.click(await screen.findByRole('button', { name: 'Webhooks' }))
    const dialog = await screen.findByRole('dialog')
    expect(await screen.findByText('Not signed')).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Create secret ERP' }))
    expect(await screen.findByText('whsec_abc123')).toBeInTheDocument()
    expect(await screen.findByText('Signed')).toBeInTheDocument()
    expect(await axeViolations(dialog)).toEqual([])

    await user.click(screen.getByRole('button', { name: 'Remove secret ERP' }))
    await waitFor(() => {
      expect(calls).toEqual(['PUT', 'DELETE'])
    })
    await waitFor(() => {
      expect(screen.queryByText('whsec_abc123')).not.toBeInTheDocument()
    })
    expect(await screen.findByText('Not signed')).toBeInTheDocument()
  })
})
