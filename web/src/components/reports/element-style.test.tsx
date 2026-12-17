// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fireEvent, render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { useState } from 'react'
import { beforeAll, describe, expect, it } from 'vitest'

import '@/i18n'
import { ensureSections } from '@/i18n/sections'

import { ElementStyleFields } from './element-style'
import type { ReportElement } from './model'

beforeAll(async () => {
  await ensureSections('reports')
})

function Harness({ initial }: { initial: ReportElement }) {
  const [el, setEl] = useState(initial)
  return (
    <>
      <ElementStyleFields
        element={el}
        numeric
        onPatch={(p) => {
          setEl({ ...el, ...p })
        }}
      />
      <output data-testid="json">{JSON.stringify(el)}</output>
    </>
  )
}

const base: ReportElement = { type: 'field', field: 'amount', x: 0, y: 0, w: 30, h: 6 }
const json = () => JSON.parse(screen.getByTestId('json').textContent) as ReportElement

describe('ElementStyleFields', () => {
  it('picks a number format preset', async () => {
    render(<Harness initial={base} />)
    await userEvent.selectOptions(screen.getByLabelText('Number format'), 'decimals2')
    expect(json().format).toBe('#,##0.00')
  })

  it('validates a custom pattern and shows an example', () => {
    render(<Harness initial={{ ...base, format: '0.00 "kr"' }} />)
    expect(screen.getByLabelText('Pattern')).toHaveValue('0.00 "kr"')
    expect(screen.getByText(/Example:/)).toBeInTheDocument()
    fireEvent.change(screen.getByLabelText('Pattern'), { target: { value: '[Pink]0' } })
    expect(screen.getByText('This pattern is not valid.')).toBeInTheDocument()
  })

  it('sets borders and adds and removes a conditional style', async () => {
    render(<Harness initial={base} />)
    await userEvent.click(screen.getByLabelText('Bottom'))
    await userEvent.click(screen.getByLabelText('Top'))
    expect(json().border).toBe('tb')
    await userEvent.click(screen.getByRole('button', { name: 'Add a conditional style' }))
    fireEvent.change(screen.getByLabelText('When (formula)'), { target: { value: '[amount] > 5' } })
    expect(json().rules).toEqual([{ if: '[amount] > 5', fill: '#fde68a' }])
    await userEvent.click(screen.getByRole('button', { name: 'Remove this style' }))
    expect(json().rules).toEqual([])
  })
})
