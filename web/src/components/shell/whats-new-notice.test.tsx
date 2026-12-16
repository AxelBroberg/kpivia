// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { jsonResponse, renderApp } from '@/test/render'

function mockVersion(version: string) {
  vi.spyOn(globalThis, 'fetch').mockImplementation(() =>
    Promise.resolve(jsonResponse({ version, commit: 'abc', buildTime: 'x' })),
  )
}

beforeEach(async () => {
  localStorage.clear()
  await changeLanguage('en')
})

describe("what's new notice", () => {
  it('stays quiet on a first visit and records the version', async () => {
    mockVersion('1.2.0')
    await renderApp('/')
    await screen.findByText('Welcome to Kpivia')
    expect(screen.queryByText(/was updated to/)).toBeNull()
    await waitFor(() => {
      expect(localStorage.getItem('kpivia-seen-version')).toBe('1.2.0')
    })
  })

  it('shows after an upgrade and can be dismissed', async () => {
    localStorage.setItem('kpivia-seen-version', '1.1.0')
    mockVersion('1.2.0')
    await renderApp('/')
    expect(await screen.findByText('Kpivia was updated to 1.2.0.')).toBeInTheDocument()
    expect(screen.getByRole('link', { name: "See what's new" })).toHaveAttribute(
      'href',
      'https://github.com/AxelBroberg/kpivia/releases/tag/v1.2.0',
    )
    await userEvent.click(screen.getByRole('button', { name: 'Dismiss' }))
    expect(screen.queryByText(/was updated to/)).toBeNull()
    expect(localStorage.getItem('kpivia-seen-version')).toBe('1.2.0')
  })

  it('never shows for development builds', async () => {
    localStorage.setItem('kpivia-seen-version', '1.1.0')
    mockVersion('dev')
    await renderApp('/')
    await screen.findByText('Welcome to Kpivia')
    expect(screen.queryByText(/was updated to/)).toBeNull()
  })
})
