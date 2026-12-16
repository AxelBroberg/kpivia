// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from '@playwright/test'

import { ids, mockApi } from './api-mock'

test.beforeEach(async ({ page }) => {
  await mockApi(page)
})

async function openSampleGrid(page: import('@playwright/test').Page) {
  await page.goto('/analysis')
  await page.getByRole('button', { name: /sample orders/i }).tap()
  await page.getByRole('grid').waitFor()
}

test.describe('spreadsheet grid', () => {
  test('a tap selects a cell and "Extend selection" selects a range without Shift', async ({
    page,
  }) => {
    await openSampleGrid(page)
    const selected = page.locator('[role="gridcell"][aria-selected="true"]')
    await page.locator('[data-cell="1:1"]').tap()
    await expect(selected).toHaveCount(1)

    await page.getByRole('button', { name: 'Extend selection' }).tap()
    await page.locator('[data-cell="3:2"]').tap()
    await expect(selected).toHaveCount(3 * 2)

    await page.getByRole('button', { name: 'Select all' }).tap()
    await expect(selected.first()).toBeVisible()
    expect(await selected.count()).toBeGreaterThan(6)
  })

  test('copy works from a button, no keyboard needed', async ({ page }) => {
    await openSampleGrid(page)
    await page.locator('[data-cell="0:0"]').tap()
    await page.getByRole('button', { name: 'Copy', exact: true }).tap()
    await expect(page.getByRole('status').filter({ hasText: 'Copied' })).toBeVisible()
  })

  test('rows are finger-sized', async ({ page }) => {
    await openSampleGrid(page)
    const box = await page.locator('[data-cell="2:0"]').boundingBox()
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44)
  })
})

test('the SQL editor tells iPadOS not to autocorrect or capitalise', async ({ page }) => {
  await page.goto('/explore/sql')
  const editor = page.locator('.cm-content')
  await expect(editor).toBeVisible()
  await expect(editor).toHaveAttribute('autocapitalize', 'off')
  await expect(editor).toHaveAttribute('autocorrect', 'off')
  await expect(editor).toHaveAttribute('spellcheck', 'false')
  await editor.tap()
  await page.keyboard.type('select 1')
  await expect(editor).toContainText('select 1')
  expect(
    await editor.evaluate((el) => parseFloat(getComputedStyle(el).fontSize)),
  ).toBeGreaterThanOrEqual(16)
})

test.describe('dashboard on narrow screens', () => {
  test('cards stack in one column below 640px and can be reordered by tap', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 844 })
    await page.goto(`/dashboards/${ids.dashboard}`)
    const canvas = page.getByTestId('dashboard-canvas')
    await expect(canvas).toHaveAttribute('data-layout', 'stacked')
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)

    const tops = async () =>
      Promise.all(
        ['Notes', 'Targets', 'Risks'].map(
          async (name) => (await canvas.locator('li', { hasText: name }).boundingBox())?.y ?? 0,
        ),
      )
    const [notes, targets, risks] = await tops()
    expect(notes).toBeLessThan(targets)
    expect(targets).toBeLessThan(risks)

    await page.getByRole('button', { name: 'Edit', exact: true }).tap()
    await canvas
      .locator('li', { hasText: 'Risks' })
      .getByRole('button', { name: 'Arrange card' })
      .tap()
    // Only moving up and down means anything in one column.
    await expect(page.getByRole('menuitem')).toHaveCount(2)
    await page.getByRole('menuitem', { name: 'Move up' }).tap()
    await expect
      .poll(async () => {
        const [, t, r] = await tops()
        return r < t
      })
      .toBe(true)
  })

  test('a tablet keeps the free-form grid', async ({ page }) => {
    await page.setViewportSize({ width: 820, height: 1180 })
    await page.goto(`/dashboards/${ids.dashboard}`)
    await expect(page.getByTestId('dashboard-canvas')).toHaveAttribute('data-layout', 'grid')
  })
})
