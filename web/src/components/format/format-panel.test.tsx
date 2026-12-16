// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi, beforeAll } from 'vitest'

import '@/i18n'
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
})
