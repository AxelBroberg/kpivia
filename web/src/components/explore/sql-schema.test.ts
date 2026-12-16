// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import type { CatalogTable } from '@/api/sql'

import { buildSchema } from './sql-schema'

const table = (schema: string, name: string, columns: string[]) =>
  ({
    id: `${schema}.${name}`,
    schema,
    name,
    columns: columns.map((c) => ({ id: c, name: c, type: 'string' })),
  }) as unknown as CatalogTable

describe('buildSchema', () => {
  it('offers tables unqualified and under their schema', () => {
    const ns = buildSchema([table('public', 'orders', ['id', 'total']), table('', 'users', ['id'])])
    expect(Object.keys(ns).sort()).toEqual(['orders', 'public', 'users'])
    expect(ns).toHaveProperty('public.orders')
    const orders = (ns as Record<string, unknown>).orders as { label: string; detail: string }[]
    expect(orders.map((c) => c.label)).toEqual(['id', 'total'])
    expect(orders[0]?.detail).toBe('string')
  })
})
