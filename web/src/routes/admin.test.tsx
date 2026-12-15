import { screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it } from 'vitest'

import type { AuditEvent, Group, Role } from '@/api/access'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, problemResponse, renderApp, testUser } from '@/test/render'

const permissions = [
  { key: 'content.read', description: 'View content shared with you.' },
  { key: 'datasources.manage', description: 'Add and change data sources.' },
]

const roles: Role[] = [
  {
    id: '01940000-0000-7000-8000-000000000001',
    key: 'admin',
    name: 'Admin',
    description: 'Everything.',
    builtIn: true,
    permissions: ['content.read', 'datasources.manage'],
  },
  {
    id: '01940000-0000-7000-8000-0000000000aa',
    key: 'steward',
    name: 'Data steward',
    description: '',
    builtIn: false,
    permissions: ['datasources.manage'],
  },
]

const finance: Group = {
  id: '01940000-0000-7000-8000-0000000000bb',
  name: 'Finance',
  description: 'Money people',
  memberCount: 1,
}

const event: AuditEvent = {
  seq: 7,
  id: '01940000-0000-7000-8000-0000000000cc',
  occurredAt: '2026-12-15T10:00:00Z',
  actor: { type: 'user', id: testUser.id, name: 'Ada Lovelace' },
  action: 'role.assign',
  target: { type: 'user', id: testUser.id },
  outcome: 'success',
  details: { role: 'admin' },
  prevHash: '00',
  hash: '11',
}

function requests(fetchMock: ReturnType<typeof mockApi>, method: string) {
  return fetchMock.mock.calls.map(([input]) => input as Request).filter((r) => r.method === method)
}

describe('admin overview', () => {
  it('links to every admin area', async () => {
    const { container } = await renderApp('/admin')
    for (const name of [/Users/, /Roles/, /Groups/, /Audit log/, /Instance settings/]) {
      expect(await screen.findByRole('link', { name })).toBeVisible()
    }
    expect(await axeViolations(container)).toEqual([])
  })
})

describe('roles page', () => {
  it('lists roles and has no axe violations', async () => {
    mockApi({ 'GET /api/v1/roles': () => jsonResponse({ roles }) })
    const { container } = await renderApp('/admin/roles')
    expect(await screen.findByText('Data steward')).toBeVisible()
    expect(screen.getByText('Built-in')).toBeVisible()
    expect(screen.getByText('2 permissions')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('creates a custom role with the chosen permissions', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/roles': () => jsonResponse({ roles }),
      'GET /api/v1/permissions': () => jsonResponse({ permissions }),
      'POST /api/v1/roles': () => jsonResponse(roles[1], 201),
    })
    await renderApp('/admin/roles')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'New role' }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText('Key'), 'steward')
    await user.type(within(dialog).getByLabelText('Name'), 'Data steward')
    await user.click(await within(dialog).findByLabelText('datasources.manage'))
    expect(await axeViolations(dialog)).toEqual([])
    await user.click(within(dialog).getByRole('button', { name: 'Save' }))

    await waitFor(() => {
      expect(requests(fetchMock, 'POST')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'POST')[0]?.json()).toEqual({
      key: 'steward',
      name: 'Data steward',
      description: '',
      permissions: ['datasources.manage'],
    })
  })

  it('shows and assigns holders, explaining the last-admin rule', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/roles': () => jsonResponse({ roles }),
      'GET /api/v1/users': () => jsonResponse([testUser]),
      'GET /api/v1/groups': () => jsonResponse({ groups: [finance] }),
      'GET /api/v1/roles/admin/assignments': () =>
        jsonResponse({ principals: [{ type: 'user', id: testUser.id }] }),
      'POST /api/v1/roles/admin/assignments': () => new Response(null, { status: 204 }),
      [`DELETE /api/v1/roles/admin/assignments/user/${testUser.id}`]: () =>
        problemResponse(409, 'Conflict'),
    })
    await renderApp('/admin/roles')
    const user = userEvent.setup()
    await user.click(await screen.findByRole('button', { name: 'Actions for Admin' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Holders' }))
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByText(/Ada Lovelace/)).toBeVisible()

    await user.selectOptions(within(dialog).getByLabelText('Assign to'), 'Finance')
    await user.click(within(dialog).getByRole('button', { name: 'Assign' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'POST')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'POST')[0]?.json()).toEqual({ type: 'group', id: finance.id })

    await user.click(within(dialog).getByRole('button', { name: /Remove: Ada Lovelace/ }))
    expect(await screen.findByText(/must keep the Admin role/)).toBeVisible()
  })
})

