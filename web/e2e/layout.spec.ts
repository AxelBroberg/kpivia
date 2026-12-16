// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { expect, test, type Page } from '@playwright/test'

import { ids, mockApi } from './api-mock'
import { SCREENS } from './screens'

/** Visible controls whose tap target is smaller than a finger needs. */
async function smallTargets(page: Page) {
  return page.evaluate(() => {
    const out: string[] = []
    const controls = document.querySelectorAll(
      'button, a[href], select, textarea, [role="tab"], [role="menuitem"], input:not([type="hidden"])',
    )
    for (const el of controls) {
      const box = el.getBoundingClientRect()
      if (box.width === 0 || box.height === 0) continue
      const style = getComputedStyle(el)
      if (style.visibility === 'hidden' || style.opacity === '0') continue
      // Off-screen skip link; a card whose link stretches over the whole card.
      if (
        el.closest('[class*="-translate-y-16"]') ||
        el.getAttribute('class')?.includes('after:inset-0')
      )
        continue
      const isCheck = el instanceof HTMLInputElement && ['checkbox', 'radio'].includes(el.type)
      const min = isCheck ? 24 : 44 // WCAG 2.2 AA 2.5.8 for native checks, Apple HIG otherwise
      if (box.width < min - 0.5 || box.height < min - 0.5) {
        const name = el.getAttribute('aria-label') ?? (el.textContent || el.tagName)
        out.push(
          `${el.tagName.toLowerCase()} "${name.trim().slice(0, 30)}" ${Math.round(box.width)}x${Math.round(box.height)}`,
        )
      }
    }
    return out
  })
}

for (const screen of SCREENS) {
  test.describe(screen.name, () => {
    test.beforeEach(async ({ page }) => {
      await mockApi(page)
      await page.goto(screen.path)
      await page.getByRole('main').waitFor()
      await page.waitForLoadState('networkidle')
    })

    test('has no horizontal page scroll', async ({ page }) => {
      const overflow = await page.evaluate(
        () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
      )
      expect(overflow).toBeLessThanOrEqual(0)
    })

    test('never scrolls sideways while it loads', async ({ page }) => {
      // A transient overflow (an animation from a default width) flashes
      // scrollbars on tablets; sample every frame from the first paint.
      await page.addInitScript(() => {
        const w = window as unknown as { maxOverflow: number }
        w.maxOverflow = 0
        const tick = () => {
          const de = document.documentElement
          w.maxOverflow = Math.max(w.maxOverflow, de.scrollWidth - de.clientWidth)
          requestAnimationFrame(tick)
        }
        requestAnimationFrame(tick)
      })
      await page.goto(screen.path)
      await page.getByRole('main').waitFor()
      await page.waitForTimeout(1000)
      expect(
        await page.evaluate(() => (window as unknown as { maxOverflow: number }).maxOverflow),
      ).toBeLessThanOrEqual(0)
    })

    test('controls are finger-sized', async ({ page }) => {
      expect(await smallTargets(page)).toEqual([])
    })

    test('fields do not trigger Safari zoom (16px minimum)', async ({ page }) => {
      const small = await page.evaluate(() =>
        [
          ...document.querySelectorAll(
            'input:not([type="checkbox"], [type="radio"]), select, textarea',
          ),
        ]
          .filter((el) => el.getBoundingClientRect().width > 0)
          .filter((el) => parseFloat(getComputedStyle(el).fontSize) < 16)
          .map((el) => el.getAttribute('aria-label') ?? el.tagName),
      )
      expect(small).toEqual([])
    })
  })
}

test.describe('sign-in', () => {
  test('fits, has finger-sized controls and no zoom-triggering fields', async ({ page }) => {
    await mockApi(page, { signedOut: true })
    await page.goto('/login')
    await page.getByRole('button', { name: /sign in/i }).waitFor()
    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    )
    expect(overflow).toBeLessThanOrEqual(0)
    expect(await smallTargets(page)).toEqual([])
    const email = page.getByLabel(/email/i).first()
    expect(
      await email.evaluate((el) => parseFloat(getComputedStyle(el).fontSize)),
    ).toBeGreaterThanOrEqual(16)
  })
})

test.describe('screens that need a tap to reach', () => {
  const overflow = (page: Page) =>
    page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)

  test('dashboard editor fits and its controls are finger-sized', async ({ page }) => {
    await mockApi(page)
    await page.goto(`/dashboards/${ids.dashboard}`)
    await page.getByRole('button', { name: 'Edit', exact: true }).tap()
    await page.getByRole('button', { name: 'Arrange card' }).first().waitFor()
    expect(await overflow(page)).toBeLessThanOrEqual(0)
    expect(await smallTargets(page)).toEqual([])
  })

  test('analysis grid fits and its controls are finger-sized', async ({ page }) => {
    await mockApi(page)
    await page.goto('/analysis')
    await page.getByRole('button', { name: /sample orders/i }).tap()
    await page.getByRole('grid').waitFor()
    expect(await overflow(page)).toBeLessThanOrEqual(0)
    expect(await smallTargets(page)).toEqual([])
  })
})
