// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { ScimSettings } from '@/api/scim'
import type { SsoProvider } from '@/api/sso'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const providerId = '01940000-0000-7000-8000-0000000000a1'

const provider = {
  id: providerId,
  name: 'Entra ID',
  issuerUrl: 'https://login.microsoftonline.com/t/v2.0',
  clientId: 'kpivia',
  secretSet: true,
  scopes: ['openid'],
  enabled: true,
  jitProvisioning: false,
  emailClaim: 'email',
  nameClaim: 'name',
  groupsClaim: 'groups',
  groupRoleMappings: [],
  requireEmailVerified: false,
  trustEmail: false,
  allowPrivilegedLinking: false,
  createdAt: '2026-12-15T10:00:00Z',
  updatedAt: '2026-12-15T10:00:00Z',
} satisfies SsoProvider

const off: ScimSettings = {
  enabled: false,
  allowAdminGroups: false,
  providerId: null,
  baseUrl: 'https://bi.example.com/scim/v2',
  token: null,
}

const on: ScimSettings = {
  ...off,
  enabled: true,
  providerId,
  token: {
    prefix: 'kps_Ab3dEf',
    createdAt: '2026-12-15T10:00:00Z',
    expiresAt: '2099-12-15T10:00:00Z',
    lastUsedAt: null,
  },
}

function requests(fetchMock: ReturnType<typeof mockApi>, method: string) {
  return fetchMock.mock.calls.map(([input]) => input as Request).filter((r) => r.method === method)
}

const handlers = (settings: ScimSettings, extra: Record<string, () => Response> = {}) => ({
  'GET /api/v1/settings/scim': () => jsonResponse(settings),
  'GET /api/v1/settings/sso/providers': () => jsonResponse({ items: [provider] }),
  ...extra,
})

describe('SCIM provisioning administration', () => {
  it('shows the base URL, no token, and has no axe violations', async () => {
    mockApi(handlers(off))
    const { container } = await renderApp('/admin/scim')
    expect(await screen.findByLabelText('SCIM base URL')).toHaveValue(
      'https://bi.example.com/scim/v2',
    )
    expect(screen.getByLabelText('Enable SCIM provisioning')).not.toBeChecked()
    expect(screen.getByText(/No token yet/)).toBeVisible()
    expect(screen.getByRole('button', { name: 'Generate token' })).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('warns when the public URL is unknown', async () => {
    mockApi(handlers({ ...off, baseUrl: undefined }))
    await renderApp('/admin/scim')
    expect(await screen.findByText(/KPIVIA_PUBLIC_URL is not set/)).toBeVisible()
    expect(screen.queryByLabelText('SCIM base URL')).not.toBeInTheDocument()
  })

  it('saves the settings with the chosen provider', async () => {
    const fetchMock = mockApi(
      handlers(off, { 'PUT /api/v1/settings/scim': () => jsonResponse({ ...on, token: null }) }),
    )
    await renderApp('/admin/scim')
    const user = userEvent.setup()
    await user.click(await screen.findByLabelText('Enable SCIM provisioning'))
    await user.selectOptions(await screen.findByLabelText('Single sign-on provider'), providerId)
    await user.click(screen.getByRole('button', { name: 'Save settings' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PUT')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'PUT')[0]?.json()).toEqual({
      enabled: true,
      allowAdminGroups: false,
      providerId,
    })
  })

  it('shows a new token once, with a copy button, and has no axe violations', async () => {
    const secret = `kps_${crypto.randomUUID().replaceAll('-', '')}`
    const fetchMock = mockApi(
      handlers(off, {
        'POST /api/v1/settings/scim/token': () =>
          jsonResponse(
            {
              token: secret,
              prefix: secret.slice(0, 10),
              createdAt: '2026-12-16T10:00:00Z',
              expiresAt: '2027-12-16T10:00:00Z',
            },
            201,
          ),
      }),
    )
    const { baseElement } = await renderApp('/admin/scim')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Generate token' }))
    const dialog = await screen.findByRole('dialog', { name: 'SCIM token' })
    expect(within(dialog).getByRole('textbox')).toHaveValue(secret)
    expect(within(dialog).getByRole('button', { name: /Copy/ })).toBeVisible()
    expect(within(dialog).getByText(/shown only once/)).toBeVisible()
    expect(await axeViolations(baseElement)).toEqual([])
    expect(requests(fetchMock, 'POST')).toHaveLength(1)
  })

  it('rotates and revokes only after confirmation', async () => {
    const fetchMock = mockApi(
      handlers(on, {
        'DELETE /api/v1/settings/scim/token': () => new Response(null, { status: 204 }),
      }),
    )
    await renderApp('/admin/scim')
    const user = userEvent.setup()
    expect(await screen.findByText('kps_Ab3dEf…')).toBeVisible()
    expect(screen.getByText('Never')).toBeVisible()
    await user.click(screen.getByRole('button', { name: 'Revoke token' }))
    const dialog = await screen.findByRole('dialog', { name: 'Revoke the token?' })
    expect(requests(fetchMock, 'DELETE')).toHaveLength(0)
    await user.click(within(dialog).getByRole('button', { name: 'Revoke token' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'DELETE')).toHaveLength(1)
    })
  })

  it('warns when the token expires soon and has no axe violations', async () => {
    const soon = new Date(Date.now() + 5 * 86_400_000).toISOString()
    mockApi(
      handlers({
        ...on,
        token: {
          prefix: 'kps_Ab3dEf',
          createdAt: '2026-12-15T10:00:00Z',
          expiresAt: soon,
          lastUsedAt: null,
        },
      }),
    )
    const { baseElement } = await renderApp('/admin/scim')
    expect(await screen.findByText(/Expires soon/)).toBeVisible()
    expect(await axeViolations(baseElement)).toEqual([])
  })

  it('sends the chosen lifetime when generating a token', async () => {
    const fetchMock = mockApi(
      handlers(off, {
        'POST /api/v1/settings/scim/token': () =>
          jsonResponse(
            {
              token: 'kps_x',
              prefix: 'kps_x',
              createdAt: '2026-12-16T10:00:00Z',
              expiresAt: '2027-01-15T10:00:00Z',
            },
            201,
          ),
      }),
    )
    await renderApp('/admin/scim')
    const user = userEvent.setup()
    const days = await screen.findByLabelText('Valid for (days)')
    await user.clear(days)
    await user.type(days, '30')
    await user.click(screen.getByRole('button', { name: 'Generate token' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'POST')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'POST')[0]?.clone().json()).toEqual({ expiresInDays: 30 })
  })

  it('tells people without permission what is missing', async () => {
    mockApi({
      'GET /api/v1/settings/scim': () => problemResponse(403, 'Forbidden', { code: 'forbidden' }),
      'GET /api/v1/settings/sso/providers': () => problemResponse(403, 'Forbidden'),
    })
    await renderApp('/admin/scim')
    expect(await screen.findByText(/settings\.manage/)).toBeVisible()
  })
})
