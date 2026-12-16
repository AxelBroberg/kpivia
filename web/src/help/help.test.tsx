// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

import { guideUrl, helpTopicFor } from './topics'

describe('help topics', () => {
  it('maps screens to guide pages, longest prefix first', () => {
    expect(helpTopicFor('/')?.page).toBe('getting-started')
    expect(helpTopicFor('/explore')?.page).toBe('asking-questions')
    expect(helpTopicFor('/explore/sql')?.page).toBe('sql-editor')
    expect(helpTopicFor('/dashboards/abc')?.page).toBe('dashboards')
    expect(helpTopicFor('/admin')).toBeUndefined()
    expect(helpTopicFor('/dashboardsX')).toBeUndefined()
  })

  it('builds Swedish links under sv/ and English ones otherwise', () => {
    expect(guideUrl('https://docs.example.com/guide/', 'extracts', 'sv')).toBe(
      'https://docs.example.com/guide/sv/extracts',
    )
    expect(guideUrl('https://docs.example.com/guide', 'extracts', 'de')).toBe(
      'https://docs.example.com/guide/extracts',
    )
  })
})

function mockSetup(docsUrl: string | undefined) {
  vi.spyOn(globalThis, 'fetch').mockImplementation((input) => {
    const url = typeof input === 'string' ? input : input instanceof URL ? input.href : input.url
    if (url.includes('/api/v1/auth/setup'))
      return Promise.resolve(jsonResponse({ required: false, passwordMinLength: 12, docsUrl }))
    return Promise.resolve(jsonResponse({ version: '1', commit: 'x', buildTime: 'x' }))
  })
}

describe('in-app help', () => {
  beforeEach(async () => {
    localStorage.clear()
    await changeLanguage('en')
  })

  it('links the help button and the tip to the guide page of the screen', async () => {
    mockSetup('https://docs.example.com/guide')
    await renderApp('/extracts')
    const help = await screen.findByRole('link', { name: /user guide page/i })
    expect(help).toHaveAttribute('href', 'https://docs.example.com/guide/extracts')
    expect(help).toHaveAttribute('target', '_blank')
    expect(help).toHaveAttribute('rel', expect.stringContaining('noopener'))
    const tip = screen.getByRole('complementary', { name: 'Tip' })
    expect(tip).toHaveTextContent('regularly refreshed copy')
    expect(await axeViolations()).toEqual([])
  })

  it('uses the Swedish guide in Swedish', async () => {
    mockSetup('https://docs.example.com/guide')
    await changeLanguage('sv')
    await renderApp('/extracts')
    const help = await screen.findByRole('link', { name: /användarguidens sida/i })
    expect(help).toHaveAttribute('href', 'https://docs.example.com/guide/sv/extracts')
    await changeLanguage('en')
  })

  it('remembers a dismissed tip', async () => {
    const user = userEvent.setup()
    mockSetup('https://docs.example.com/guide')
    await renderApp('/extracts')
    await user.click(await screen.findByRole('button', { name: 'Dismiss tip' }))
    expect(screen.queryByRole('complementary', { name: 'Tip' })).not.toBeInTheDocument()
    expect(localStorage.getItem('kpivia-dismissed-tips')).toBe('["extracts"]')
  })

  it('shows nothing when the administrator turned help links off', async () => {
    mockSetup(undefined)
    await renderApp('/extracts')
    await screen.findByRole('heading', { level: 1, name: 'Extracts' })
    expect(screen.queryByRole('link', { name: /user guide page/i })).not.toBeInTheDocument()
    expect(screen.queryByRole('complementary', { name: 'Tip' })).not.toBeInTheDocument()
  })
})
