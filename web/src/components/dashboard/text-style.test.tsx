// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import '@/i18n'

import { TextStyleFields } from './text-style'
import { textStyleCss, type TextStyle } from './text-style-css'

describe('TextStyleFields', () => {
  it('sets alignment and size and drops a field set back to default', () => {
    const onChange = vi.fn<(s: TextStyle) => void>()
    render(<TextStyleFields style={{ align: 'centre' }} onChange={onChange} />)
    fireEvent.change(screen.getByLabelText('Text size'), { target: { value: 'large' } })
    expect(onChange).toHaveBeenLastCalledWith({ align: 'centre', size: 'large' })
    fireEvent.change(screen.getByLabelText('Alignment'), { target: { value: '' } })
    expect(onChange).toHaveBeenLastCalledWith({})
  })

  it('clears a colour', () => {
    const onChange = vi.fn<(s: TextStyle) => void>()
    render(<TextStyleFields style={{ colour: '#112233' }} onChange={onChange} />)
    fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
    expect(onChange).toHaveBeenLastCalledWith({})
  })
})

describe('textStyleCss', () => {
  it('maps the style to CSS and leaves unset fields out', () => {
    expect(textStyleCss({ align: 'right', size: 'xlarge', background: '#ffeedd' })).toEqual({
      textAlign: 'right',
      fontSize: '1.75rem',
      color: undefined,
      backgroundColor: '#ffeedd',
    })
    expect(textStyleCss(undefined)).toEqual({})
  })
})
