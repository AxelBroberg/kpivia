// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const id = '0190f2f0-0000-7000-8000-0000000000e1'
const item = {
  id,
  kind: 'report',
  collectionId: null,
  name: 'Customer statement',
  description: '',
  version: 2,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-02-01T00:00:00Z',
}
const report = {
  ...item,
  definition: {
    schemaVersion: 1,
    page: {
      size: 'A4',
      orientation: 'portrait',
      margins: { top: 15, right: 15, bottom: 15, left: 15 },
    },
    parameters: [{ name: 'year', type: 'number' }],
    datasets: [
      {
        name: 'main',
        query: { dimensions: [{ field: 'orders.customer' }], measures: ['orders.total'] },
      },
    ],
    groups: [],
    bands: [
      {
        id: 'detail',
        type: 'detail',
        height: 8,
        elements: [{ type: 'field', field: 'orders.customer', x: 10, y: 1, w: 40, h: 5 }],
      },
    ],
  },
}

function route(url: string, init?: RequestInit) {
  const path = new URL(url).pathname
  if (path === '/api/v1/collections') return jsonResponse({ items: [] })
  if (path === '/api/v1/content') return jsonResponse({ items: [item] })
  if (path === '/api/v1/reports/preview') {
    return jsonResponse({
      truncated: true,
      pages: [
        {
          number: 1,
          width: 210,
          height: 297,
          items: [{ kind: 'text', x: 10, y: 10, w: 40, h: 5, text: 'Acme AB' }],
        },
      ],
    })
  }
  if (path === `/api/v1/reports/${id}/xlsx`) {
    return new Response('PK', { headers: { 'Content-Type': 'application/octet-stream' } })
  }
  if (path === `/api/v1/reports/${id}/pdf`) {
    return new Response('%PDF-1.4', { headers: { 'Content-Type': 'application/pdf' } })
  }
  if (path === `/api/v1/reports/${id}`) {
    if (init?.method === 'PUT') return jsonResponse({ ...report, version: 3 })
    return jsonResponse(report)
  }
  return jsonResponse({}, 404)
}

beforeEach(async () => {
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input, init) =>
    Promise.resolve(route(input instanceof Request ? input.url : String(input), init)),
  )
})

