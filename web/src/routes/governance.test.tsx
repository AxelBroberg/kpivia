// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, within } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import type { AccessReview, UsageReport } from '@/api/governance'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const usage: UsageReport = {
  since: '2026-11-18T00:00:00Z',
  until: '2026-12-17T12:00:00Z',
  days: 30,
  staleDays: 180,
  users: {
    total: 5,
    active: 4,
    disabled: 1,
    invited: 0,
    serviceAccounts: 0,
    activeInPeriod: 3,
    neverSignedIn: 1,
  },
  daily: [
    { day: '2026-12-15', queries: 4, failures: 1 },
    { day: '2026-12-16', queries: 0, failures: 0 },
  ],
  totalQueries: 4,
  totalFailures: 1,
  distinctQueriers: 2,
  topQueriers: [{ principal: 'u1', displayName: 'Ada Lovelace', queries: 4 }],
  content: [{ kind: 'dashboard', count: 3, stale: 1 }],
  staleItems: [
    {
      id: '01940000-0000-7000-8000-0000000000a1',
      kind: 'dashboard',
      name: 'Old sales',
      updatedAt: '2025-01-01T00:00:00Z',
      updatedBy: 'u1',
    },
  ],
  staleItemsTotal: 1,
}

const review: AccessReview = {
  generatedAt: '2026-12-17T12:00:00Z',
  inactiveDays: 90,
  flagged: 1,
  entries: [
    {
      userId: '01940000-0000-7000-8000-0000000000b1',
      email: 'admin@example.test',
      displayName: 'Root Admin',
      kind: 'user',
      status: 'active',
      lastLoginAt: null,
      mfa: false,
      roles: ['admin'],
      groups: [],
      groupRoles: [],
      resourceGrants: 0,
      flags: ['never_signed_in', 'admin_without_mfa'],
    },
    {
      userId: '01940000-0000-7000-8000-0000000000b2',
      email: 'v@example.test',
      displayName: 'Vera Viewer',
      kind: 'user',
      status: 'active',
      lastLoginAt: '2026-12-16T09:00:00Z',
      mfa: true,
      roles: [],
      groups: ['Finance'],
      groupRoles: ['viewer'],
      resourceGrants: 2,
      flags: [],
    },
  ],
}

describe('usage and access review', () => {
  it('shows usage, stale content and the access review, and has no axe violations', async () => {
    mockApi({
      'GET /api/v1/governance/usage': () => jsonResponse(usage),
      'GET /api/v1/governance/access-review': () => jsonResponse(review),
    })
    const { container } = await renderApp('/admin/governance')
    expect(await screen.findByText('Old sales')).toBeVisible()
    expect(screen.getByText('Ada Lovelace')).toBeVisible()
    expect(await screen.findByText('1 account needs attention')).toBeVisible()
    const row = screen.getByRole('row', { name: /Root Admin/ })
    expect(within(row).getByText('Never signed in')).toBeVisible()
    expect(within(row).getByText('Admin without two-step')).toBeVisible()
    expect(screen.getByText('viewer (via group)')).toBeVisible()
    expect(screen.getByRole('link', { name: 'Download CSV' })).toHaveAttribute(
      'href',
      '/api/v1/governance/access-review.csv?inactiveDays=90',
    )
    expect(await axeViolations(container)).toEqual([])
  })

  it('explains a missing permission', async () => {
    mockApi({
      'GET /api/v1/governance/usage': () => problemResponse(403, 'forbidden'),
      'GET /api/v1/governance/access-review': () => problemResponse(403, 'forbidden'),
    })
    await renderApp('/admin/governance')
    expect((await screen.findAllByText(/governance\.read/)).length).toBeGreaterThan(0)
  })
})
