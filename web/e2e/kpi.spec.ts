// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from '@playwright/test'

import { ids, mockApi } from './api-mock'

test('a long KPI value fits its card instead of being cut off', async ({ page }) => {
  await mockApi(page)
  await page.goto(`/dashboards/${ids.kpiDashboard}`)
  const values = page.locator('[data-kpi-value]')
  await expect(values).toHaveCount(2)
  for (const value of await values.all()) {
    await expect(value).toContainText('1')
    const fits = await value.evaluate((el) => {
      const range = document.createRange()
      range.selectNodeContents(el)
      const text = range.getBoundingClientRect()
      const card = el.closest('[class*="overflow-auto"]')?.getBoundingClientRect()
      return {
        text: Math.round(text.right),
        card: Math.round(card?.right ?? 0),
        scrolls:
          (el.closest('[class*="overflow-auto"]')?.scrollWidth ?? 0) >
          (el.closest('[class*="overflow-auto"]')?.clientWidth ?? 0),
      }
    })
    expect(fits.scrolls).toBe(false)
    expect(fits.text).toBeLessThanOrEqual(fits.card)
  }
})
