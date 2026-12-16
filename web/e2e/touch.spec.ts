// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from '@playwright/test'

import { ids, mockApi } from './api-mock'

test.beforeEach(async ({ page }) => {
  await mockApi(page)
})

test('viewport allows the page to extend under the Safari toolbars', async ({ page }) => {
  await page.goto('/')
  const content = await page.locator('meta[name="viewport"]').getAttribute('content')
  expect(content).toContain('width=device-width')
  expect(content).toContain('viewport-fit=cover')
  expect(content).not.toContain('user-scalable=no')
})

test('navigation works by tapping, at every width', async ({ page }) => {
  await page.goto('/')
  const width = page.viewportSize()?.width ?? 0
  if (width < 768) {
    // Split View: the sidebar is a sheet behind the menu button.
    await page.getByRole('button', { name: 'Open navigation' }).tap()
    await page.getByRole('link', { name: 'Dashboards' }).tap()
    await expect(page.getByRole('dialog')).toBeHidden()
  } else {
    await page.getByRole('link', { name: 'Dashboards' }).tap()
  }
  await expect(page.getByRole('heading', { level: 1, name: 'Dashboards' })).toBeVisible()
})

test('the command palette opens by tap and picks a result by tap', async ({ page }) => {
  await page.goto('/')
  await page.getByRole('button', { name: /Search or jump to/ }).tap()
  await expect(page.getByRole('dialog')).toBeVisible()
  await page
    .getByRole('option', { name: /Dashboards/ })
    .first()
    .tap()
  await expect(page).toHaveURL(/\/dashboards/)
})

test('dialogs stay inside the visible viewport', async ({ page }) => {
  await page.goto('/data-sources')
  await page
    .getByRole('button', { name: /add data source|new data source/i })
    .first()
    .tap()
  const dialog = page.getByRole('dialog')
  await expect(dialog).toBeVisible()
  const box = await dialog.boundingBox()
  const viewport = page.viewportSize()
  expect(box).not.toBeNull()
  expect(box?.y ?? -1).toBeGreaterThanOrEqual(0)
  expect((box?.y ?? 0) + (box?.height ?? 0)).toBeLessThanOrEqual(viewport?.height ?? 0)
  expect((box?.x ?? 0) + (box?.width ?? 0)).toBeLessThanOrEqual(viewport?.width ?? 0)
})

test.describe('dashboard editing with touch', () => {
  test.beforeEach(async ({ page }) => {
    // Below 640px the grid gives way to one stacked column (touch-tools.spec.ts).
    test.skip((page.viewportSize()?.width ?? 0) < 640, 'stacked layout has no free-form grid')
    await page.goto(`/dashboards/${ids.dashboard}`)
    await page.getByRole('button', { name: 'Edit', exact: true }).tap()
  })

  test('the resize corner is visible without hover and finger-sized', async ({ page }) => {
    const handle = page.locator('.react-resizable-handle').first()
    await expect(handle).toBeVisible()
    expect(await handle.evaluate((el) => getComputedStyle(el).opacity)).toBe('1')
    const box = await handle.boundingBox()
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(44)
    expect(box?.height ?? 0).toBeGreaterThanOrEqual(44)
  })

  test('the drag handle does not scroll the page', async ({ page }) => {
    const handle = page.locator('.dashboard-drag-handle').first()
    expect(await handle.evaluate((el) => getComputedStyle(el).touchAction)).toBe('none')
    const box = await handle.boundingBox()
    expect(box?.width ?? 0).toBeGreaterThanOrEqual(44)
  })

  test('cards can be moved and resized with taps (no dragging needed)', async ({ page }) => {
    const card = (name: string) => page.locator('.react-grid-item', { hasText: name })
    const top = async (name: string) => (await card(name).boundingBox())?.y ?? 0
    expect(await top('Targets')).toBeGreaterThan(await top('Notes'))

    await card('Targets').getByRole('button', { name: 'Arrange card' }).tap()
    await page.getByRole('menuitem', { name: 'Move up' }).tap()
    await expect.poll(async () => (await top('Targets')) < (await top('Notes'))).toBe(true)

    const width = async () => (await card('Risks').boundingBox())?.width ?? 0
    const before = await width()
    await card('Risks').getByRole('button', { name: 'Arrange card' }).tap()
    await page.getByRole('menuitem', { name: 'Wider' }).tap()
    await expect.poll(width).toBeGreaterThan(before)
  })
})

test('the sidebar starts collapsed on a portrait tablet and expands by tap', async ({ page }) => {
  const width = page.viewportSize()?.width ?? 0
  test.skip(width < 768 || width >= 1024, 'only the portrait tablet range')
  await page.goto('/')
  const toggle = page.getByRole('button', { name: /sidebar/i }).first()
  await expect(toggle).toBeVisible()
  const before = (await page.locator('aside').first().boundingBox())?.width ?? 0
  await toggle.tap()
  await expect
    .poll(async () => (await page.locator('aside').first().boundingBox())?.width ?? 0)
    .toBeGreaterThan(before)
})
