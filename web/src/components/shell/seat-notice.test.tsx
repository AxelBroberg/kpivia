// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const base = {
  named: 10,
  viewers: 4,
  namedLimit: 10,
  viewerLimit: 5,
  windowDays: 30,
  enforced: true,
  atLimit: true,
  overLimit: false,
  blocking: false,
}

function mock(seats: unknown, status = 200, permissions = ['settings.manage']) {
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
    const url = input instanceof Request ? input.url : String(input)
    if (url.endsWith('/api/v1/admin/license/seats'))
      return Promise.resolve(jsonResponse(seats, status))
    if (url.endsWith('/api/v1/permissions/mine')) {
      return Promise.resolve(
        jsonResponse({ permissions: permissions.map((key) => ({ key, description: key })) }),
      )
    }
    return Promise.resolve(jsonResponse({ version: '1.0.0', commit: 'abc', buildTime: 'unknown' }))
  })
}

beforeEach(async () => {
  await changeLanguage('en')
})

describe('seat notice', () => {
  it('warns administrators when all seats are used', async () => {
    mock(base)
    const { container } = await renderApp('/')
    expect(
      await screen.findByText(/seats are fully used: 10 full users and 4 viewers/),
    ).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('names the end of the courtesy period when over the seats', async () => {
    mock({ ...base, named: 12, overLimit: true, courtesyEnds: '2027-01-05T12:00:00Z' })
    await renderApp('/')
    expect(await screen.findByText(/Until January 5, 2027 nothing changes/)).toBeInTheDocument()
  })

  it('says new people cannot be activated once blocking', async () => {
    mock({ ...base, named: 12, overLimit: true, blocking: true })
    await renderApp('/')
    expect(await screen.findByText(/courtesy period has ended/)).toBeInTheDocument()
  })

  it('shows nothing below the limit', async () => {
    mock({ ...base, atLimit: false, named: 3 })
    await renderApp('/')
    await screen.findByRole('main')
    expect(screen.queryByText(/license seats/i)).toBeNull()
  })

  it('shows nothing without permission', async () => {
    mock({ type: 'about:blank', title: 'Forbidden', status: 403 }, 403, [])
    await renderApp('/')
    await screen.findByRole('main')
    expect(screen.queryByText(/license seats/i)).toBeNull()
  })
})
