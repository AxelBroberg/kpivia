// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const licensed = {
  status: 'active',
  plan: 'business',
  reason: '',
  licenseId: 'lic-1',
  company: 'Acme AB',
  seats: 10,
  viewerSeats: 5,
  features: ['business_features'],
  notBefore: '2026-12-01T00:00:00Z',
  expires: '2027-12-01T00:00:00Z',
  graceEnds: '2027-12-31T00:00:00Z',
}

const community = {
  status: 'community',
  plan: 'community',
  reason: '',
  licenseId: '',
  company: '',
  seats: 0,
  viewerSeats: 0,
  features: [],
}

const seats = {
  named: 8,
  viewers: 6,
  namedLimit: 10,
  viewerLimit: 5,
  windowDays: 30,
  enforced: true,
  atLimit: true,
  overLimit: true,
  blocking: false,
  overSince: '2026-12-10T00:00:00Z',
  courtesyEnds: '2026-12-24T00:00:00Z',
}

const view = (license: unknown, source = 'uploaded', canReplace = true) => ({
  license,
  instanceId: '0194aaaa-0000-7000-8000-000000000001',
  source,
  canReplace,
})

beforeEach(async () => {
  await changeLanguage('en')
})

describe('license admin page', () => {
  it('shows plan, expiry, instance id and seats used against the limit', async () => {
    mockApi({
      'GET /api/v1/admin/license': () => jsonResponse(view(licensed)),
      'GET /api/v1/admin/license/seats': () => jsonResponse(seats),
    })
    const { container } = await renderApp('/admin/license')
    expect(await screen.findByText('Business')).toBeInTheDocument()
    expect(screen.getByText('Active')).toBeInTheDocument()
    expect(screen.getByText('Acme AB')).toBeInTheDocument()
    expect(screen.getByText('0194aaaa-0000-7000-8000-000000000001')).toBeInTheDocument()
    expect(screen.getByText('December 1, 2027')).toBeInTheDocument()
    expect(await screen.findByText('8 of 10')).toBeInTheDocument()
    expect(screen.getByText('6 of 5')).toBeInTheDocument()
    expect(screen.getByText(/Until December 24, 2026 nothing changes/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Download report' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Replace key' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('uploads a key without a restart and shows the new license', async () => {
    let current: unknown = view(community, 'none')
    let body: unknown
    mockApi({
      'GET /api/v1/admin/license': () => jsonResponse(current),
      'GET /api/v1/admin/license/seats': () =>
        jsonResponse({ ...seats, atLimit: false, overLimit: false, named: 1, viewers: 0 }),
      'PUT /api/v1/admin/license': async (request) => {
        body = await request.json()
        current = view(licensed)
        return jsonResponse(current)
      },
    })
    const user = userEvent.setup()
    await renderApp('/admin/license')
    expect(await screen.findByText('Community, no license key')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Remove key' })).toBeNull()
    await user.type(screen.getByLabelText('License key'), 'aaa.bbb.ccc')
    await user.click(screen.getByRole('button', { name: 'Activate key' }))
    expect(await screen.findByText('Acme AB')).toBeInTheDocument()
    expect(body).toEqual({ key: 'aaa.bbb.ccc' })
    expect(screen.getByRole('button', { name: 'Replace key' })).toBeInTheDocument()
  })

  it('shows why a key was refused', async () => {
    mockApi({
      'GET /api/v1/admin/license': () => jsonResponse(view(community, 'none')),
      'GET /api/v1/admin/license/seats': () => jsonResponse({ ...seats, enforced: false }),
      'PUT /api/v1/admin/license': () =>
        problemResponse(422, 'Unprocessable', {
          code: 'invalid_license_key',
          detail: 'This license key cannot be used: the signature does not match.',
        }),
    })
    const user = userEvent.setup()
    await renderApp('/admin/license')
    await user.type(await screen.findByLabelText('License key'), 'bad')
    await user.click(screen.getByRole('button', { name: 'Activate key' }))
    expect(await screen.findByText(/the signature does not match/)).toBeInTheDocument()
  })

  it('asks before removing an uploaded key', async () => {
    let removed = false
    mockApi({
      'GET /api/v1/admin/license': () => jsonResponse(view(removed ? community : licensed)),
      'GET /api/v1/admin/license/seats': () => jsonResponse({ ...seats, overLimit: false }),
      'DELETE /api/v1/admin/license': () => {
        removed = true
        return jsonResponse(view(community, 'none'))
      },
    })
    const user = userEvent.setup()
    await renderApp('/admin/license')
    await user.click(await screen.findByRole('button', { name: 'Remove key' }))
    expect(screen.getByText(/Remove the uploaded key\?/)).toBeInTheDocument()
    expect(removed).toBe(false)
    await user.click(screen.getByRole('button', { name: 'Remove key', description: '' }))
    expect(await screen.findByText('Community, no license key')).toBeInTheDocument()
  })

  it('does not offer an upload when the environment sets the key', async () => {
    mockApi({
      'GET /api/v1/admin/license': () => jsonResponse(view(licensed, 'environment', false)),
      'GET /api/v1/admin/license/seats': () =>
        jsonResponse({ ...seats, atLimit: false, overLimit: false }),
    })
    const { container } = await renderApp('/admin/license')
    expect(await screen.findByText(/set by the server environment/)).toBeInTheDocument()
    expect(screen.queryByLabelText('License key')).toBeNull()
    expect(await axeViolations(container)).toEqual([])
  })

  it('shows the grace period and an invalid key', async () => {
    mockApi({
      'GET /api/v1/admin/license': () =>
        jsonResponse(view({ ...licensed, status: 'grace', graceEnds: '2026-12-30T00:00:00Z' })),
      'GET /api/v1/admin/license/seats': () =>
        jsonResponse({ ...seats, atLimit: false, overLimit: false }),
    })
    await renderApp('/admin/license')
    expect(
      await screen.findByText(/Paid features stop working on December 30, 2026/),
    ).toBeInTheDocument()
  })

  it('shows a permission message without settings.manage', async () => {
    mockApi({ 'GET /api/v1/admin/license': () => problemResponse(403, 'Forbidden') })
    await renderApp('/admin/license')
    expect(await screen.findByText(/settings\.manage/)).toBeInTheDocument()
  })
})
