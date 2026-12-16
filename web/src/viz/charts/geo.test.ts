// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { getMap } from 'echarts/core'
import { describe, expect, it } from 'vitest'

// Imported on its own, as the lazily loaded map chunk is: the geometry must
// register even when no chart has loaded the ECharts setup module yet.
import { loadWorld, resolveCountry, WORLD_MAP } from './geo'

describe('world map', () => {
  it('registers the geometry with ECharts', async () => {
    await loadWorld()
    expect(getMap(WORLD_MAP)).toBeDefined()
  })

  it.each([
    ['SE', 'Sweden'],
    ['swe', 'Sweden'],
    ['752', 'Sweden'],
    ['Sweden', 'Sweden'],
    ['United States of America', 'United States of America'],
    ['US', 'United States of America'],
  ])('resolves %s', async (value, name) => {
    const world = await loadWorld()
    expect(resolveCountry(world, value)).toBe(name)
  })

  it('returns undefined for unknown values', async () => {
    expect(resolveCountry(await loadWorld(), 'Atlantis')).toBeUndefined()
  })
})
