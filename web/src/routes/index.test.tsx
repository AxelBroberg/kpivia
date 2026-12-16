// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { jsonResponse, renderApp } from '@/test/render'

describe('home page', () => {
  it('shows the server version from /api/v1/version', async () => {
    const fetchMock = vi.spyOn(globalThis, 'fetch').mockImplementation(() =>
      // A fresh response per call: the shell also asks for the help settings.
      Promise.resolve(
        jsonResponse({ version: '1.2.3', commit: 'abcdef1234567890', buildTime: 'unknown' }),
      ),
    )

    await renderApp('/')

    expect(await screen.findByTestId('server-version')).toHaveTextContent('1.2.3')
    expect(screen.getByText(/commit abcdef123456\)/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1, name: 'Welcome to Kpivia' })).toBeVisible()
    const paths = fetchMock.mock.calls.map(([request]) =>
      request instanceof Request ? new URL(request.url).pathname : request,
    )
    expect(paths).toContain('/api/v1/version')
  })

  it('shows the problem detail when the API fails', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation(() =>
      Promise.resolve(
        jsonResponse(
          { type: 'about:blank', title: 'Service Unavailable', status: 503, detail: 'Maintenance' },
          503,
          'application/problem+json',
        ),
      ),
    )

    await renderApp('/')

    expect(await screen.findByRole('alert')).toHaveTextContent('Maintenance')
  })
})
