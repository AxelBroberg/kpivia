// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, describe, expect, it } from 'vitest'

import type { Branding } from '@/api/branding'
import { axeViolations } from '@/test/axe'
import { jsonResponse, mockApi, renderApp } from '@/test/render'

const plain: Branding = {
  productName: '',
  primaryColor: '',
  primaryColorDark: '',
  font: '',
  emailHeader: '',
  emailFooter: '',
  logoVersion: 0,
  updatedAt: null,
}

afterEach(() => {
  const root = document.documentElement
  root.removeAttribute('style')
  root.className = ''
  delete root.dataset.font
})

describe('branding administration', () => {
  it('saves the settings and has no axe violations', async () => {
    const saved: Branding = {
      ...plain,
      productName: 'Acme BI',
      primaryColor: '#0a7d5a',
      font: 'serif',
      updatedAt: '2026-12-17T10:00:00Z',
    }
    const fetchMock = mockApi({
      'GET /api/v1/branding': () => jsonResponse(plain),
      'PUT /api/v1/branding': () => jsonResponse(saved),
    })
    const { container } = await renderApp('/admin/branding')
    const user = userEvent.setup()
    await user.type(await screen.findByLabelText('Product name'), 'Acme BI')
    await user.type(screen.getByLabelText('Brand colour'), '#0a7d5a')
    await user.selectOptions(screen.getByLabelText('Font'), 'serif')
    expect(await axeViolations(container)).toEqual([])
    await user.click(screen.getByRole('button', { name: 'Save branding' }))
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([r]) => (r as Request).method === 'PUT')).toBe(true)
    })
    const put = fetchMock.mock.calls.map(([r]) => r as Request).find((r) => r.method === 'PUT')
    expect(await put?.json()).toEqual({
      productName: 'Acme BI',
      primaryColor: '#0a7d5a',
      primaryColorDark: '',
      font: 'serif',
      emailHeader: '',
      emailFooter: '',
    })
  })
})

describe('applying the branding', () => {
  it('colours the app, sets the font and names the product', async () => {
    mockApi({
      'GET /api/v1/branding': () =>
        jsonResponse({
          ...plain,
          productName: 'Acme BI',
          primaryColor: '#0a7d5a',
          font: 'humanist',
          logoVersion: 3,
        }),
    })
    await renderApp('/login')
    await waitFor(() => {
      expect(document.documentElement.classList.contains('branded')).toBe(true)
    })
    expect(document.documentElement.style.getPropertyValue('--brand-custom')).toBe('#0a7d5a')
    expect(document.documentElement.dataset.font).toBe('humanist')
    await waitFor(() => {
      expect(document.title).toContain('Acme BI')
    })
    expect(document.querySelector('img[src="/api/v1/branding/logo?v=3"]')).not.toBeNull()
  })

  it('lets an embedded page override colour and font from its URL', async () => {
    mockApi({
      'GET /api/v1/branding': () => jsonResponse({ ...plain, primaryColor: '#0a7d5a' }),
      'GET /api/v1/embed/config': () => jsonResponse({ microsoft: false, hostOrigins: [] }),
    })
    await renderApp('/embed/home?accent=%23b91c1c&font=mono')
    await waitFor(() => {
      expect(document.documentElement.style.getPropertyValue('--brand-custom')).toBe('#b91c1c')
    })
    expect(document.documentElement.dataset.font).toBe('mono')
  })

  it('ignores a malformed accent in the URL', async () => {
    mockApi({
      'GET /api/v1/branding': () => jsonResponse({ ...plain, primaryColor: '#0a7d5a' }),
      'GET /api/v1/embed/config': () => jsonResponse({ microsoft: false, hostOrigins: [] }),
    })
    await renderApp('/embed/home?accent=red;}body{display:none&font=comic')
    await waitFor(() => {
      expect(document.documentElement.style.getPropertyValue('--brand-custom')).toBe('#0a7d5a')
    })
    expect(document.documentElement.dataset.font).toBeUndefined()
  })
})
