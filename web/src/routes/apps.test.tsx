// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, problemResponse, renderApp } from '@/test/render'

const appId = '0190f2f0-0000-7000-8000-0000000000e1'
const tableId = '0190f2f0-0000-7000-8000-0000000000c1'
const reqId = '0190f2f0-0000-7000-8000-0000000000f1'

const item = {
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
}

const app = {
  ...item,
  definition: {
    schemaVersion: 1,
    pages: [
      { id: 'main', name: 'Requests' },
      { id: 'admin', name: 'Admin only', visibleTo: ['admin'] },
    ],
    cards: [
      {
        id: 'inbox',
        tab: 'main',
        type: 'requests',
        title: 'Inbox',
        x: 0,
        y: 0,
        w: 12,
        h: 8,
      },
    ],
    actions: [
      { id: 'submit', type: 'submit', label: 'Ask for approval' },
      { id: 'approve', type: 'approve', label: 'Approve', visibleTo: ['editor'] },
      { id: 'reject', type: 'reject', label: 'Reject', visibleTo: ['admin'], requireComment: true },
      { id: 'comment', type: 'comment', label: 'Comment' },
    ],
    approval: { inputTableId: tableId, approverRoles: ['editor'] },
  },
}

let request = {
  id: reqId,
  appId,
  tableId,
  rowId: 'r1',
  state: 'pending',
  submittedBy: 'u1',
  assigneeId: null,
  decidedBy: null,
  decidedAt: null,
  version: 1,
  createdAt: '2026-02-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}
const submitted: unknown[] = []
const acted: unknown[] = []
let actStatus = 200

async function route(req: Request) {
  const url = new URL(req.url)
  const base = `/api/v1/data-apps/${appId}`
  if (url.pathname === '/api/v1/collections') return jsonResponse({ items: [] })
  if (url.pathname === '/api/v1/content') return jsonResponse({ items: [item] })
  if (url.pathname === base) return jsonResponse(app)
  if (url.pathname === `${base}/viewer`) return jsonResponse({ roles: ['editor'] })
  if (url.pathname === `${base}/requests`) {
    if (req.method === 'POST') {
      submitted.push(await req.json())
      return jsonResponse(request, 201)
    }
    return jsonResponse({ items: [request] })
  }
  if (url.pathname === `${base}/requests/${reqId}/actions`) {
    acted.push(await req.json())
    if (actStatus === 403) return problemResponse(403, 'You are not allowed to do this.')
    request = { ...request, state: 'approved' }
    return jsonResponse(request)
  }
  if (url.pathname === `${base}/requests/${reqId}/events`) {
    return jsonResponse({
      items: [
        {
          seq: 1,
          action: 'submit',
          actorId: 'u1',
          comment: 'please',
          assigneeId: null,
          at: '2026-02-01T00:00:00Z',
        },
      ],
    })
  }
  if (url.pathname === `/api/v1/input-tables/${tableId}/rows`) {
    return jsonResponse({
      items: [
        {
          id: 'r1',
          values: { team: 'sales' },
          ownerId: null,
          version: 1,
          createdAt: 'x',
          updatedAt: 'x',
        },
        {
          id: 'r2',
          values: { team: 'ops' },
          ownerId: null,
          version: 1,
          createdAt: 'x',
          updatedAt: 'x',
        },
      ],
    })
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  submitted.length = 0
  acted.length = 0
  actStatus = 200
  request = { ...request, state: 'pending' }
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) =>
    route(input instanceof Request ? input : new Request(String(input))),
  )
})

describe('apps', () => {
  it('lists apps', async () => {
    await renderApp('/apps')
    expect(await screen.findByRole('link', { name: 'Budget approvals' })).toBeInTheDocument()
  })

  it(
    'shows only what the role may see, submits and approves, and reads the trail',
    { timeout: 20_000 },
    async () => {
      const user = userEvent.setup()
      const { container } = await renderApp(`/apps/${appId}`)
      await screen.findByRole('heading', { level: 1, name: 'Budget approvals' })
      // The admin-only page, and the actions hidden from editors, are not shown.
      expect(screen.queryByRole('tab', { name: 'Admin only' })).not.toBeInTheDocument()
      expect(await screen.findByRole('button', { name: 'Approve sales' })).toBeInTheDocument()
      expect(screen.queryByRole('button', { name: /^Reject/ })).not.toBeInTheDocument()

      await user.selectOptions(screen.getByLabelText('Row'), 'ops')
      await user.click(screen.getByRole('button', { name: 'Ask for approval' }))
      await waitFor(() => {
        expect(submitted).toEqual([{ actionId: 'submit', rowId: 'r2' }])
      })

      await user.click(screen.getByRole('button', { name: 'Show the trail of sales' }))
      expect(await screen.findByText('please')).toBeInTheDocument()

      await user.click(screen.getByRole('button', { name: 'Approve sales' }))
      await waitFor(() => {
        expect(acted).toEqual([{ actionId: 'approve' }])
      })
      expect(await axeViolations(container)).toEqual([])
    },
  )

  it('shows a refusal from the server', { timeout: 20_000 }, async () => {
    const user = userEvent.setup()
    actStatus = 403
    await renderApp(`/apps/${appId}`)
    await user.click(await screen.findByRole('button', { name: 'Approve sales' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('not allowed')
  })
})
