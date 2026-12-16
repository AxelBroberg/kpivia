// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { mkdirSync } from 'node:fs'
import path from 'node:path'

import { test } from '@playwright/test'

import { mockApi } from './api-mock'
import { SCREENS } from './screens'

/**
 * Screenshots of the key screens at each iPad size, for review. Only runs when
 * E2E_SCREENSHOTS names an output directory: `E2E_SCREENSHOTS=shots pnpm test:e2e screenshots`.
 */
const out = process.env.E2E_SCREENSHOTS

test.skip(!out, 'set E2E_SCREENSHOTS=<dir> to capture screenshots')

for (const screen of SCREENS) {
  test(`screenshot ${screen.name}`, async ({ page }, info) => {
    await mockApi(page)
    await page.goto(screen.path)
    await page.getByRole('main').waitFor()
    await page.waitForLoadState('networkidle')
    const dir = path.join(out ?? '.', info.project.name)
    mkdirSync(dir, { recursive: true })
    await page.screenshot({ path: path.join(dir, `${screen.name}.png`) })
  })
}

test('screenshot dashboard editor', async ({ page }, info) => {
  await mockApi(page)
  await page.goto(SCREENS[2].path)
  await page.getByRole('button', { name: 'Edit', exact: true }).tap()
  await page.getByRole('button', { name: 'Arrange card' }).first().waitFor()
  const dir = path.join(out ?? '.', info.project.name)
  mkdirSync(dir, { recursive: true })
  await page.screenshot({ path: path.join(dir, 'dashboard-editor.png') })
})

test('screenshot analysis grid', async ({ page }, info) => {
  await mockApi(page)
  await page.goto('/analysis')
  await page.getByRole('button', { name: /sample orders/i }).tap()
  await page.getByRole('grid').waitFor()
  const dir = path.join(out ?? '.', info.project.name)
  mkdirSync(dir, { recursive: true })
  await page.screenshot({ path: path.join(dir, 'analysis-grid.png') })
})
