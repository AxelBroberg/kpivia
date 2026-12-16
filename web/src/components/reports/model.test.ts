// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  addBand,
  addElement,
  addGroup,
  addableBands,
  bandId,
  contentSize,
  datasetFields,
  elementsOf,
  emptyReport,
  groupName,
  newElement,
  orderedBands,
  placeElement,
  removeElement,
  removeGroup,
  resizeElement,
  snap,
} from './model'

/** Narrows a value that a test knows is there. */
function must<T>(v: T | undefined): T {
  if (v === undefined) throw new Error('missing')
  return v
}

describe('report model', () => {
  it('computes the printable area for size and orientation', () => {
    const d = emptyReport()
    expect(contentSize(d)).toEqual({ width: 180, height: 267 })
    d.page.orientation = 'landscape'
    expect(contentSize(d)).toEqual({ width: 267, height: 180 })
  })

  it('adds groups with server-safe names and their bands in print order', () => {
    let d = addGroup(emptyReport(), 'orders.Customer Name')
    expect(d.groups?.[0]?.name).toBe('orders_customer_name')
    expect(groupName(d, 'orders.Customer Name')).toBe('orders_customer_name_2')
    expect(groupName(d, '1st')).toMatch(/^g_/)
    d = addBand(d, 'groupFooter', 'orders_customer_name')
    d = addBand(d, 'groupHeader', 'orders_customer_name')
    d = addBand(d, 'reportHeader')
    expect(orderedBands(d).map((b) => b.type)).toEqual([
      'reportHeader',
      'pageHeader',
      'groupHeader',
      'detail',
      'groupFooter',
      'pageFooter',
    ])
  })

  it('refuses a second single band and offers only what is missing', () => {
    const d = emptyReport()
    expect(addBand(d, 'detail')).toBe(d)
    expect(
      addableBands(d)
        .map((a) => a.type)
        .sort(),
    ).toEqual(['reportFooter', 'reportHeader'])
    expect(bandId(d, 'detail')).toBe('detail_2')
    expect(bandId(d, 'groupHeader', 'a')).toBe('group_header_a')
  })

  it('removing a group removes its bands', () => {
    let d = addGroup(emptyReport(), 'c')
    d = addBand(d, 'groupHeader', 'c')
    d = removeGroup(d, 'c')
    expect(d.groups).toEqual([])
    expect(d.bands.some((b) => b.group)).toBe(false)
  })

  it('snaps and clamps moves and resizes to the band', () => {
    expect(snap(3.4)).toBe(3)
    let d = addElement(emptyReport(), 'detail', newElement('field', 'amount'))
    d = placeElement(d, 'detail', 0, 500, 500)
    let el = must(elementsOf(must(d.bands.find((b) => b.id === 'detail')))[0])
    expect(el.x).toBe(180 - el.w)
    expect(el.y).toBe(7 - el.h)
    d = placeElement(d, 'detail', 0, -10, -10)
    el = must(elementsOf(must(d.bands.find((b) => b.id === 'detail')))[0])
    expect([el.x, el.y]).toEqual([0, 0])
    d = resizeElement(d, 'detail', 0, 1000, 1000)
    el = must(elementsOf(must(d.bands.find((b) => b.id === 'detail')))[0])
    expect([el.w, el.h]).toEqual([180, 7])
    d = resizeElement(d, 'detail', 0, 0, 0)
    el = must(elementsOf(must(d.bands.find((b) => b.id === 'detail')))[0])
    expect([el.w, el.h]).toEqual([1, 1])
  })

  it('is immutable and removes elements by index', () => {
    const base = emptyReport()
    const d = addElement(
      addElement(base, 'detail', newElement('text')),
      'detail',
      newElement('box'),
    )
    expect(elementsOf(must(base.bands[1]))).toHaveLength(0)
    expect(elementsOf(must(removeElement(d, 'detail', 0).bands[1])).map((e) => e.type)).toEqual([
      'box',
    ])
  })

  it('lists dataset fields from dimensions and measures', () => {
    const d = emptyReport()
    must(d.datasets[0]).query = {
      dimensions: [{ field: 'orders.customer' }],
      measures: ['orders.total'],
    }
    expect(datasetFields(d)).toEqual(['orders.customer', 'orders.total'])
  })
})

describe('subreport elements', () => {
  it('are added with no report chosen yet', () => {
    const d = addElement(emptyReport(), 'detail', newElement('subreport'))
    const band = d.bands.find((b) => b.id === 'detail')
    expect(band && elementsOf(band)[0]).toMatchObject({ type: 'subreport', reportId: '' })
  })
})
