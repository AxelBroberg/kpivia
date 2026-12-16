// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { registerMap } from '../echarts'
import type { GeometryCollection, Topology } from 'topojson-specification'

/** World country shapes (Natural Earth 1:110m via world-atlas), loaded once. */
export const WORLD_MAP = 'kpivia-world'

export interface WorldIndex {
  /** ISO 3166-1 numeric code → region name used by the registered map. */
  byNumeric: Map<string, string>
  /** Lower-case name → region name. */
  byName: Map<string, string>
  alpha2ToNumeric: (code: string) => string | undefined
  alpha3ToNumeric: (code: string) => string | undefined
  nameToAlpha2: (name: string) => string | undefined
}

let loading: Promise<WorldIndex> | null = null
let loaded: WorldIndex | null = null

/** The world index once `loadWorld` has resolved. */
export const loadedWorld = () => loaded

export function loadWorld(): Promise<WorldIndex> {
  loading ??= (async () => {
    const [topo, { feature }, countries, en] = await Promise.all([
      import('world-atlas/countries-110m.json'),
      import('topojson-client'),
      import('i18n-iso-countries'),
      import('i18n-iso-countries/langs/en.json'),
    ])
    const iso = countries.default
    iso.registerLocale(en.default)
    const world = topo.default as unknown as Topology<{
      countries: GeometryCollection<{ name: string }>
    }>
    const fc = feature(world, world.objects.countries) as unknown as {
      features: { id?: string; properties: { name: string } }[]
    }
    const byNumeric = new Map<string, string>()
    const byName = new Map<string, string>()
    for (const f of fc.features) {
      if (f.id) byNumeric.set(f.id, f.properties.name)
      byName.set(f.properties.name.toLowerCase(), f.properties.name)
    }
    registerMap(WORLD_MAP, fc as unknown as Parameters<typeof registerMap>[1])
    loaded = {
      byNumeric,
      byName,
      alpha2ToNumeric: (c) => iso.alpha2ToNumeric(c),
      alpha3ToNumeric: (c) => iso.alpha3ToNumeric(c),
      nameToAlpha2: (n) => iso.getAlpha2Code(n, 'en'),
    }
    return loaded
  })()
  return loading
}

/** Resolves a country cell (ISO alpha-2, alpha-3, numeric or English name) to a region name. */
export function resolveCountry(world: WorldIndex, value: string): string | undefined {
  const v = value.trim()
  let numeric: string | undefined
  if (/^\d{1,3}$/.test(v)) numeric = v.padStart(3, '0')
  else if (/^[A-Za-z]{2}$/.test(v)) numeric = world.alpha2ToNumeric(v.toUpperCase())
  else if (/^[A-Za-z]{3}$/.test(v)) numeric = world.alpha3ToNumeric(v.toUpperCase())
  if (numeric) return world.byNumeric.get(numeric)
  const direct = world.byName.get(v.toLowerCase())
  if (direct) return direct
  const a2 = world.nameToAlpha2(v)
  return a2 ? world.byNumeric.get(world.alpha2ToNumeric(a2) ?? '') : undefined
}
