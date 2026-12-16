// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

function status(setup: Record<string, boolean>) {
  return {
    version: { version: '1.0.0', commit: 'abc', buildTime: 'x' },
    goVersion: 'go1.26',
    roles: 'web',
    database: true,
    jobsRunning: true,
    mailConfigured: true,
    updateCheckEnabled: true,
    checks: [],
    time: '2026-12-16T12:00:00Z',
    alerts: [],
    setup,
  }
}

function mock(setup: Record<string, boolean>) {
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
    const url = input instanceof Request ? input.url : String(input)
    if (url.endsWith('/admin/status')) return Promise.resolve(jsonResponse(status(setup)))
    return Promise.resolve(jsonResponse({ version: '1.0.0', commit: 'abc', buildTime: 'x' }))
  })
}

beforeEach(async () => {
  await changeLanguage('en')
})

describe('first-run checklist', () => {
  it('lists open steps on the admin home', async () => {
    mock({ publicUrl: true, mail: false, dataSource: false, dashboard: false })
    const { container } = await renderApp('/admin')
    expect(await screen.findByText('Finish setting up Kpivia')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Connect a data source' })).toHaveAttribute(
      'href',
      '/data-sources',
    )
    expect(screen.getByText('Set the public URL')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('disappears when everything is done', async () => {
    mock({ publicUrl: true, mail: true, dataSource: true, dashboard: true })
    await renderApp('/admin')
    await screen.findByText('Users')
    expect(screen.queryByText('Finish setting up Kpivia')).toBeNull()
  })
})
