// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test, type Page } from '@playwright/test'

import { ids, mockApi } from './api-mock'

// A distinctive value of the mocked card result (1234567890.12) and the dashboard name.
const SECRET_DATA = '1234567890'
const NAME = 'Key figures'

/** Everything in the offline database as one string, for the "not in the clear" check. */
async function rawDatabase(page: Page): Promise<string | null> {
  return page.evaluate(async () => {
    // Opening a missing database would create an empty one under the app.
    if (!(await indexedDB.databases()).some((d) => d.name === 'kpivia-offline')) return null
    return new Promise<string | null>((resolve) => {
      const open = indexedDB.open('kpivia-offline')
      open.onerror = () => {
        resolve(null)
      }
      open.onsuccess = () => {
        const db = open.result
        const reads = ['meta', 'snapshots'].map(
          (name) =>
            new Promise<string>((done) => {
              const all = db.transaction(name).objectStore(name).getAll()
              all.onsuccess = () => {
                done(
                  JSON.stringify(all.result, (_k, v: unknown) =>
                    v instanceof ArrayBuffer
                      ? Array.from(new Uint8Array(v)).join(',')
                      : v instanceof Uint8Array
                        ? Array.from(v).join(',')
                        : v instanceof CryptoKey
                          ? 'CryptoKey'
                          : v,
                  ),
                )
              }
            }),
        )
        void Promise.all(reads).then((r) => {
          db.close()
          resolve(r.join('\n'))
        })
      }
    })
  })
}

async function saveSnapshot(page: Page) {
  await page.goto(`/dashboards/${ids.kpiDashboard}`)
  await page.getByRole('main').waitFor()
  // The worker must control the page and have the shell cached before going offline.
  await page.evaluate(() => navigator.serviceWorker.ready)
  await expect
    .poll(() =>
      page.evaluate(async () => (await (await caches.open('kpivia-shell-v1')).keys()).length > 20),
    )
    .toBe(true)
  await expect
    .poll(async () => (await rawDatabase(page))?.includes('"iv"') ?? false, { timeout: 15_000 })
    .toBe(true)
}

test('a dashboard is kept encrypted and opens offline from the saved copy', async ({
  page,
  context,
}) => {
  await mockApi(page)
  await saveSnapshot(page)

  const raw = (await rawDatabase(page)) ?? ''
  expect(raw).not.toContain(SECRET_DATA)
  expect(raw).not.toContain(NAME)

  // Lose the connection and open the app again: the sign-in check cannot run.
  await context.setOffline(true)
  await page.unroute('**/api/**')
  await page.goto(`/dashboards/${ids.kpiDashboard}`)
  await expect(page).toHaveURL(/\/offline/)
  await page.getByRole('link', { name: new RegExp(NAME) }).click()
  await expect(page.getByRole('heading', { level: 1, name: NAME })).toBeVisible()
  await expect(page.getByText(/Offline copy saved/)).toBeVisible()
  await context.setOffline(false)
})

test('signing out deletes the saved copies and the key', async ({ page }) => {
  await mockApi(page)
  await saveSnapshot(page)
  await page.getByRole('button', { name: /Account/ }).click()
  await page.getByRole('menuitem', { name: 'Sign out' }).click()
  await expect(page).toHaveURL(/\/login/)
  await expect
    .poll(() =>
      page.evaluate(async () =>
        (await indexedDB.databases()).some((d) => d.name === 'kpivia-offline'),
      ),
    )
    .toBe(false)
})
