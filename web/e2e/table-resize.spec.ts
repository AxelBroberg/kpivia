// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test, type Page } from '@playwright/test'

import { mockApi } from './api-mock'

const id = '0190f2f0-0000-7000-8000-0000000000d1'

const result = {
  queryId: 'q1',
  columns: [
    { name: 'region', type: 'string', semantic: { role: 'dimension' } },
    { name: 'revenue', type: 'decimal', semantic: { role: 'measure' } },
  ],
  data: [
    ['Northern Europe', 'Southern Europe'],
    ['1200000', '40000'],
  ],
  rowCount: 2,
  truncated: false,
  durationMs: 5,
}

const document = {
  id,
  kind: 'document',
  collectionId: null,
  name: 'Sales',
  description: '',
  version: 1,
  createdBy: 'u',
  updatedBy: 'u',
  createdAt: '2026-01-01T00:00:00Z',
  updatedAt: '2026-01-01T00:00:00Z',
  definition: {
    schemaVersion: 1,
    queries: [
      { id: 'q1', name: 'Revenue', query: { kind: 'semantic', measures: ['orders.revenue'] } },
    ],
    reports: [
      {
        id: 'r1',
        name: 'Overview',
        layout: 'canvas',
        blocks: [
          {
            id: 'b1',
            type: 'table',
            kind: 'vertical',
            queryId: 'q1',
            x: 16,
            y: 16,
            w: 460,
            h: 260,
            assignment: { fields: ['region', 'revenue'] },
          },
        ],
      },
    ],
  },
}

async function openDocument(page: Page) {
  await mockApi(page)
  await page.route('**/api/v1/permissions/mine', (route) =>
    route.fulfill({
      json: {
        permissions: ['content.read', 'content.create', 'query.builder'].map((key) => ({
          key,
          description: key,
        })),
      },
    }),
  )
  await page.route(`**/api/v1/documents/${id}`, (route) => route.fulfill({ json: document }))
  await page.route(`**/api/v1/documents/${id}/queries/q1/run`, (route) =>
    route.fulfill({ json: result }),
  )
  await page.goto(`/documents/${id}`)
  await page.getByTestId('resize-col-region').waitFor()
}

const widthOf = async (page: Page, name: string) =>
  (await page.getByRole('columnheader', { name }).boundingBox())?.width ?? 0

/** Drags a grip with a finger in Chromium (the only engine that can emulate one), else the mouse. */
async function drag(page: Page, testId: string, dx: number, dy: number, browserName: string) {
  const box = await page.getByTestId(testId).first().boundingBox()
  if (!box) throw new Error(`no grip ${testId}`)
  const x = box.x + box.width / 2
  const y = box.y + box.height / 2
  if (browserName === 'chromium') {
    const cdp = await page.context().newCDPSession(page)
    const at = (k: number) => [{ x: x + dx * k, y: y + dy * k }]
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(0) })
    for (const k of [0.25, 0.5, 0.75, 1]) {
      await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(k) })
    }
    await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  } else {
    await page.mouse.move(x, y)
    await page.mouse.down()
    await page.mouse.move(x + dx, y + dy, { steps: 4 })
    await page.mouse.up()
  }
}

// Phones are too narrow to design a document page.
test.skip(({ viewport }) => (viewport?.width ?? 0) < 700)

test('a table column is resized both ways and the block stays put', async ({
  page,
  browserName,
}) => {
  await openDocument(page)
  const block = await page.getByTestId('block-b1').boundingBox()
  const region = await widthOf(page, 'region')
  const revenue = await widthOf(page, 'revenue')

  await drag(page, 'resize-col-region', -120, 0, browserName)
  await expect.poll(() => widthOf(page, 'region')).toBeLessThan(region - 100)
  expect(await widthOf(page, 'revenue')).toBeCloseTo(revenue, -1)

  const narrow = await widthOf(page, 'region')
  await drag(page, 'resize-col-region', 60, 0, browserName)
  await expect.poll(() => widthOf(page, 'region')).toBeGreaterThan(narrow + 40)
  expect(await page.getByTestId('block-b1').boundingBox()).toEqual(block)
})

test('dragging a row resizes every row', async ({ page, browserName }) => {
  await openDocument(page)
  const rows = page.locator('[data-testid="block-b1"] tbody tr')
  const before = (await rows.nth(1).boundingBox())?.height ?? 0
  await drag(page, 'resize-row-data', 0, 30, browserName)
  await expect
    .poll(async () => (await rows.nth(1).boundingBox())?.height)
    .toBeGreaterThan(before + 20)
})

test('two taps on a column edge fit its content', async ({ page }) => {
  await openDocument(page)
  await drag(page, 'resize-col-region', -200, 0, 'other')
  const clipped = () =>
    page
      .locator('[data-testid="block-b1"] td[data-col="region"]')
      .evaluateAll((cells) => cells.some((c) => c.scrollWidth > c.clientWidth))
  await expect.poll(clipped).toBe(true)
  const grip = page.getByTestId('resize-col-region')
  await grip.tap()
  await grip.tap()
  await expect.poll(clipped).toBe(false)
})
