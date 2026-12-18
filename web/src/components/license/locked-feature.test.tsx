// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { ApiError } from '@/api/client'
import { isFeatureLocked } from '@/api/license'
import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse } from '@/test/render'

import { LockedFeature } from './locked-feature'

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

function mock(license: unknown) {
  vi.spyOn(globalThis, 'fetch').mockImplementation(() => Promise.resolve(jsonResponse(license)))
}

function view() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  return render(
    <QueryClientProvider client={client}>
      <LockedFeature feature="business_features" requiredPlan="business" featureName="Review flows">
        <p>The real feature</p>
      </LockedFeature>
    </QueryClientProvider>,
  )
}

beforeEach(async () => {
  await changeLanguage('en')
})

describe('locked feature', () => {
  it('shows an upgrade hint without a license', async () => {
    mock(community)
    const { container } = view()
    expect(await screen.findByText('Review flows is not included in your edition')).toBeVisible()
    expect(screen.getByText('It is part of the Business edition.')).toBeVisible()
    expect(screen.getByText(/KPIVIA_LICENSE_KEY/)).toBeVisible()
    expect(screen.queryByText('The real feature')).toBeNull()
    expect(await axeViolations(container)).toEqual([])
  })

  it('says so when the license has expired', async () => {
    mock({ ...community, status: 'expired' })
    view()
    expect(await screen.findByText(/grace period has ended/)).toBeVisible()
  })

  it('shows the feature when the license includes it', async () => {
    mock({ ...community, status: 'active', plan: 'business', features: ['business_features'] })
    const { container } = view()
    expect(await screen.findByText('The real feature')).toBeVisible()
    expect(screen.queryByText(/not included/)).toBeNull()
    expect(await axeViolations(container)).toEqual([])
  })

  it('warns during the grace period but keeps the feature', async () => {
    mock({
      ...community,
      status: 'grace',
      plan: 'business',
      features: ['business_features'],
      graceEnds: '2027-02-01T00:00:00Z',
    })
    const { container } = view()
    expect(await screen.findByText('The real feature')).toBeVisible()
    expect(screen.getByRole('status')).toHaveTextContent(/Paid features stop working on/)
    expect(await axeViolations(container)).toEqual([])
  })

  it('is translated to Swedish and accessible', async () => {
    await changeLanguage('sv')
    mock(community)
    const { container } = view()
    expect(await screen.findByText('Review flows ingår inte i din utgåva')).toBeVisible()
    expect(screen.getByText('Den ingår i Business-utgåvan.')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('shows nothing while the license loads', () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(() => new Promise(() => undefined))
    const { container } = view()
    expect(container).toBeEmptyDOMElement()
  })
})

describe('isFeatureLocked', () => {
  it('recognises the problem code of a gated endpoint', () => {
    const locked = new ApiError(403, {
      type: 'about:blank',
      title: 'Forbidden',
      status: 403,
      code: 'feature_locked',
    })
    expect(isFeatureLocked(locked)).toBe(true)
    expect(isFeatureLocked(new ApiError(403))).toBe(false)
    expect(isFeatureLocked(new Error('x'))).toBe(false)
  })
})
