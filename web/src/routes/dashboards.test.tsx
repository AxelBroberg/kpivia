// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000d1'
const item = {
  id,
  kind: 'dashboard',
  collectionId: null,
  name: 'Sales overview',
  description: '',
  version: 3,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}
const dashboard = {
  ...item,
  definition: {
    schemaVersion: 1,
    tabs: [
      { id: 't1', name: 'Overview' },
      { id: 't2', name: 'Details' },
    ],
    cards: [
      {
        id: 'c1',
        tab: 't1',
        type: 'text',
        title: 'Notes',
        markdown: '# Hello\n\nSee **this**',
        x: 0,
        y: 0,
        w: 6,
        h: 3,
      },
    ],
  },
}

function route(url: string, init?: RequestInit) {
  const path = new URL(url).pathname
  if (path === '/api/v1/collections') return jsonResponse({ items: [] })
  if (path === '/api/v1/content') return jsonResponse({ items: [item] })
  if (path === `/api/v1/dashboards/${id}`) {
    if (init?.method === 'PUT') return jsonResponse({ ...dashboard, version: 4 })
    return jsonResponse(dashboard)
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) =>
    Promise.resolve(route(input instanceof Request ? input.url : String(input), init)),
  )
})

describe('dashboards', () => {
  it('lists dashboards and has no axe violations', async () => {
    await renderApp('/dashboards')
    await screen.findByRole('heading', { level: 1, name: 'Dashboards' })
    expect(await screen.findByRole('link', { name: 'Sales overview' })).toHaveAttribute(
      'href',
      `/dashboards/${id}`,
    )
    expect(await axeViolations()).toEqual([])
  })

  it('shows a dashboard with its tabs and a markdown card, and edits it', async () => {
    const user = userEvent.setup()
    await renderApp(`/dashboards/${id}`)
    await screen.findByRole('heading', { level: 1, name: 'Sales overview' })
    expect(await screen.findByRole('tab', { name: 'Details' })).toBeInTheDocument()
    await waitFor(() => {
      expect(screen.getByRole('heading', { name: 'Hello' })).toBeInTheDocument()
    })
    expect(screen.queryByRole('button', { name: 'Remove' })).not.toBeInTheDocument()
    expect(await axeViolations()).toEqual([])

    await user.click(screen.getByRole('button', { name: 'Edit' }))
    expect(screen.getByRole('button', { name: 'Duplicate' })).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Duplicate' }))
    expect(screen.getAllByRole('heading', { name: 'Hello' })).toHaveLength(2)
    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      const put = vi
        .mocked(globalThis.fetch)
        .mock.calls.some(([req]) => req instanceof Request && req.method === 'PUT')
      expect(put).toBe(true)
    })
  })
})
