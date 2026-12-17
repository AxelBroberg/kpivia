// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi, beforeAll } from 'vitest'

import '@/i18n'
import { axeViolations } from '@/test/axe'
import { ensureSections } from '@/i18n/sections'

import type { FormatOptions } from '@/viz/format'

import { FormatPanel } from './format-panel'

const column = { name: 'revenue', type: 'float' as const }

beforeAll(async () => {
  await ensureSections('format')
})

describe('FormatPanel', () => {
  it('applies a preset and previews real values', () => {
    const onChange = vi.fn<(v: FormatOptions | undefined) => void>()
    render(
      <FormatPanel
        column={column}
        sample={[1234.5]}
        value={undefined}
        locale="en-US"
        onChange={onChange}
      />,
    )
    fireEvent.change(screen.getByLabelText('Preset'), { target: { value: 'sek0' } })
    expect(onChange).toHaveBeenCalledWith({ style: 'currency', currency: 'SEK', decimals: 0 })
  })

  it('previews a custom pattern and flags an invalid one', () => {
    const { rerender } = render(
      <FormatPanel
        column={column}
        sample={[1234.5]}
        value={{ pattern: '#,##0.0 "kr"' }}
        locale="en-US"
        onChange={() => undefined}
      />,
    )
    expect(screen.getByText('1,234.5 kr')).toBeTruthy()
    rerender(
      <FormatPanel
        column={column}
        sample={[1234.5]}
        value={{ pattern: '[Pink]0' }}
        locale="en-US"
        onChange={() => undefined}
      />,
    )
    expect(screen.getByText(/not valid/)).toBeTruthy()
  })

  it('renders nothing for text columns', () => {
    const { container } = render(
      <FormatPanel
        column={{ name: 'region', type: 'string' }}
        sample={[]}
        value={undefined}
        locale="en-US"
        onChange={() => undefined}
      />,
    )
    expect(container.firstChild).toBeNull()
  })

  it('switches the thousands separator and updates the preview', () => {
    const onChange = vi.fn<(v: FormatOptions | undefined) => void>()
    const { rerender } = render(
      <FormatPanel
        column={column}
        sample={[1234567.5]}
        value={undefined}
        locale="en-US"
        onChange={onChange}
      />,
    )
    const sw = screen.getByRole<HTMLInputElement>('switch', { name: 'Thousands separator' })
    expect(sw.checked).toBe(true)
    expect(screen.getByText('1,234,568')).toBeTruthy()
    fireEvent.click(sw)
    expect(onChange).toHaveBeenLastCalledWith({ thousands: false })
    rerender(
      <FormatPanel
        column={column}
        sample={[1234567.5]}
        value={{ thousands: false }}
        locale="en-US"
        onChange={onChange}
      />,
    )
    expect(screen.getByRole<HTMLInputElement>('switch').checked).toBe(false)
    expect(screen.getByText('1234568')).toBeTruthy()
    // The preset select still reads Automatic: the switch is a modifier.
    expect(screen.getByLabelText<HTMLSelectElement>('Preset').value).toBe('auto')
    fireEvent.change(screen.getByLabelText('Preset'), { target: { value: 'integer' } })
    expect(onChange).toHaveBeenLastCalledWith({ style: 'number', decimals: 0, thousands: false })
  })

  it('has a 44 px switch that is disabled with a hint when a pattern is set', async () => {
    const { container } = render(
      <FormatPanel
        column={column}
        sample={[1234.5]}
        value={{ pattern: '#,##0.0' }}
        locale="en-US"
        onChange={() => undefined}
      />,
    )
    const sw = screen.getByRole<HTMLInputElement>('switch', { name: 'Thousands separator' })
    expect(sw.disabled).toBe(true)
    expect(sw.closest('label')?.className).toContain('min-h-11')
    expect(screen.getByText(/custom format is set/)).toBeTruthy()
    expect(sw.getAttribute('aria-describedby')).toBeTruthy()
    expect(container.firstChild).not.toBeNull()
    expect(await axeViolations(container)).toEqual([])
  })

  it('has no accessibility violations with the switch enabled', async () => {
    const { container } = render(
      <FormatPanel
        column={column}
        sample={[1234.5]}
        value={{ style: 'currency', currency: 'SEK', thousands: false }}
        locale="sv-SE"
        onChange={() => undefined}
      />,
    )
    expect(await axeViolations(container)).toEqual([])
  })

  it('hides the switch for compact and duration formats', () => {
    render(
      <FormatPanel
        column={column}
        sample={[1234.5]}
        value={{ style: 'compact' }}
        locale="en-US"
        onChange={() => undefined}
      />,
    )
    expect(screen.queryByRole('switch')).toBeNull()
  })
})
