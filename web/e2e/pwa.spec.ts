// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test } from '@playwright/test'

import { mockApi } from './api-mock'

test.use({ serviceWorkers: 'allow' })

test('is installable: manifest and icons are linked and served', async ({ page, request }) => {
  await mockApi(page)
  await page.goto('/')
  const href = await page.locator('link[rel="manifest"]').getAttribute('href')
  expect(href).toBe('/manifest.webmanifest')
  const manifest = (await (await request.get('/manifest.webmanifest')).json()) as {
    display: string
    icons: { src: string }[]
  }
  expect(manifest.display).toBe('standalone')
  for (const icon of manifest.icons) {
    expect((await request.get(icon.src)).ok()).toBe(true)
  }
})

test('the shell opens offline and the worker never caches the API', async ({
  page,
  context,
  browserName,
}) => {
  // No API mock: page.route cannot see requests of a page a worker controls
  // (WebKit), and the public sign-in page needs no session to render.
  await page.goto('/login')
  await expect(page.locator('#root')).not.toBeEmpty()
  await page.evaluate(() => navigator.serviceWorker.ready)
  // Reload once so the worker controls the page and has cached the shell.
  await page.reload()
  await expect(page.locator('#root')).not.toBeEmpty()
  await page.evaluate(() => navigator.serviceWorker.ready)

  const cached = await page.evaluate(async () => {
    const urls: string[] = []
    for (const name of await caches.keys()) {
      for (const req of await (await caches.open(name)).keys()) urls.push(new URL(req.url).pathname)
    }
    return urls
  })
  expect(cached).toContain('/')
  expect(cached.some((u) => u.startsWith('/api/'))).toBe(false)

  // Playwright's WebKit cannot reload an offline page (internal error); the
  // cache contents above are checked everywhere, the offline reload in Chromium.
  test.skip(browserName === 'webkit', 'offline reload is not supported by Playwright WebKit')
  await context.setOffline(true)
  await page.reload()
  await expect(page.locator('#root')).not.toBeEmpty()
  await context.setOffline(false)
})
