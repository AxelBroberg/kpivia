// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import type { WorkspaceList } from '@/api/workspaces'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp } from '@/test/render'

const enabled: WorkspaceList = {
  enabled: true,
  workspaces: [
    {
      id: '00000000-0000-7000-8000-000000000001',
      name: 'Default',
      slug: 'default',
      users: 3,
      createdAt: '2026-12-01T10:00:00Z',
    },
    {
      id: '01940000-0000-7000-8000-0000000000a1',
      name: 'Acme',
      slug: 'acme',
      users: 0,
      createdAt: '2026-12-02T10:00:00Z',
    },
  ],
}

describe('workspaces admin page', () => {
  it('lists workspaces and offers create and move when isolation is on', async () => {
    mockApi({
      'GET /api/v1/workspaces': () => jsonResponse(enabled),
      'GET /api/v1/users': () => jsonResponse([]),
    })
    const { container } = await renderApp('/admin/workspaces')
    expect(await screen.findByRole('cell', { name: 'Acme' })).toBeInTheDocument()
    expect(screen.getByRole('cell', { name: /^Default/ })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Delete workspace Acme' })).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Delete workspace Default' })).toBeNull()
    expect(screen.getByRole('button', { name: 'Create workspace' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Move' })).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('explains how to turn isolation on and hides the forms when it is off', async () => {
    mockApi({
      'GET /api/v1/workspaces': () => jsonResponse({ ...enabled, enabled: false }),
    })
    await renderApp('/admin/workspaces')
    expect(await screen.findByText(/KPIVIA_WORKSPACES_ENABLED=true/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Create workspace' })).toBeNull()
  })

  it('shows a permission message without workspaces.manage', async () => {
    mockApi({
      'GET /api/v1/workspaces': () => problemResponse(403, 'Forbidden'),
    })
    await renderApp('/admin/workspaces')
    expect(await screen.findByText(/workspaces\.manage/)).toBeInTheDocument()
  })
})
