// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import { describe, expect, it, vi, beforeAll } from 'vitest'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'

import type { ConditionalRule } from '@/viz/settings'

import { newRule } from '@/viz/new-rule'

import { RulesEditor } from './rules-editor'

const columns = [{ name: 'margin', type: 'float' as const }]

beforeAll(async () => {
  await ensureSections('format')
})

describe('RulesEditor', () => {
  it('adds a rule for the first column', () => {
    const onChange = vi.fn<(r: ConditionalRule[]) => void>()
    render(<RulesEditor columns={columns} rules={[]} onChange={onChange} />)
    fireEvent.click(screen.getByRole('button', { name: 'Add rule' }))
    expect(onChange).toHaveBeenCalledWith([newRule('threshold', 'margin')])
  })

  it('edits and removes a rule', () => {
    const onChange = vi.fn<(r: ConditionalRule[]) => void>()
    render(
      <RulesEditor
        columns={columns}
        rules={[newRule('threshold', 'margin')]}
        onChange={onChange}
      />,
    )
    fireEvent.change(screen.getByLabelText('Value'), { target: { value: '5' } })
    expect(onChange).toHaveBeenLastCalledWith([{ ...newRule('threshold', 'margin'), value: 5 }])
    fireEvent.click(screen.getByRole('button', { name: 'Remove rule' }))
    expect(onChange).toHaveBeenLastCalledWith([])
  })
})
