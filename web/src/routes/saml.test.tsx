// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { Role } from '@/api/access'
import type { SamlProvider } from '@/api/saml'
import type { SsoSettings } from '@/api/sso'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const entra = {
  id: '01940000-0000-7000-8000-0000000000b1',
  name: 'Entra ID',
  kind: 'saml' as const,
}

const roles: Role[] = [
  { id: 'r1', key: 'viewer', name: 'Viewer', description: '', builtIn: true, permissions: [] },
  { id: 'r2', key: 'analyst', name: 'Analyst', description: '', builtIn: true, permissions: [] },
  { id: 'r3', key: 'admin', name: 'Admin', description: '', builtIn: true, permissions: [] },
]

const cert = {
  pem: '-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n',
  subject: 'CN=Microsoft Azure Federated SSO Certificate',
  fingerprint: 'AA:BB:CC',
  notBefore: '2026-01-01T00:00:00Z',
  notAfter: '2029-01-01T00:00:00Z',
}

const provider: SamlProvider = {
  id: entra.id,
  name: 'Entra ID',
  idpEntityId: 'https://sts.windows.net/tenant/',
  ssoUrl: 'https://login.microsoftonline.com/tenant/saml2',
  certificates: [cert],
  nameIdFormat: 'persistent',
  subjectAttribute: '',
  emailAttribute: '',
  nameAttribute: '',
  groupsAttribute: '',
  trustEmail: true,
  trustIdpMfa: false,
  allowPrivilegedLinking: false,
  enabled: true,
  jitProvisioning: true,
  defaultRole: 'viewer',
  groupRoleMappings: [{ group: 'analysts', role: 'analyst' }],
  spEntityId: 'https://bi.example.com/api/v1/auth/saml/metadata',
  acsUrl: 'https://bi.example.com/api/v1/auth/saml/acs',
  createdAt: '2026-12-15T10:00:00Z',
  updatedAt: '2026-12-15T10:00:00Z',
}

const settings: SsoSettings = {
  enforce: false,
  breakGlassEmails: [],
  available: true,
  samlEntityId: 'https://bi.example.com/api/v1/auth/saml/metadata',
  samlAcsUrl: 'https://bi.example.com/api/v1/auth/saml/acs',
  samlMetadataUrl: 'https://bi.example.com/api/v1/auth/saml/metadata',
}

function requests(fetchMock: ReturnType<typeof mockApi>, method: string) {
  return fetchMock.mock.calls.map(([input]) => input as Request).filter((r) => r.method === method)
}

const signedOut = () => problemResponse(401, 'Unauthorized', { code: 'unauthenticated' })

describe('signing in with SAML', () => {
  it('offers SAML providers next to OpenID Connect ones, each starting its own flow', async () => {
    mockApi({
      'GET /api/v1/auth/session': signedOut,
      'GET /api/v1/auth/setup': () => jsonResponse({ required: false, passwordMinLength: 12 }),
      'GET /api/v1/auth/sso/providers': () =>
        jsonResponse({
          items: [{ id: 'oidc-1', name: 'Okta', kind: 'oidc' }, entra],
          enforced: false,
        }),
    })
    const { container } = await renderApp('/login?redirect=%2Fdashboards', { session: null })
    expect(await screen.findByRole('link', { name: 'Sign in with Okta' })).toHaveAttribute(
      'href',
      '/api/v1/auth/sso/oidc-1/start?redirect=%2Fdashboards',
    )
    expect(screen.getByRole('link', { name: 'Sign in with Entra ID' })).toHaveAttribute(
      'href',
      `/api/v1/auth/saml/${entra.id}/start?redirect=%2Fdashboards`,
    )
    expect(await axeViolations(container)).toEqual([])
  })
})

