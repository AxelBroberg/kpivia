// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'

import { jsonResponse, mockApi, renderApp } from '@/test/render'

beforeEach(() => {
  localStorage.clear()
  mockApi({ 'GET /api/v1/documents': () => jsonResponse({ items: [] }) })
})

describe('retired Explore addresses', () => {
  it.each(['/explore', '/explore/builder', '/explore/sql', '/explore/sql?x=1'])(
    '%s replaces itself with the new-document entry',
    async (path) => {
      const { router } = await renderApp(path)
      // New document without a question goes on to the list, where documents are created.
      expect(await screen.findByRole('heading', { level: 1, name: 'Documents' })).toBeVisible()
      expect(router.state.location.pathname).toBe('/documents')
      // Replaced, not pushed: going back does not return to Explore.
      expect(router.history.length).toBe(1)
    },
  )

  it('is gone from the sidebar', async () => {
    await renderApp('/')
    expect(screen.queryByRole('link', { name: 'Explore' })).toBeNull()
  })
})
