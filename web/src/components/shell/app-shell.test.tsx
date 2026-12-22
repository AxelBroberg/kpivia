// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { act, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { THEME_STORAGE_KEY } from '@/lib/theme'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

const sections = [
  ['/', 'Welcome to Kpivia'],
  ['/analysis', 'Analysis grid'],
  ['/dashboards', 'Dashboards'],
  ['/collections', 'Collections'],
  ['/data-sources', 'Data sources'],
  ['/admin', 'Admin'],
  ['/no-such-page', 'Page not found'],
] as const

const allPermissions = ['datasources.read', 'settings.manage', 'query.builder']

function mine(keys: string[]) {
  return jsonResponse({ permissions: keys.map((key) => ({ key, description: key })) })
}

beforeEach(async () => {
  localStorage.clear()
  document.documentElement.className = ''
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
    const url = input instanceof Request ? input.url : String(input)
    if (url.endsWith('/api/v1/permissions/mine')) return Promise.resolve(mine(allPermissions))
    if (url.includes('/api/v1/semantic/models')) return Promise.resolve(jsonResponse([]))
    return Promise.resolve(
      jsonResponse({ version: '1.2.3', commit: 'abcdef1234567890', buildTime: 'unknown' }),
    )
  })
})

describe('app shell', () => {
  it.each(sections)('%s has no axe violations', async (path, heading) => {
    await renderApp(path)
    await screen.findByRole('heading', { level: 1, name: heading })
    expect(await axeViolations()).toEqual([])
  })

  it('has no axe violations in dark mode with the command palette open', async () => {
    const user = userEvent.setup()
    localStorage.setItem(THEME_STORAGE_KEY, 'dark')
    await renderApp('/')
    expect(document.documentElement).toHaveClass('dark')

    await user.keyboard('{Control>}k{/Control}')
    await screen.findByRole('dialog', { name: 'Command palette' })
    expect(await axeViolations()).toEqual([])
  })

  it('offers a skip link to the main content', async () => {
    const user = userEvent.setup()
    await renderApp('/')
    await user.tab()
    const skip = screen.getByRole('link', { name: 'Skip to content' })
    expect(skip).toHaveFocus()
    expect(skip).toHaveAttribute('href', '#main-content')
    expect(document.getElementById('main-content')?.tagName).toBe('MAIN')
  })

  it('navigates between sections from the sidebar', async () => {
    const user = userEvent.setup()
    const { router } = await renderApp('/')
    const nav = screen.getByRole('navigation', { name: 'Main' })

    await user.click(within(nav).getByRole('link', { name: 'Dashboards' }))

    expect(await screen.findByRole('heading', { level: 1, name: 'Dashboards' })).toBeVisible()
    expect(router.state.location.pathname).toBe('/dashboards')
    expect(within(nav).getByRole('link', { name: 'Dashboards' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    expect(document.title).toBe('Dashboards · Kpivia')
  })

  it('collapses the sidebar and remembers it', async () => {
    const user = userEvent.setup()
    await renderApp('/')

    await user.click(screen.getByRole('button', { name: 'Collapse sidebar' }))

    expect(screen.getByRole('button', { name: 'Expand sidebar' })).toHaveAttribute(
      'aria-expanded',
      'false',
    )
    expect(localStorage.getItem('kpivia-sidebar-collapsed')).toBe('true')
    // Labels stay available to assistive technology when collapsed.
    const nav = screen.getByRole('navigation', { name: 'Main' })
    expect(within(nav).getByRole('link', { name: 'Analysis' })).toBeInTheDocument()
  })

  it('expands the sidebar in a document and remembers that apart from other pages', async () => {
    const user = userEvent.setup()
    const documentId = '0190f2f0-0000-7000-8000-0000000000d1'
    // No such document: the shell around the page is what counts here.
    const rest = vi.mocked(globalThis.fetch).getMockImplementation()
    vi.mocked(globalThis.fetch).mockImplementation((input, init) => {
      const url = input instanceof Request ? input.url : String(input)
      if (url.includes('/api/v1/documents/')) return Promise.resolve(jsonResponse({}, 404))
      return rest?.(input, init) ?? Promise.reject(new Error(url))
    })
    const { router } = await renderApp(`/documents/${documentId}`)

    // Collapsed at first, as the editor needs the width.
    await user.click(screen.getByRole('button', { name: 'Expand sidebar' }))
    expect(screen.getByRole('button', { name: 'Collapse sidebar' })).toBeInTheDocument()
    expect(localStorage.getItem('kpivia-sidebar-collapsed-documents')).toBe('false')
    expect(localStorage.getItem('kpivia-sidebar-collapsed')).toBeNull()

    await act(() => router.navigate({ to: '/' }))
    await user.click(screen.getByRole('button', { name: 'Collapse sidebar' }))
    await act(() => router.navigate({ to: '/documents/$documentId', params: { documentId } }))
    expect(screen.getByRole('button', { name: 'Collapse sidebar' })).toBeInTheDocument()
  })

  it('navigates with the Ctrl+K command palette', async () => {
    const user = userEvent.setup()
    const { router } = await renderApp('/')

    await user.keyboard('{Control>}k{/Control}')
    const dialog = await screen.findByRole('dialog', { name: 'Command palette' })
    await user.type(within(dialog).getByRole('combobox'), 'data so')
    await user.keyboard('{Enter}')

    await waitFor(() => {
      expect(router.state.location.pathname).toBe('/data-sources')
    })
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument()
  })

  it('switches to dark mode and persists the choice', async () => {
    const user = userEvent.setup()
    await renderApp('/')

    await user.click(screen.getByRole('button', { name: 'Change theme' }))
    await user.click(await screen.findByRole('menuitemradio', { name: 'Dark' }))

    expect(document.documentElement).toHaveClass('dark')
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')
  })

  it('switches the whole shell to Swedish and persists the choice', async () => {
    const user = userEvent.setup()
    await renderApp('/')

    await user.click(screen.getByRole('button', { name: 'Change language' }))
    await user.click(await screen.findByRole('menuitemradio', { name: 'Svenska' }))

    expect(
      await screen.findByRole('heading', { level: 1, name: 'Välkommen till Kpivia' }),
    ).toBeVisible()
    const nav = screen.getByRole('navigation', { name: 'Huvudmeny' })
    for (const name of ['Hem', 'Analys', 'Instrumentpaneler', 'Samlingar', 'Datakällor']) {
      expect(within(nav).getByRole('link', { name })).toBeInTheDocument()
    }
    expect(screen.getByRole('link', { name: 'Hoppa till innehållet' })).toBeInTheDocument()
    expect(document.documentElement.lang).toBe('sv')
    expect(localStorage.getItem('kpivia-language')).toBe('sv')
    await user.keyboard('{Escape}') // close the trigger's tooltip, which focus reopened
    expect(await axeViolations()).toEqual([])
  })

  it('renders Swedish when the browser prefers it', async () => {
    await act(() => changeLanguage('sv'))
    await renderApp('/dashboards')
    expect(
      await screen.findByRole('heading', { level: 1, name: 'Instrumentpaneler' }),
    ).toBeVisible()
  })
})

describe('navigation by permission', () => {
  it('hides management sections the caller cannot use', async () => {
    vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
      const url = input instanceof Request ? input.url : String(input)
      if (url.endsWith('/api/v1/permissions/mine')) {
        return Promise.resolve(mine(['content.read', 'input.read']))
      }
      return Promise.resolve(jsonResponse({ version: '1', commit: 'a', buildTime: 'x' }))
    })
    await renderApp('/no-such-page')
    const nav = screen.getByRole('navigation', { name: 'Main' })
    expect(await within(nav).findByRole('link', { name: 'Input tables' })).toBeVisible()
    for (const name of ['Admin', 'Data sources', 'Extracts', 'Models']) {
      expect(within(nav).queryByRole('link', { name })).toBeNull()
    }
    expect(within(nav).getByRole('link', { name: 'Documents' })).toBeVisible()
  })
})
