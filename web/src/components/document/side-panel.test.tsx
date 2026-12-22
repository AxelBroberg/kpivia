// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { beforeEach, describe, expect, it } from 'vitest'

import { axeViolations } from '@/test/axe'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'

import { SidePanel } from './side-panel'

const panel = (
  <SidePanel label="Properties" storageKey="test.width" defaultWidth={320} minWidth={256}>
    <p>Content</p>
  </SidePanel>
)

const handle = () => screen.getByRole('separator', { name: 'Resize Properties' })

describe('SidePanel', () => {
  beforeEach(async () => {
    await ensureSections('documents')
    localStorage.clear()
    window.innerWidth = 1600
  })

  it('resizes with the keyboard within its limits and remembers the width', async () => {
    const { container, unmount } = render(panel)
    expect(handle()).toHaveAttribute('aria-valuenow', '320')
    fireEvent.keyDown(handle(), { key: 'ArrowLeft' })
    expect(handle()).toHaveAttribute('aria-valuenow', '336')
    fireEvent.keyDown(handle(), { key: 'End' })
    expect(handle()).toHaveAttribute('aria-valuenow', '640')
    fireEvent.keyDown(handle(), { key: 'Home' })
    expect(handle()).toHaveAttribute('aria-valuenow', '256')
    expect(await axeViolations(container)).toEqual([])
    unmount()
    render(panel)
    expect(handle()).toHaveAttribute('aria-valuenow', '256')
  })

  it('goes back to the default on a double click', () => {
    localStorage.setItem('test.width', '500')
    render(panel)
    expect(handle()).toHaveAttribute('aria-valuenow', '500')
    fireEvent.doubleClick(handle())
    expect(handle()).toHaveAttribute('aria-valuenow', '320')
    expect(localStorage.getItem('test.width')).toBeNull()
  })
})
