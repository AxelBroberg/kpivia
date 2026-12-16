// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'

import type { Role } from '@/api/access'
import type { SsoProvider, SsoSettings } from '@/api/sso'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp, testSession } from '@/test/render'

const signedOut = () => problemResponse(401, 'Unauthorized', { code: 'unauthenticated' })
const setupDone = () => jsonResponse({ required: false, passwordMinLength: 12 })

const okta = { id: '01940000-0000-7000-8000-0000000000a1', name: 'Okta' }

const roles: Role[] = [
  { id: 'r1', key: 'viewer', name: 'Viewer', description: '', builtIn: true, permissions: [] },
  { id: 'r2', key: 'analyst', name: 'Analyst', description: '', builtIn: true, permissions: [] },
  { id: 'r3', key: 'admin', name: 'Admin', description: '', builtIn: true, permissions: [] },
]

const provider: SsoProvider = {
  id: okta.id,
  name: 'Okta',
  issuerUrl: 'https://example.okta.com',
  clientId: 'kpivia',
  secretSet: true,
  scopes: ['openid', 'email', 'profile'],
  enabled: true,
  jitProvisioning: true,
  defaultRole: 'viewer',
  emailClaim: 'email',
  nameClaim: 'name',
  groupsClaim: 'groups',
  groupRoleMappings: [{ group: 'analysts', role: 'analyst' }],
  requireEmailVerified: true,
  trustEmail: false,
  allowPrivilegedLinking: false,
  callbackUrl: 'https://bi.example.com/api/v1/auth/sso/callback',
  createdAt: '2026-12-15T10:00:00Z',
  updatedAt: '2026-12-15T10:00:00Z',
}

const settings: SsoSettings = {
  enforce: false,
  breakGlassEmails: [],
  callbackUrl: 'https://bi.example.com/api/v1/auth/sso/callback',
  available: true,
}

function requests(fetchMock: ReturnType<typeof mockApi>, method: string) {
  return fetchMock.mock.calls.map(([input]) => input as Request).filter((r) => r.method === method)
}

const loginHandlers = (providers: { id: string; name: string }[], enforced = false) => ({
  'GET /api/v1/auth/session': signedOut,
  'GET /api/v1/auth/setup': setupDone,
  'GET /api/v1/auth/sso/providers': () => jsonResponse({ items: providers, enforced }),
})

afterEach(() => {
  globalThis.history.replaceState(null, '', '/')
})

