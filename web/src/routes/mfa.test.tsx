// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { MfaStatus } from '@/api/mfa'
import { axeViolations } from '@/test/axe'
import {
  jsonResponse,
  mockApi,
  problemResponse,
  renderApp,
  testSession,
  testUser,
} from '@/test/render'

const signedOut = () => problemResponse(401, 'Unauthorized', { code: 'unauthenticated' })
const setupDone = () => jsonResponse({ required: false, passwordMinLength: 12 })

const challenge = {
  mfaRequired: true,
  methods: ['totp', 'recovery'],
  challengeToken: 'challenge-token',
  expiresAt: '2026-12-15T10:05:00Z',
}

const status: MfaStatus = {
  policy: 'off',
  required: false,
  enrolmentRequired: false,
  totpEnabled: false,
  totpAvailable: true,
  passkeysAvailable: true,
  passkeyCount: 0,
  recoveryCodesRemaining: 0,
}

function requests(fetchMock: ReturnType<typeof mockApi>, method: string) {
  return fetchMock.mock.calls.map(([input]) => input as Request).filter((r) => r.method === method)
}

describe('second step of signing in', () => {
  const handlers = {
    'GET /api/v1/auth/session': signedOut,
    'GET /api/v1/auth/setup': setupDone,
    'POST /api/v1/auth/login': () => jsonResponse(challenge),
  }

  async function passwordStep() {
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))
    return user
  }

  it('asks for a code after the password and signs in with it', async () => {
    const fetchMock = mockApi({
      ...handlers,
      'POST /api/v1/auth/mfa/verify': () => jsonResponse({ ...testSession, authMethod: 'mfa' }),
    })
    const { router, container } = await renderApp('/login', { session: null })
    const user = await passwordStep()

    expect(await screen.findByRole('heading', { name: 'Two-step verification' })).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
    await user.type(screen.getByLabelText('Authentication code'), '123456')
    await user.click(screen.getByRole('button', { name: 'Verify' }))

    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/')
    })
    const verify = requests(fetchMock, 'POST').find((r) => r.url.endsWith('/auth/mfa/verify'))
    expect(await verify?.json()).toEqual({
      challengeToken: 'challenge-token',
      method: 'totp',
      code: '123456',
    })
  })

  it('shows one message for every failure and offers a recovery code', async () => {
    const fetchMock = mockApi({
      ...handlers,
      'POST /api/v1/auth/mfa/verify': () =>
        problemResponse(401, 'Unauthorized', { code: 'invalid_mfa' }),
    })
    await renderApp('/login', { session: null })
    const user = await passwordStep()

    await user.type(await screen.findByLabelText('Authentication code'), '000000')
    await user.click(screen.getByRole('button', { name: 'Verify' }))
    expect(await screen.findByRole('alert')).toHaveTextContent(
      /incorrect or the sign-in has expired/,
    )

    await user.click(screen.getByRole('button', { name: 'Use a recovery code' }))
    await user.type(screen.getByLabelText('Recovery code'), 'abcd-efgh-jkmn-pqrs')
    await user.click(screen.getByRole('button', { name: 'Verify' }))
    await waitFor(() => {
      const bodies = requests(fetchMock, 'POST').filter((r) => r.url.endsWith('/auth/mfa/verify'))
      expect(bodies).toHaveLength(2)
    })
    // Starting over returns to the password step.
    await user.click(screen.getByRole('button', { name: 'Start over' }))
    expect(await screen.findByRole('heading', { name: 'Sign in to Kpivia' })).toBeVisible()
  })
})

