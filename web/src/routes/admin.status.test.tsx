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
      if (url.endsWith('/admin/mail/test'))
        return Promise.resolve(new Response(null, { status: 204 }))
      if (url.endsWith('/admin/status')) return Promise.resolve(jsonResponse(status))
      return Promise.resolve(jsonResponse({ version: '1.2.3', commit: 'abc', buildTime: 'x' }))
    })
    const { container } = await renderApp('/admin/status')
    expect(await screen.findByText('1.2.3')).toBeInTheDocument()
    expect(await axeViolations(container)).toEqual([])
    await userEvent.type(screen.getByLabelText('Send to'), 'a@example.com')
    await userEvent.click(screen.getByRole('button', { name: 'Send test email' }))
    expect(await screen.findByText('Test email sent to a@example.com')).toBeInTheDocument()
    expect(calls.some((u) => u.endsWith('/admin/mail/test'))).toBe(true)
  })
})