describe('signing in with single sign-on', () => {
  it('offers a button per provider that starts the redirect, and passes the target on', async () => {
    mockApi(loginHandlers([okta]))
    const { container } = await renderApp('/login?redirect=%2Fdashboards', { session: null })
    const link = await screen.findByRole('link', { name: 'Sign in with Okta' })
    expect(link).toHaveAttribute('href', `/api/v1/auth/sso/${okta.id}/start?redirect=%2Fdashboards`)
    expect(screen.getByLabelText('Email')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('shows no buttons when no provider is configured', async () => {
    mockApi(loginHandlers([]))
    await renderApp('/login', { session: null })
    expect(await screen.findByLabelText('Email')).toBeVisible()
    expect(screen.queryByRole('link', { name: /Sign in with/ })).not.toBeInTheDocument()
  })

  it('hides the password form when single sign-on is enforced, behind a local sign-in toggle', async () => {
    mockApi(loginHandlers([okta], true))
    const { container } = await renderApp('/login', { session: null })
    expect(await screen.findByRole('link', { name: 'Sign in with Okta' })).toBeVisible()
    expect(screen.queryByLabelText('Email')).not.toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Local administrator sign-in' }))
    expect(await screen.findByLabelText('Email')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('shows a generic message for a failed sign-in, and none of the details', async () => {
    mockApi(loginHandlers([okta]))
    const { container } = await renderApp('/login?ssoError=email_unverified', { session: null })
    expect(await screen.findByRole('alert')).toHaveTextContent(/not verified/)
    expect(await axeViolations(container)).toEqual([])
  })

  it('treats an unknown error code as the generic message', async () => {
    mockApi(loginHandlers([okta]))
    await renderApp('/login?ssoError=%3Cb%3Eevil', { session: null })
    expect(await screen.findByRole('alert')).toHaveTextContent('Single sign-on failed.')
  })

  it('continues with the second factor from the URL fragment and clears it', async () => {
    globalThis.history.replaceState(
      null,
      '',
      '/login#mfa=challenge-token&methods=totp,recovery&redirect=%2Fdashboards',
    )
    const fetchMock = mockApi({
      ...loginHandlers([okta]),
      'POST /api/v1/auth/mfa/verify': () => jsonResponse({ ...testSession, authMethod: 'oidc' }),
    })
    const { router } = await renderApp('/login', { session: null })
    const user = userEvent.setup()
    expect(await screen.findByRole('heading', { name: 'Two-step verification' })).toBeVisible()
    expect(globalThis.location.hash).toBe('')
    await user.type(screen.getByLabelText('Authentication code'), '123456')
    await user.click(screen.getByRole('button', { name: 'Verify' }))
    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/dashboards')
    })
    const verify = requests(fetchMock, 'POST').find((r) => r.url.endsWith('/auth/mfa/verify'))
    expect(await verify?.json()).toEqual({
      challengeToken: 'challenge-token',
      method: 'totp',
      code: '123456',
    })
  })

  it('ignores a malformed fragment', async () => {
    globalThis.history.replaceState(null, '', '/login#mfa=x&methods=bogus')
    mockApi(loginHandlers([]))
    await renderApp('/login', { session: null })
    expect(await screen.findByLabelText('Email')).toBeVisible()
  })
})

describe('single sign-on administration', () => {
  const handlers = (extra: Record<string, () => Response> = {}) => ({
    'GET /api/v1/settings/sso': () => jsonResponse(settings),
    'GET /api/v1/settings/sso/providers': () => jsonResponse({ items: [provider] }),
    'GET /api/v1/roles': () => jsonResponse({ roles }),
    ...extra,
  })

  it('lists providers without any secret, and has no axe violations', async () => {
    mockApi(handlers())
    const { container } = await renderApp('/admin/sso')
    const row = (await screen.findByRole('cell', { name: 'Okta' })).closest('tr')
    expect(row).not.toBeNull()
    expect(within(row as HTMLElement).getByText('Enabled')).toBeVisible()
    expect(screen.getByLabelText('Redirect URI')).toHaveValue(
      'https://bi.example.com/api/v1/auth/sso/callback',
    )
    expect(await axeViolations(container)).toEqual([])
  })

  it('saves the enforcement policy with the break-glass accounts', async () => {
    const fetchMock = mockApi(
      handlers({
        'PUT /api/v1/settings/sso': () =>
          jsonResponse({ ...settings, enforce: true, breakGlassEmails: ['root@example.com'] }),
      }),
    )
    await renderApp('/admin/sso')
    const user = userEvent.setup()
    await user.click(await screen.findByLabelText('Require single sign-on'))
    await user.type(screen.getByLabelText('Break-glass accounts'), 'root@example.com')
    await user.click(screen.getByRole('button', { name: 'Save policy' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PUT')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'PUT')[0]?.json()).toEqual({
      enforce: true,
      breakGlassEmails: ['root@example.com'],
    })
  })

  it('creates a provider with a group mapping and tests discovery', async () => {
    const fetchMock = mockApi(
      handlers({
        'POST /api/v1/settings/sso/providers/test': () =>
          jsonResponse({ ok: true, code: 'ok', message: 'Discovery succeeded.', pkce: true }),
        'POST /api/v1/settings/sso/providers': () => jsonResponse(provider, 201),
      }),
    )
    const { baseElement } = await renderApp('/admin/sso')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add provider' }))
    const dialog = await screen.findByRole('dialog', { name: 'Add identity provider' })
    expect(await axeViolations(baseElement)).toEqual([])

    await user.type(within(dialog).getByLabelText('Name'), 'Okta')
    await user.type(within(dialog).getByLabelText('Issuer URL'), 'https://example.okta.com')
    await user.click(within(dialog).getByRole('button', { name: 'Test discovery' }))
    expect(await within(dialog).findByText('Discovery succeeded.')).toBeVisible()
    await user.type(within(dialog).getByLabelText('Client ID'), 'kpivia')
    await user.type(within(dialog).getByLabelText('Client secret'), 'shh')
    await user.click(within(dialog).getByLabelText('Create accounts at first sign-in'))
    await user.click(within(dialog).getByRole('button', { name: 'Add mapping' }))
    await user.type(within(dialog).getByLabelText('Group'), 'analysts')
    await user.selectOptions(within(dialog).getByLabelText('Role'), 'analyst')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))

    await waitFor(() => {
      expect(
        requests(fetchMock, 'POST').filter((r) => r.url.endsWith('/sso/providers')),
      ).toHaveLength(1)
    })
    const create = requests(fetchMock, 'POST').find((r) => r.url.endsWith('/sso/providers'))
    expect(await create?.json()).toMatchObject({
      name: 'Okta',
      issuerUrl: 'https://example.okta.com',
      clientId: 'kpivia',
      clientSecret: 'shh',
      enabled: true,
      jitProvisioning: true,
      requireEmailVerified: true,
      trustEmail: false,
      allowPrivilegedLinking: false,
      groupRoleMappings: [{ group: 'analysts', role: 'analyst' }],
    })
  })

  it('edits without sending the secret unless it is changed', async () => {
    const fetchMock = mockApi(
      handlers({
        [`PUT /api/v1/settings/sso/providers/${provider.id}`]: () => jsonResponse(provider),
      }),
    )
    await renderApp('/admin/sso')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Actions for Okta' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Edit' }))
    const dialog = await screen.findByRole('dialog', { name: 'Edit Okta' })
    expect(within(dialog).getByLabelText('Client secret')).toHaveValue('')
    expect(within(dialog).getByText('A secret is stored. Leave empty to keep it.')).toBeVisible()
    expect(within(dialog).getByLabelText('Group')).toHaveValue('analysts')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PUT')).toHaveLength(1)
    })
    const body: unknown = await requests(fetchMock, 'PUT')[0]?.json()
    expect(body).not.toHaveProperty('clientSecret')
  })

  it('does not offer Admin as the default role', async () => {
    mockApi(handlers())
    await renderApp('/admin/sso')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add provider' }))
    const dialog = await screen.findByRole('dialog')
    const select = within(dialog).getByLabelText('Role for new accounts')
    expect(within(select).queryByRole('option', { name: 'Admin' })).not.toBeInTheDocument()
  })

  it('explains a missing permission', async () => {
    mockApi({
      'GET /api/v1/settings/sso': () => problemResponse(403, 'Forbidden'),
      'GET /api/v1/settings/sso/providers': () => problemResponse(403, 'Forbidden'),
      'GET /api/v1/roles': () => jsonResponse({ roles }),
    })
    await renderApp('/admin/sso')
    expect(await screen.findByText(/settings\.manage/)).toBeVisible()
  })
})