describe('reports', () => {
  it('lists reports and has no axe violations', async () => {
    await renderApp('/reports')
    await screen.findByRole('heading', { level: 1, name: 'Reports' })
    expect(await screen.findByRole('link', { name: 'Customer statement' })).toHaveAttribute(
      'href',
      `/reports/${id}`,
    )
    expect(await axeViolations()).toEqual([])
  })

  it('opens the designer with no axe violations and shows bands and elements', async () => {
    await renderApp(`/reports/${id}`)
    await screen.findByRole('heading', { level: 1, name: 'Customer statement' })
    expect(
      await screen.findByRole('button', { name: 'Field: [orders.customer]' }),
    ).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Detail' })).toBeInTheDocument()
    // Fields come from the dataset query and can be inserted with one tap.
    expect(screen.getByRole('button', { name: 'orders.total' })).toBeInTheDocument()
    expect(await axeViolations()).toEqual([])
  })

  it('moves an element with the pointer and with the keyboard, then saves', async () => {
    const user = userEvent.setup()
    await renderApp(`/reports/${id}`)
    const el = await screen.findByRole('button', { name: 'Field: [orders.customer]' })
    el.setPointerCapture = vi.fn()

    // Keyboard: arrows move by 1 mm, Shift by 5 mm.
    el.focus()
    await user.keyboard('{ArrowRight}{Shift>}{ArrowDown}{/Shift}')
    expect(screen.getByLabelText('Left (mm)')).toHaveValue(11)
    expect(screen.getByLabelText('Top (mm)')).toHaveValue(3) // 1 + 5 mm, clamped to the 8 mm band minus the 5 mm element

    // Pointer (touch, pen and mouse alike): 3 px per mm.
    fireEvent.pointerDown(el, { clientX: 100, clientY: 100, pointerId: 1 })
    fireEvent.pointerMove(el, { clientX: 130, clientY: 100, pointerId: 1 })
    fireEvent.pointerUp(el, { pointerId: 1 })
    expect(screen.getByLabelText('Left (mm)')).toHaveValue(21)

    await user.click(screen.getByRole('button', { name: 'Save' }))
    await waitFor(() => {
      const put = vi
        .mocked(globalThis.fetch)
        .mock.calls.find(([req]) => req instanceof Request && req.method === 'PUT')
      expect(put).toBeDefined()
    })
  })

  it('adds a group and its bands, a text element, and removes an element with Delete', async () => {
    const user = userEvent.setup()
    await renderApp(`/reports/${id}`)
    await screen.findByRole('button', { name: 'Field: [orders.customer]' })

    await user.type(screen.getByLabelText('Field to group by'), 'orders.customer')
    await user.click(screen.getByRole('button', { name: 'Add group' }))
    await user.click(screen.getByRole('button', { name: 'Group header: orders_customer' }))
    expect(
      screen.getByRole('button', { name: 'Group header: orders_customer' }),
    ).toBeInTheDocument()

    await user.click(screen.getByRole('button', { name: 'Text' }))
    expect(await screen.findByRole('button', { name: 'Text: Text' })).toBeInTheDocument()

    const field = screen.getByRole('button', { name: 'Field: [orders.customer]' })
    field.focus()
    await user.keyboard('{Delete}')
    expect(
      screen.queryByRole('button', { name: 'Field: [orders.customer]' }),
    ).not.toBeInTheDocument()
  })

  it('downloads the PDF with parameters', async () => {
    const user = userEvent.setup()
    URL.createObjectURL = vi.fn(() => 'blob:x')
    URL.revokeObjectURL = vi.fn()
    await renderApp(`/reports/${id}`)
    await screen.findByRole('button', { name: 'Field: [orders.customer]' })
    await user.type(screen.getByLabelText('@year'), '2026')
    await user.click(screen.getByRole('button', { name: 'Download PDF' }))
    await waitFor(() => {
      const call = vi
        .mocked(globalThis.fetch)
        .mock.calls.find(([req]) => req instanceof Request && req.url.includes('/pdf'))
      expect(call).toBeDefined()
      expect((call?.[0] as Request).url).toContain('param=year%3D2026')
    })
  })

  it('previews the laid-out pages with real data', async () => {
    const user = userEvent.setup()
    await renderApp(`/reports/${id}`)
    await screen.findByRole('button', { name: 'Field: [orders.customer]' })
    await user.click(screen.getByRole('button', { name: 'Preview with real data' }))
    expect(await screen.findByText('Acme AB')).toBeInTheDocument()
    expect(screen.getByRole('img', { name: 'Page 1' })).toBeInTheDocument()
    expect(screen.getByRole('status')).toHaveTextContent('first 500 rows')
  })

  it('downloads the rows as Excel and previews with the entered parameter', async () => {
    const user = userEvent.setup()
    URL.createObjectURL = vi.fn(() => 'blob:x')
    URL.revokeObjectURL = vi.fn()
    await renderApp(`/reports/${id}`)
    await screen.findByRole('button', { name: 'Field: [orders.customer]' })
    await user.type(screen.getByLabelText('@year'), '2025')
    await user.click(screen.getByRole('button', { name: 'Download Excel' }))
    await user.click(screen.getByRole('button', { name: 'Preview with real data' }))
    await waitFor(() => {
      const calls = vi.mocked(globalThis.fetch).mock.calls.map(([req]) => req as Request)
      expect(
        calls.some((r) => r.url.includes('/xlsx') && r.url.includes('param=year%3D2025')),
      ).toBe(true)
    })
    const preview = vi
      .mocked(globalThis.fetch)
      .mock.calls.map(([req]) => req as Request)
      .find((r) => r.url.endsWith('/reports/preview'))
    expect(await preview?.clone().json()).toMatchObject({ params: ['year=2025'] })
  })
})
