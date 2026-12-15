import { screen } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import { changeLanguage } from '@/i18n'
import { axeViolations } from '@/test/axe'
import { jsonResponse, renderApp } from '@/test/render'

beforeEach(async () => {
  await changeLanguage('en')
  vi.spyOn(globalThis, 'fetch').mockResolvedValue(jsonResponse({}))
})

describe('charts page', () => {
  it('shows every sample and has no axe violations', async () => {
    await renderApp('/charts')
    await screen.findByRole('heading', { level: 1, name: 'Charts' })
    expect(await screen.findByRole('heading', { name: 'Treemap' })).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Picked automatically' })).toBeInTheDocument()
    // Wait for the lazily loaded table and KPI implementations.
    await screen.findByText('€424,827')
    expect(await axeViolations()).toEqual([])
  })
})