describe('SAML administration', () => {
  const handlers = (extra: Record<string, () => Response> = {}) => ({
    'GET /api/v1/settings/sso': () => jsonResponse(settings),
    'GET /api/v1/settings/saml/providers': () => jsonResponse({ items: [provider] }),
    'GET /api/v1/roles': () => jsonResponse({ roles }),
    ...extra,
  })

  it('shows what to register at the identity provider and lists providers, without axe violations', async () => {
    mockApi(handlers())
    const { container } = await renderApp('/admin/saml')
    const row = (await screen.findByRole('cell', { name: 'Entra ID' })).closest('tr')
    expect(row).not.toBeNull()
    expect(within(row as HTMLElement).getByText('Enabled')).toBeVisible()
    expect(within(row as HTMLElement).getByText(/1 certificate, expires/)).toBeVisible()
    expect(screen.getByLabelText('Entity ID (audience)')).toHaveValue(settings.samlEntityId)
    expect(screen.getByLabelText('Assertion consumer service URL (HTTP-POST)')).toHaveValue(
      settings.samlAcsUrl,
    )
    expect(await axeViolations(container)).toEqual([])
  })

  it('explains a missing public URL', async () => {
    mockApi(
      handlers({
        'GET /api/v1/settings/sso': () =>
          jsonResponse({ enforce: false, breakGlassEmails: [], available: false }),
      }),
    )
    await renderApp('/admin/saml')
    expect(await screen.findByText(/KPIVIA_PUBLIC_URL is not set/)).toBeVisible()
  })

  it('imports metadata, adds its certificates and creates a provider', async () => {
    const fetchMock = mockApi(
      handlers({
        'POST /api/v1/settings/saml/metadata/import': () =>
          jsonResponse({
            ok: true,
            code: 'ok',
            message: 'ok',
            idpEntityId: provider.idpEntityId,
            ssoUrl: provider.ssoUrl,
            certificates: [cert],
            nameIdFormat: 'emailAddress',
          }),
        'POST /api/v1/settings/saml/providers': () => jsonResponse(provider, 201),
      }),
    )
    const { baseElement } = await renderApp('/admin/saml')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add SAML provider' }))
    const dialog = await screen.findByRole('dialog', { name: 'Add SAML provider' })
    expect(await axeViolations(baseElement)).toEqual([])

    await user.type(within(dialog).getByLabelText('Name'), 'Entra ID')
    await user.type(
      within(dialog).getByLabelText('Metadata URL'),
      'https://login.microsoftonline.com/tenant/federationmetadata.xml',
    )
    await user.click(within(dialog).getByRole('button', { name: 'Import from URL' }))
    expect(
      await within(dialog).findByText('The metadata was read. Review the values and save.'),
    ).toBeVisible()
    expect(within(dialog).getByLabelText('Identity provider entity ID')).toHaveValue(
      provider.idpEntityId,
    )
    expect(within(dialog).getByText(/CN=Microsoft Azure Federated SSO Certificate/)).toBeVisible()
    expect(within(dialog).getByLabelText('NameID format')).toHaveValue('emailAddress')
    expect(await axeViolations(baseElement)).toEqual([])

    await user.click(within(dialog).getByLabelText('Create accounts at first sign-in'))
    await user.click(
      within(dialog).getByLabelText('The identity provider verifies email addresses'),
    )
    await user.click(within(dialog).getByRole('button', { name: 'Add mapping' }))
    await user.type(within(dialog).getByLabelText('Group'), 'analysts')
    await user.selectOptions(within(dialog).getByLabelText('Role'), 'analyst')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))

    await waitFor(() => {
      expect(
        requests(fetchMock, 'POST').filter((r) => r.url.endsWith('/saml/providers')),
      ).toHaveLength(1)
    })
    const create = requests(fetchMock, 'POST').find((r) => r.url.endsWith('/saml/providers'))
    expect(await create?.json()).toMatchObject({
      name: 'Entra ID',
      idpEntityId: provider.idpEntityId,
      ssoUrl: provider.ssoUrl,
      certificates: [cert.pem],
      nameIdFormat: 'emailAddress',
      enabled: true,
      jitProvisioning: true,
      trustEmail: true,
      trustIdpMfa: false,
      allowPrivilegedLinking: false,
      groupRoleMappings: [{ group: 'analysts', role: 'analyst' }],
    })
  })

  it('shows a failed import as a fixed message and keeps the form', async () => {
    mockApi(
      handlers({
        'POST /api/v1/settings/saml/metadata/import': () =>
          jsonResponse({ ok: false, code: 'invalid_metadata', message: 'x' }),
      }),
    )
    await renderApp('/admin/saml')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add SAML provider' }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText('Or paste the metadata XML'), '<nope/>')
    await user.click(within(dialog).getByRole('button', { name: 'Import XML' }))
    expect(
      await within(dialog).findByText('That is not usable SAML identity provider metadata.'),
    ).toBeVisible()
    expect(within(dialog).getByLabelText('Identity provider entity ID')).toHaveValue('')
  })

  it('rotates a certificate: keeps the stored one, adds a pasted one, removes on request', async () => {
    const fetchMock = mockApi(
      handlers({
        [`PUT /api/v1/settings/saml/providers/${provider.id}`]: () => jsonResponse(provider),
      }),
    )
    await renderApp('/admin/saml')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Actions for Entra ID' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Edit' }))
    const dialog = await screen.findByRole('dialog', { name: 'Edit Entra ID' })
    const next = '-----BEGIN CERTIFICATE-----\nBBBB\n-----END CERTIFICATE-----'
    await user.click(within(dialog).getByLabelText('Add a certificate (PEM)'))
    await user.paste(next)
    await user.click(within(dialog).getByRole('button', { name: 'Add certificate' }))
    expect(within(dialog).getByText('New certificate (details after saving)')).toBeVisible()
    await user.click(within(dialog).getByRole('button', { name: /^Remove certificate CN=Micro/ }))
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PUT')).toHaveLength(1)
    })
    const body = (await requests(fetchMock, 'PUT')[0]?.json()) as { certificates: string[] }
    expect(body.certificates).toEqual([next])
  })

  it('does not offer Admin as the default role', async () => {
    mockApi(handlers())
    await renderApp('/admin/saml')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Add SAML provider' }))
    const dialog = await screen.findByRole('dialog')
    const select = within(dialog).getByLabelText('Role for new accounts')
    expect(within(select).queryByRole('option', { name: 'Admin' })).not.toBeInTheDocument()
  })

  it('deletes after confirmation', async () => {
    const fetchMock = mockApi(
      handlers({
        [`DELETE /api/v1/settings/saml/providers/${provider.id}`]: () =>
          new Response(null, { status: 204 }),
      }),
    )
    await renderApp('/admin/saml')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Actions for Entra ID' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Delete' }))
    const dialog = await screen.findByRole('dialog', { name: 'Delete Entra ID?' })
    await user.click(within(dialog).getByRole('button', { name: 'Delete' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'DELETE')).toHaveLength(1)
    })
  })

  it('explains a missing permission', async () => {
    mockApi({
      'GET /api/v1/settings/sso': () => problemResponse(403, 'Forbidden'),
      'GET /api/v1/settings/saml/providers': () => problemResponse(403, 'Forbidden'),
      'GET /api/v1/roles': () => jsonResponse({ roles }),
    })
    await renderApp('/admin/saml')
    expect(await screen.findByText(/settings\.manage/)).toBeVisible()
  })
})