describe('security page', () => {
  it('sets up an authenticator app and shows the recovery codes once', async () => {
    let enrolled = false
    const fetchMock = mockApi({
      'GET /api/v1/auth/mfa': () =>
        jsonResponse({
          ...status,
          totpEnabled: enrolled,
          recoveryCodesRemaining: enrolled ? 10 : 0,
        }),
      'GET /api/v1/auth/passkeys': () => jsonResponse([]),
      'POST /api/v1/auth/mfa/totp/start': () =>
        jsonResponse({
          secret: 'JBSWY3DPEHPK3PXP',
          uri: 'otpauth://totp/Kpivia:ada@example.com?secret=JBSWY3DPEHPK3PXP&issuer=Kpivia',
        }),
      'POST /api/v1/auth/mfa/totp/confirm': () => {
        enrolled = true
        return jsonResponse({ recoveryCodes: ['AAAA-BBBB-CCCC-DDDD', 'EEEE-FFFF-GGGG-HHHH'] })
      },
      'GET /api/v1/auth/session': () => jsonResponse(testSession),
    })
    const { container } = await renderApp('/account/security')
    expect(await screen.findByRole('heading', { name: 'Authenticator app' })).toBeVisible()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Set up authenticator app' }))
    const dialog = await screen.findByRole('dialog', { name: 'Set up authenticator app' })
    expect(await within(dialog).findByText('JBSWY3DPEHPK3PXP')).toBeVisible()
    // The QR code is drawn client-side as inline SVG.
    expect(await within(dialog).findByRole('img', { name: /QR code/ })).toBeVisible()
    expect(await axeViolations(dialog)).toEqual([])

    await user.type(within(dialog).getByLabelText('Code from the app'), '123456')
    await user.click(within(dialog).getByRole('button', { name: 'Turn on' }))

    const codes = await screen.findByRole('dialog', { name: 'Save your recovery codes' })
    expect(within(codes).getByText('AAAA-BBBB-CCCC-DDDD')).toBeVisible()
    expect(await axeViolations(codes)).toEqual([])
    const confirm = requests(fetchMock, 'POST').find((r) => r.url.endsWith('/totp/confirm'))
    expect(await confirm?.json()).toEqual({ code: '123456' })

    await user.click(within(codes).getByRole('button', { name: 'I have saved my codes' }))
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).toBeNull()
    })
    expect(await screen.findByText('10 unused codes left')).toBeVisible()
  })

  it('asks for the password again before removing a second factor', async () => {
    let reauthenticated = false
    const fetchMock = mockApi({
      'GET /api/v1/auth/mfa': () =>
        jsonResponse({ ...status, totpEnabled: true, recoveryCodesRemaining: 3 }),
      'GET /api/v1/auth/passkeys': () => jsonResponse([]),
      'GET /api/v1/auth/session': () => jsonResponse(testSession),
      'DELETE /api/v1/auth/mfa/totp': () =>
        reauthenticated
          ? new Response(null, { status: 204 })
          : problemResponse(403, 'Forbidden', { code: 'reauth_required' }),
      'POST /api/v1/auth/reauthenticate': () => {
        reauthenticated = true
        return jsonResponse({ authenticatedAt: '2026-12-15T10:00:00Z' })
      },
    })
    await renderApp('/account/security')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Remove' }))

    const dialog = await screen.findByRole('dialog', { name: 'Confirm your password' })
    expect(await axeViolations(dialog)).toEqual([])
    await user.type(within(dialog).getByLabelText('Password'), 'correct horse battery staple')
    await user.click(within(dialog).getByRole('button', { name: 'Confirm' }))

    await waitFor(() => {
      expect(requests(fetchMock, 'DELETE')).toHaveLength(2)
    })
    expect(await screen.findByText('Authenticator app removed.')).toBeVisible()
  })

  it('lists passkeys and lets the user rename one', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/auth/mfa': () =>
        jsonResponse({ ...status, passkeyCount: 1, recoveryCodesRemaining: 10 }),
      'GET /api/v1/auth/passkeys': () =>
        jsonResponse([
          {
            id: '01940000-0000-7000-8000-0000000000aa',
            name: 'Work laptop',
            createdAt: '2026-12-01T00:00:00Z',
          },
        ]),
      'GET /api/v1/auth/session': () => jsonResponse(testSession),
      'PATCH /api/v1/auth/passkeys/01940000-0000-7000-8000-0000000000aa': () =>
        new Response(null, { status: 204 }),
    })
    const { container } = await renderApp('/account/security')
    expect(await screen.findByText('Work laptop')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Rename: Work laptop' }))
    const dialog = await screen.findByRole('dialog', { name: 'Rename passkey' })
    const name = within(dialog).getByLabelText('Name')
    await user.clear(name)
    await user.type(name, 'Home laptop')
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PATCH')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'PATCH')[0]?.json()).toEqual({ name: 'Home laptop' })
  })

  it('sends a user who must enrol to the security page, whatever they open', async () => {
    mockApi({
      'GET /api/v1/auth/mfa': () =>
        jsonResponse({ ...status, required: true, enrolmentRequired: true }),
      'GET /api/v1/auth/passkeys': () => jsonResponse([]),
    })
    const { router } = await renderApp('/dashboards', {
      session: { ...testSession, mfaEnrolmentRequired: true },
    })
    expect(await screen.findByText('Set up two-step verification to continue')).toBeVisible()
    expect(router.state.location.pathname).toBe('/account/security')
  })
})

describe('MFA policy and reset', () => {
  it('shows and saves the instance policy', async () => {
    let saved: unknown
    const fetchMock = mockApi({
      'GET /api/v1/settings/mfa': () => jsonResponse({ required: 'off' }),
      'PUT /api/v1/settings/mfa': async (r) => {
        saved = await r.json()
        return jsonResponse(saved)
      },
    })
    const { container } = await renderApp('/admin/security')
    const user = userEvent.setup()
    const privileged = await screen.findByRole('radio', { name: 'Required for administrators' })
    expect(await axeViolations(container)).toEqual([])
    expect(screen.getByRole('radio', { name: 'Optional' })).toBeChecked()
    await user.click(privileged)
    await user.click(screen.getByRole('button', { name: 'Save policy' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PUT')).toHaveLength(1)
    })
    expect(saved).toEqual({ required: 'privileged' })
  })

  it("lets an administrator reset a user's MFA after confirming", async () => {
    const grace = {
      ...testUser,
      id: '01936b2e-0000-7000-8000-000000000002',
      displayName: 'Grace Hopper',
      email: 'grace@example.com',
      mfaEnabled: true,
    }
    const fetchMock = mockApi({
      'GET /api/v1/users': () => jsonResponse([{ ...testUser, mfaEnabled: false }, grace]),
      [`DELETE /api/v1/users/${grace.id}/mfa`]: () => new Response(null, { status: 204 }),
    })
    await renderApp('/admin/users')
    const user = userEvent.setup()
    expect(await screen.findByText('MFA')).toBeVisible()
    await user.click(await screen.findByRole('button', { name: /Actions for Grace Hopper/ }))
    await user.click(await screen.findByRole('menuitem', { name: 'Reset two-step verification' }))
    const dialog = await screen.findByRole('dialog')
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Reset' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'DELETE')).toHaveLength(1)
    })
  })
})
