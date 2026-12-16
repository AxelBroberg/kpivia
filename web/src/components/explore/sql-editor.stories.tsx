// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Meta, StoryObj } from '@storybook/react-vite'
import { useState } from 'react'

import type { CatalogTable } from '@/api/sql'

import SqlEditor from './sql-editor'

const tables = [
  {
    id: 't1',
    schema: 'public',
    name: 'orders',
    columns: [
      { id: 'c1', name: 'id', type: 'integer' },
      { id: 'c2', name: 'total', type: 'decimal' },
      { id: 'c3', name: 'created_at', type: 'timestamp' },
    ],
  },
] as unknown as CatalogTable[]

const meta = {
  title: 'Explore/SqlEditor',
  component: SqlEditor,
  parameters: { layout: 'padded' },
  render: (args) => {
    const [value, setValue] = useState(args.value)
    return (
      <div className="h-64">
        <SqlEditor {...args} value={value} onChange={setValue} />
      </div>
    )
  },
} satisfies Meta<typeof SqlEditor>

export default meta
type Story = StoryObj<typeof meta>

/** Type `orders.` to see column completion from the catalogue. */
export const Postgres: Story = {
  args: {
    value:
      'SELECT id, total\nFROM public.orders\nWHERE total > {{min_total}}\nORDER BY created_at DESC',
    onChange: () => undefined,
    kind: 'postgres',
    tables,
    ariaLabel: 'SQL query',
  },
}

export const Empty: Story = {
  args: {
    value: '',
    onChange: () => undefined,
    tables,
    ariaLabel: 'SQL query',
    placeholder: 'SELECT * FROM …',
  },
}
