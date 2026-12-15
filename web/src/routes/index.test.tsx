import { QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { createAppRouter, createQueryClient } from '@/router'

function renderAt(path: string) {
  const queryClient = createQueryClient()
  queryClient.setDefaultOptions({ queries: { retry: false } })
  const router = createAppRouter(queryClient, createMemoryHistory({ initialEntries: [path] }))
  render(
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  )
}

function jsonResponse(body: unknown, status = 200, contentType = 'application/json') {
  return new Response(JSON.stringify(body), { status, headers: { 'Content-Type': contentType } })
}

describe('home page', () => {
  it('shows the server version from /api/v1/version', async () => {
    const fetchMock = vi
      .spyOn(globalThis, 'fetch')
      .mockResolvedValue(
        jsonResponse({ version: '1.2.3', commit: 'abcdef1234567890', buildTime: 'unknown' }),
      )

    renderAt('/')

    expect(await screen.findByTestId('server-version')).toHaveTextContent('1.2.3')
    expect(screen.getByText(/commit abcdef123456\)/)).toBeInTheDocument()
    expect(screen.getByRole('heading', { level: 1, name: 'Welcome to Kpivia' })).toBeVisible()
    const request = fetchMock.mock.calls[0]?.[0]
    expect(request instanceof Request ? new URL(request.url).pathname : request).toBe(
      '/api/v1/version',
    )
  })

  it('shows the problem detail when the API fails', async () => {
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(
      jsonResponse(
        { type: 'about:blank', title: 'Service Unavailable', status: 503, detail: 'Maintenance' },
        503,
        'application/problem+json',
      ),
    )

    renderAt('/')

    expect(await screen.findByRole('alert')).toHaveTextContent('Maintenance')
  })
})
