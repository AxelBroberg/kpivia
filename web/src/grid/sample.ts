// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { fromRows } from '@/viz/result'
import type { QueryResult } from '@/viz/types'
import { at } from '@/grid/util'

const regions = ['North', 'South', 'East', 'West']
const products = ['Widget', 'Gadget', 'Gizmo', 'Doohickey', 'Thingamajig']

/** Deterministic sample orders so the grid is explorable without a data source. */
export function sampleOrders(n = 240): QueryResult {
  let seed = 7
  const rnd = () => (seed = (seed * 48271) % 2147483647) / 2147483647
  const rows = Array.from({ length: n }, (_, i) => {
    const date = new Date(Date.UTC(2026, 0, 1 + Math.floor((i * 330) / n)))
    const units = 1 + Math.floor(rnd() * 20)
    const price = Math.round((5 + rnd() * 95) * 100) / 100
    return [
      i + 1,
      date.toISOString().slice(0, 10),
      at(regions, Math.floor(rnd() * regions.length)),
      at(products, Math.floor(rnd() * products.length)),
      units,
      price,
      Math.round(units * price * 100) / 100,
    ]
  })
  return fromRows(
    [
      { name: 'Order', type: 'integer' },
      { name: 'Date', type: 'date' },
      { name: 'Region', type: 'string' },
      { name: 'Product', type: 'string' },
      { name: 'Units', type: 'integer' },
      { name: 'Price', type: 'float' },
      { name: 'Revenue', type: 'float' },
    ],
    rows,
  )
}
