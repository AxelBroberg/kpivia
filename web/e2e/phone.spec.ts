// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from '@playwright/test'

import { ids, mockApi } from './api-mock'

// Phone-only checks: the dashboard is one column of cards in reading order.
test.skip(({ viewport }) => (viewport?.width ?? 1000) >= 640, 'phones only')

test.beforeEach(async ({ page }) => {
  await mockApi(page)
  await page.goto(`/dashboards/${ids.dashboard}`)
  await page.getByRole('main').waitFor()
  await page.waitForLoadState('networkidle')
})

test('a dashboard stacks its cards in one column that fits the screen', async ({ page }) => {
  const canvas = page.getByTestId('dashboard-canvas')
  await expect(canvas).toHaveAttribute('data-layout', 'stacked')
  const width = page.viewportSize()?.width ?? 0
  const boxes = await canvas.locator('li').evaluateAll((els) =>
    els.map((el) => {
      const b = el.getBoundingClientRect()
      return { left: b.left, right: b.right }
    }),
  )
  expect(boxes.length).toBeGreaterThan(0)
  for (const b of boxes) {
    expect(b.left).toBeGreaterThanOrEqual(0)
    expect(b.right).toBeLessThanOrEqual(width)
  }
  // One column: every card starts at the same x.
  expect(new Set(boxes.map((b) => Math.round(b.left))).size).toBe(1)
})

test('cards can be reordered by tapping in edit mode', async ({ page }) => {
  await page.getByRole('button', { name: 'Edit' }).tap()
  await expect(page.getByTestId('dashboard-canvas')).toHaveAttribute('data-layout', 'stacked')
  await page.getByRole('button', { name: 'Arrange card' }).first().tap()
  await expect(page.getByRole('menuitem', { name: 'Move down' })).toBeVisible()
  // Sideways moves mean nothing in one column.
  await expect(page.getByRole('menuitem', { name: 'Move left' })).toHaveCount(0)
})
