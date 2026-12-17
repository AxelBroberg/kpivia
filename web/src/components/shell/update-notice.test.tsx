// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const base = {
  enabled: true,
  currentVersion: '1.0.0',
  latestVersion: '1.1.0',
  updateAvailable: true,
  security: false,
  releaseUrl: 'https://github.com/AxelBroberg/kpivia/releases/tag/v1.1.0',
  notes: 'Fixes',
  error: '',
}

function mock(update: unknown, status = 200) {
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
    const url = input instanceof Request ? input.url : String(input)
    if (url.endsWith('/api/v1/admin/update')) {
      return Promise.resolve(jsonResponse(update, status))
    }
    if (url.endsWith('/api/v1/permissions/mine')) {
      return Promise.resolve(
        jsonResponse({ permissions: [{ key: 'settings.manage', description: 'settings' }] }),
      )
    }
    return Promise.resolve(jsonResponse({ version: '1.0.0', commit: 'abc', buildTime: 'unknown' }))
  })
}

beforeEach(async () => {
  localStorage.clear()
  await changeLanguage('en')
})

describe('update notice', () => {
  it('shows an available update with upgrade steps', async () => {
    mock(base)
    const { container } = await renderApp('/')
    expect(await screen.findByText(/Kpivia 1\.1\.0 is available/)).toBeInTheDocument()
    expect(screen.getByText('How to upgrade')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
  })

  it('cannot dismiss a security update', async () => {
    mock({ ...base, security: true })
    await renderApp('/')
    expect(await screen.findByText(/Security update: Kpivia 1\.1\.0/)).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /Dismiss/ })).toBeNull()
  })

  it('shows nothing without permission', async () => {
    mock({ type: 'about:blank', title: 'Forbidden', status: 403 }, 403)
    await renderApp('/')
    await screen.findByText('Welcome to Kpivia')
    expect(screen.queryByText(/is available/)).toBeNull()
  })
})
