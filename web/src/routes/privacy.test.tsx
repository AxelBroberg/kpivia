// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { PrivacyInventory } from '@/api/privacy'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const inventory: PrivacyInventory = {
  categories: [
    {
      key: 'account',
      name: 'Account',
      subjects: 'Users',
      fields: ['email address', 'display name'],
      where: ['users'],
      purpose: 'Signing people in.',
      legalBasis: 'Contract',
      retention: 'Until deleted.',
      export: true,
      erasure: 'Deleted.',
      records: 12,
    },
    {
      key: 'input',
      name: 'Input edits',
      subjects: 'Users',
      fields: ['user ID'],
      where: ['input_row_history'],
      purpose: 'History.',
      legalBasis: 'Legitimate interest',
      retention: 'Per table.',
      export: false,
      erasure: 'Kept.',
      records: -1,
    },
  ],
  retention: [
    {
      name: 'Audit events are deleted after',
      value: '365 days',
      setting: 'KPIVIA_AUDIT_RETENTION_DAYS',
    },
  ],
}

const users = [
  {
    id: '01940000-0000-7000-8000-0000000000c1',
    email: 'jane@example.test',
    displayName: 'Jane Doe',
    kind: 'user',
    status: 'active',
    roles: [],
    groups: [],
    createdAt: '2026-12-01T00:00:00Z',
    lastLoginAt: null,
    mfaEnabled: false,
  },
]

describe('privacy administration', () => {
  it('shows the inventory, retention and downloads, and has no axe violations', async () => {
    mockApi({
      'GET /api/v1/privacy/inventory': () => jsonResponse(inventory),
      'GET /api/v1/users': () => jsonResponse(users),
    })
    const { container } = await renderApp('/admin/privacy')
    expect(await screen.findByText('Account')).toBeVisible()
    expect(screen.getByText('Included in the data export')).toBeVisible()
    expect(screen.getByText('Not in the data export')).toBeVisible()
    expect(screen.getByText('KPIVIA_AUDIT_RETENTION_DAYS')).toBeVisible()
    expect(screen.getByRole('link', { name: /RoPA draft/ })).toHaveAttribute(
      'href',
      '/api/v1/privacy/templates/ropa',
    )
    expect(await axeViolations(container)).toEqual([])
  })

  it('exports a person and erases them only after the email is typed', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/privacy/inventory': () => jsonResponse(inventory),
      'GET /api/v1/users': () => jsonResponse(users),
      'POST /api/v1/users/01940000-0000-7000-8000-0000000000c1/erasure': () =>
        jsonResponse({ auditEventsPseudonymised: 4, queriesDeleted: 2, recipientsDeleted: 0 }),
    })
    await renderApp('/admin/privacy')
    const user = userEvent.setup()
    await user.selectOptions(
      await screen.findByLabelText('Person'),
      '01940000-0000-7000-8000-0000000000c1',
    )
    expect(screen.getByRole('link', { name: 'Export data' })).toHaveAttribute(
      'href',
      '/api/v1/users/01940000-0000-7000-8000-0000000000c1/data-export',
    )
    await user.click(screen.getByRole('button', { name: 'Erase…' }))
    const dialog = await screen.findByRole('dialog')
    const submit = within(dialog).getByRole('button', { name: 'Erase permanently' })
    expect(submit).toBeDisabled()
    await user.type(within(dialog).getByLabelText(/Type the email address/), 'jane@example.test')
    expect(submit).toBeEnabled()
    await user.click(submit)
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([r]) => (r as Request).url.endsWith('/erasure'))).toBe(true)
    })
    const req = fetchMock.mock.calls
      .map(([r]) => r as Request)
      .find((r) => r.url.endsWith('/erasure'))
    expect(await req?.json()).toEqual({ confirmEmail: 'jane@example.test' })
  })

  it('explains a missing permission', async () => {
    mockApi({
      'GET /api/v1/privacy/inventory': () => problemResponse(403, 'forbidden'),
      'GET /api/v1/users': () => problemResponse(403, 'forbidden'),
    })
    await renderApp('/admin/privacy')
    expect(await screen.findByText(/privacy\.manage/)).toBeVisible()
  })
})
