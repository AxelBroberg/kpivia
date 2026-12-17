// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d2'
const dashboard = {
  id,
  kind: 'dashboard',
  collectionId: null,
  name: 'Sales overview',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
  definition: { schemaVersion: 1, tabs: [{ id: 't1', name: 'Overview' }], cards: [] },
}

let permissions: string[] = []
let puts: unknown[] = []

async function route(req: Request) {
  const url = new URL(req.url)
  if (url.pathname === `/api/v1/dashboards/${id}`) return jsonResponse(dashboard)
  if (url.pathname === '/api/v1/permissions/mine')
    return jsonResponse({ permissions: permissions.map((key) => ({ key })) })
  if (url.pathname === `/api/v1/dashboards/${id}/offline`) {
    if (req.method === 'PUT') puts.push(await req.json())
    return jsonResponse({
      enabled: false,
      allowRestricted: false,
      restricted: false,
      allowed: false,
      retentionSeconds: 86400,
    })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  permissions = ['content.read', 'content.create']
  puts = []
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('offline copies of a dashboard', () => {
  it('is not offered to people without settings.manage', async () => {
    const user = userEvent.setup()
    await renderApp(`/dashboards/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Full screen' }))
    await screen.findByRole('menuitem', { name: /TV mode/ })
    expect(screen.queryByRole('menuitem', { name: 'Offline copies…' })).not.toBeInTheDocument()
  })

  it('lets an administrator switch it on, restricted data stays off', async () => {
    permissions = ['content.read', 'settings.manage']
    const user = userEvent.setup()
    await renderApp(`/dashboards/${id}`)
    await user.click(await screen.findByRole('button', { name: 'Full screen' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Offline copies…' }))
    const restricted = await screen.findByLabelText(/Also allow where data policies/)
    expect(restricted).toBeDisabled()
    await user.click(screen.getByLabelText('Allow offline copies'))
    expect(restricted).toBeEnabled()
    expect(await axeViolations()).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(puts).toEqual([{ enabled: true, allowRestricted: false }])
    })
  })
})