describe('groups page', () => {
  it('lists groups, adds a member and has no axe violations', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/groups': () => jsonResponse({ groups: [finance] }),
      'GET /api/v1/users': () => jsonResponse([testUser]),
      [`GET /api/v1/groups/${finance.id}/members`]: () => jsonResponse({ userIds: [] }),
      [`PUT /api/v1/groups/${finance.id}/members/${testUser.id}`]: () =>
        new Response(null, { status: 204 }),
    })
    const { container } = await renderApp('/admin/groups')
    expect(await screen.findByText('Finance')).toBeVisible()
    expect(screen.getByText('1 member')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'Actions for Finance' }))
    await user.click(await screen.findByRole('menuitem', { name: 'Members' }))
    const dialog = await screen.findByRole('dialog')
    expect(await within(dialog).findByText('No members yet.')).toBeVisible()
    await user.selectOptions(within(dialog).getByLabelText('Add member'), testUser.id)
    await user.click(within(dialog).getByRole('button', { name: 'Add member' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'PUT')).toHaveLength(1)
    })
  })

  it('creates a group', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/groups': () => jsonResponse({ groups: [] }),
      'POST /api/v1/groups': () => jsonResponse({ ...finance, memberCount: 0 }, 201),
    })
    await renderApp('/admin/groups')
    expect(await screen.findByText('No groups yet.')).toBeVisible()
    const user = userEvent.setup()
    await user.click(screen.getByRole('button', { name: 'New group' }))
    const dialog = await screen.findByRole('dialog')
    await user.type(within(dialog).getByLabelText('Name'), 'Finance')
    await user.click(within(dialog).getByRole('button', { name: 'New group' }))
    await waitFor(() => {
      expect(requests(fetchMock, 'POST')).toHaveLength(1)
    })
    expect(await requests(fetchMock, 'POST')[0]?.json()).toEqual({
      name: 'Finance',
      description: '',
    })
  })
})

describe('audit page', () => {
  it('lists events, filters, verifies and has no axe violations', async () => {
    const fetchMock = mockApi({
      'GET /api/v1/audit/events': () => jsonResponse({ events: [event] }),
      'GET /api/v1/audit/verification': () =>
        jsonResponse({
          ok: true,
          events: 7,
          pseudonymised: 0,
          headSeq: 7,
          headHash: '11',
          problemCount: 0,
          problems: [],
        }),
    })
    const { container } = await renderApp('/admin/audit')
    expect(await screen.findByText('role.assign')).toBeVisible()
    expect(within(screen.getByRole('table')).getByText('Success')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])

    const user = userEvent.setup()
    await user.type(screen.getByLabelText('Action'), 'auth.')
    await user.selectOptions(screen.getByLabelText('Outcome'), 'denied')
    await user.click(screen.getByRole('button', { name: 'Apply' }))
    await waitFor(() => {
      const last = requests(fetchMock, 'GET').at(-1)
      expect(last && new URL(last.url).searchParams.get('outcome')).toBe('denied')
    })
    const last = requests(fetchMock, 'GET').at(-1)
    expect(new URL(last?.url ?? '').searchParams.get('action')).toBe('auth.')

    await user.click(screen.getByRole('button', { name: 'Verify integrity' }))
    expect(await screen.findByText(/intact: 7 events checked/)).toBeVisible()
  })

  it('explains a missing permission', async () => {
    mockApi({ 'GET /api/v1/audit/events': () => problemResponse(403, 'Forbidden') })
    await renderApp('/admin/audit')
    expect(await screen.findByText(/audit.read permission/)).toBeVisible()
  })
})

describe('instance settings page', () => {
  it('lists settings by section without axe violations', async () => {
    mockApi({
      'GET /api/v1/settings': () =>
        jsonResponse({
          items: [
            { section: 'security', key: 'KPIVIA_AUTH_SESSION_MAX_AGE', value: '12h0m0s' },
            { section: 'delivery', key: 'KPIVIA_SMTP_PASSWORD', value: 'set' },
            { section: 'delivery', key: 'KPIVIA_SMTP_HOST', value: '' },
          ],
        }),
    })
    const { container } = await renderApp('/admin/settings')
    expect(await screen.findByText('KPIVIA_AUTH_SESSION_MAX_AGE')).toBeVisible()
    expect(screen.getByText('12h0m0s')).toBeVisible()
    expect(screen.getByRole('heading', { name: 'Security' })).toBeVisible()
    expect(screen.getByText('not set')).toBeVisible()
    expect(await axeViolations(container)).toEqual([])
  })

  it('explains missing permission', async () => {
    mockApi({ 'GET /api/v1/settings': () => problemResponse(403, 'Forbidden') })
    await renderApp('/admin/settings')
    expect(await screen.findByText(/settings\.manage/)).toBeVisible()
  })
})
