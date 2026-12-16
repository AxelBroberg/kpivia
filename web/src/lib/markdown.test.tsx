// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { Markdown } from './markdown'
import { safeUrl } from './safe-url'

describe('Markdown', () => {
  it('renders headings, lists, emphasis and links', () => {
    render(
      <Markdown
        source={
          '# Title\n\nSome **bold** and *italic* with `code`.\n\n- one\n- two\n\n[Docs](https://example.com/a)'
        }
      />,
    )
    expect(screen.getByRole('heading', { name: 'Title' })).toBeInTheDocument()
    expect(screen.getByText('bold').tagName).toBe('STRONG')
    expect(screen.getAllByRole('listitem')).toHaveLength(2)
    const link = screen.getByRole('link', { name: 'Docs' })
    expect(link).toHaveAttribute('href', 'https://example.com/a')
    expect(link).toHaveAttribute('rel', 'noopener noreferrer')
  })

  it('never turns raw HTML into elements', () => {
    const { container } = render(
      <Markdown source={'<img src=x onerror=alert(1)> <script>alert(1)</script>'} />,
    )
    expect(container.querySelector('img, script')).toBeNull()
    expect(container.textContent).toContain('<script>')
  })

  it('drops unsafe link targets', () => {
    const { container } = render(
      <Markdown source={'[x](javascript:alert(1)) [y](data:text/html,hi)'} />,
    )
    expect(container.querySelector('a')).toBeNull()
    expect(safeUrl('javascript:alert(1)')).toBeUndefined()
    expect(safeUrl('//evil.example')).toBeUndefined()
    expect(safeUrl('/dashboards/1')).toBe('/dashboards/1')
    expect(safeUrl('mailto:a@b.c')).toBe('mailto:a@b.c')
  })
})
