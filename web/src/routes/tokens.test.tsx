// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const token = {
  id: '01936b2e-0000-7000-8000-0000000000a1',
  name: 'Nightly export',
  prefix: 'kpv_Ab3dEf9h',
  scopes: ['content.read'],
  expiresAt: '2099-01-01T00:00:00Z',
  createdAt: '2026-01-01T00:00:00Z',
}
const scopes = [
  { name: 'content.read', description: 'Open dashboards and questions.' },
  { name: 'users.read', description: 'List users.' },
]

describe('API tokens on the account page', () => {
  it('creates a limited token and shows its secret once', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/auth/sessions': () => jsonResponse([]),
      'GET /api/v1/auth/setup': () => jsonResponse({ required: false, passwordMinLength: 12 }),
      'GET /api/v1/tokens': () => jsonResponse([token]),
      'GET /api/v1/tokens/scopes': () => jsonResponse(scopes),
      'POST /api/v1/tokens': () =>
        jsonResponse({ ...token, id: 'x', name: 'Grafana', token: 'kpv_secret-value' }, 201),
    })
    const { container } = await renderApp('/account')
    expect(await screen.findByText('Nightly export')).toBeVisible()
    expect(screen.getByText('content.read')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New token' }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText('Name'), 'Grafana')
    await user.click(within(dialog).getByLabelText('Only selected permissions'))
    await user.click(await within(dialog).findByLabelText(/users\.read/))
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Create token' }))

    expect(await screen.findByDisplayValue('kpv_secret-value')).toBeVisible()
    const post = fetchMock.mock.calls
      .map(([input]) => input as Request)
      .find((r) => r.method === 'POST')
    const body = (await post?.json()) as { name: string; scopes: string[]; expiresAt: string }
    expect(body.name).toBe('Grafana')
    expect(body.scopes).toEqual(['users.read'])
    const days = (new Date(body.expiresAt).getTime() - Date.now()) / 86_400_000
    expect(Math.round(days)).toBe(90)
  })
})

describe('service accounts page', () => {
  it('lists service accounts with their tokens and has no axe violations', async () => {
    const sa = {
      id: '01936b2e-0000-7000-8000-0000000000b1',
      name: 'Nightly ETL',
      disabled: false,
      createdAt: '2026-01-01T00:00:00Z',
    }
    mockApi({
      'GET /api/v1/service-accounts': () => jsonResponse([sa]),
      [`GET /api/v1/service-accounts/${sa.id}/tokens`]: () => jsonResponse([token]),
    })
    const { container } = await renderApp('/admin/service-accounts')
    expect(await screen.findByRole('heading', { name: 'Nightly ETL' })).toBeVisible()
    expect(await screen.findByText('Nightly export')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })
})
