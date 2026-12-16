// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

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

describe('session guard', () => {
  it('sends a signed-out visitor to sign in and back after signing in', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/auth/session': signedOut,
      'GET /api/v1/auth/setup': setupDone,
      'POST /api/v1/auth/login': () => jsonResponse(testSession),
    })
    const { router } = await renderApp('/dashboards?tab=mine', { session: null })

    expect(await screen.findByRole('heading', { name: 'Sign in to Kpivia' })).toBeVisible()
    expect(router.state.location.pathname).toBe('/login')

    const user = userEvent.setup()
    await user.type(screen.getByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    await waitFor(() => {
      expect(router.state.location.href).toBe('/dashboards?tab=mine')
    })
    const login = fetchMock.mock.calls
      .map(([input]) => input as Request)
      .find((r) => r.method === 'POST')
    expect(login).toBeDefined()
    expect(await login?.json()).toEqual({
      email: 'ada@example.com',
      password: 'correct horse battery staple',
    })
  })

  it('sends visitors to first-run setup when no user exists', async () => {
    mockApi({
      'GET /api/v1/auth/session': signedOut,
      'GET /api/v1/auth/setup': () => jsonResponse({ required: true, passwordMinLength: 14 }),
    })
    const { router } = await renderApp('/', { session: null })

    expect(await screen.findByRole('heading', { name: 'Set up Kpivia' })).toBeVisible()
    expect(router.state.location.pathname).toBe('/setup')
    expect(screen.getByText(/At least 14 characters/)).toBeVisible()
  })

  it('never redirects to another origin after signing in', async () => {
    mockApi({
      'GET /api/v1/auth/session': signedOut,
      'GET /api/v1/auth/setup': setupDone,
      'POST /api/v1/auth/login': () => jsonResponse(testSession),
    })
    const { router } = await renderApp('/login?redirect=%2F%2Fevil.example%2F', {
      session: null,
    })
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/')
    })
  })
})

describe('sign-in page', () => {
  it('explains wrong credentials and has no axe violations', async () => {
    mockApi({
      'GET /api/v1/auth/session': signedOut,
      'GET /api/v1/auth/setup': setupDone,
      'POST /api/v1/auth/login': () =>
        problemResponse(401, 'Unauthorized', { code: 'invalid_credentials' }),
    })
    const { container } = await renderApp('/login', { session: null })
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Email'), 'ada@example.com')
    await user.type(screen.getByLabelText('Password'), 'wrong password here')
    await user.click(screen.getByRole('button', { name: 'Sign in' }))

    expect(await screen.findByRole('alert')).toHaveTextContent('The email or password is incorrect')
  })

  it('shows the password with the toggle', async () => {
    mockApi({ 'GET /api/v1/auth/session': signedOut, 'GET /api/v1/auth/setup': setupDone })
    await renderApp('/login', { session: null })
    const input = await screen.findByLabelText('Password')
    expect(input).toHaveAttribute('type', 'password')
    await userEvent.setup().click(screen.getByRole('button', { name: 'Show password' }))
    expect(input).toHaveAttribute('type', 'text')
  })
})

describe('users page', () => {
  const invited = {
    ...testUser,
    id: '01936b2e-0000-7000-8000-000000000002',
    email: 'grace@example.com',
    displayName: 'Grace Hopper',
    status: 'invited' as const,
    hasPassword: false,
  }

  it('lists users and has no axe violations', async () => {
    mockApi({ 'GET /api/v1/users': () => jsonResponse([testUser, invited]) })
    const { container } = await renderApp('/admin/users')

    expect(await screen.findByRole('cell', { name: 'grace@example.com' })).toBeVisible()
    expect(screen.getByRole('cell', { name: /Ada Lovelace/ })).toBeVisible()
    expect(screen.getByText('Invited')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('invites a user with the CSRF token and shows the link once', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/users': () => jsonResponse([testUser]),
      'POST /api/v1/users': () =>
        jsonResponse(
          { user: invited, url: 'https://bi.example.com/invite#token=abc', emailed: false },
          201,
        ),
    })
    await renderApp('/admin/users')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Invite user' }))
    await user.type(screen.getByLabelText('Email'), 'grace@example.com')
    await user.type(screen.getByLabelText('Name'), 'Grace Hopper')
    await user.click(screen.getByRole('button', { name: 'Create invite' }))

    expect(await screen.findByDisplayValue('https://bi.example.com/invite#token=abc')).toBeVisible()
    const post = fetchMock.mock.calls
      .map(([input]) => input as Request)
      .find((r) => r.method === 'POST')
    expect(post?.headers.get('X-CSRF-Token')).toBe(testSession.csrfToken)
  })

  it('explains a missing permission', async () => {
    mockApi({ 'GET /api/v1/users': () => problemResponse(403, 'Forbidden') })
    await renderApp('/admin/users')
    expect(await screen.findByText(/users.read permission/)).toBeVisible()
  })
})
