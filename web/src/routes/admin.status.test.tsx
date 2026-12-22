// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const status = {
  version: { version: '1.2.3', commit: 'abc', buildTime: 'unknown' },
  goVersion: 'go1.26',
  roles: 'web,worker',
  database: true,
  jobsRunning: true,
  mailConfigured: true,
  updateCheckEnabled: true,
  checks: [{ name: 'database', status: 'ok' }],
  alerts: [
    { code: 'job_failed', subject: 'extract.refresh', count: 2, last: '2026-12-16T11:00:00Z' },
    {
      code: 'job_failed',
      subject: 'catalog.sync',
      targetId: '0199b000-0000-7000-8000-000000000001',
      targetName: 'Webi Extract',
      count: 1,
      last: '2026-12-16T10:00:00Z',
    },
  ],
  time: '2026-12-16T12:00:00Z',
}

beforeEach(async () => {
  await changeLanguage('en')
})

describe('system status page', () => {
  it('shows the build and sends a test email', async () => {
    const calls: string[] = []
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = input instanceof Request ? input.url : String(input)
      calls.push(url)
      if (url.endsWith('/problems/dismiss'))
        return Promise.resolve(new Response(null, { status: 204 }))
      if (url.endsWith('/admin/mail/test'))
        return Promise.resolve(new Response(null, { status: 204 }))
      if (url.endsWith('/admin/diagnostics'))
        return Promise.resolve(
          jsonResponse({ generatedAt: '2026-12-16T12:00:00Z', status, settings: {} }),
        )
      if (url.endsWith('/admin/status')) return Promise.resolve(jsonResponse(status))
      return Promise.resolve(jsonResponse({ version: '1.2.3', commit: 'abc', buildTime: 'x' }))
    })
    const { container } = await renderApp('/admin/status')
    expect(await screen.findByText('1.2.3')).toBeInTheDocument()
    expect(screen.getByText('Refreshing it failed 2 times.')).toBeInTheDocument()
    expect(screen.getByText('Data source “Webi Extract”')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Sync again' })).toBeInTheDocument()
    expect(screen.getByRole('link', { name: 'Open-source licence notices' })).toHaveAttribute(
      'href',
      '/api/v1/notices',
    )
    expect(await axeViolations(container)).toEqual([])
    await userEvent.click(
      screen.getByRole('button', { name: 'Dismiss: Data source “Webi Extract”' }),
    )
    await vi.waitFor(() => {
      expect(calls.some((u) => u.endsWith('/admin/status/problems/dismiss'))).toBe(true)
    })
    const createUrl = vi.fn(() => 'blob:x')
    URL.createObjectURL = createUrl
    URL.revokeObjectURL = vi.fn()
    await userEvent.click(screen.getByRole('button', { name: 'Download diagnostics' }))
    await vi.waitFor(() => {
      expect(createUrl).toHaveBeenCalled()
    })
    await userEvent.type(screen.getByLabelText('Send to'), 'a@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send test email' }))
    expect(await screen.findByText('Test email sent to a@example.com')).toBeInTheDocument()
    expect(calls.some((u) => u.endsWith('/admin/mail/test'))).toBe(true)
  })
})
