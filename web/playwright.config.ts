// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defineConfig, devices } from '@playwright/test'

/**
 * Tablet end-to-end tests: the built UI served by `vite preview`, the API
 * mocked in the browser (e2e/api-mock.ts), run with iPad device profiles.
 *
 * CI uses WebKit, the engine behind every browser on iPadOS. Where WebKit is
 * not installed, E2E_BROWSER=chromium runs the same profiles (viewport, touch,
 * device pixel ratio, user agent) in Chromium for a quick local check.
 */
const useChromium = process.env.E2E_BROWSER === 'chromium'

/**
 * iPad profile: Playwright's iPad device (touch, mobile, device pixel ratio,
 * Safari user agent) at the real CSS viewport of a model in full screen.
 */
function ipad(width: number, height: number, scale = 2) {
  const { userAgent, isMobile, hasTouch } = devices['iPad (gen 11)']
  return {
    userAgent,
    isMobile,
    hasTouch,
    viewport: { width, height },
    screen: { width, height },
    deviceScaleFactor: scale,
    ...(useChromium ? {} : { defaultBrowserType: 'webkit' as const }),
  }
}

/**
 * Phone profile: the narrowest supported width (360 px) and an iPhone 15, with
 * touch, a mobile viewport and a Safari user agent (WebKit in CI).
 */
function phone(width: number, height: number) {
  const { userAgent, isMobile, hasTouch, deviceScaleFactor } = devices['iPhone 15']
  return {
    userAgent,
    isMobile,
    hasTouch,
    viewport: { width, height },
    screen: { width, height },
    deviceScaleFactor,
    ...(useChromium ? {} : { defaultBrowserType: 'webkit' as const }),
  }
}

export default defineConfig({
  testDir: './e2e',
  outputDir: './e2e/.results',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? [['github'], ['html', { open: 'never' }]] : 'list',
  use: {
    baseURL: 'http://127.0.0.1:4173',
    trace: 'off',
    // The API is mocked with page.route, which a service worker would bypass.
    // Only the PWA specs turn the worker on.
    serviceWorkers: 'block',
    locale: 'en-GB',
    timezoneId: 'Europe/Stockholm',
  },
  projects: [
    // iPad 10th/11th gen (A16 / A18) and mini, the common school and office models.
    { name: 'ipad-portrait', use: ipad(820, 1180) },
    { name: 'ipad-landscape', use: ipad(1180, 820) },
    { name: 'ipad-mini-portrait', use: ipad(744, 1133) },
    // iPad Pro 13" landscape: the widest tablet layout.
    { name: 'ipad-pro-landscape', use: ipad(1376, 1032) },
    // Split View / Slide Over: Safari gets a narrow, phone-like column.
    { name: 'ipad-split-view', use: ipad(507, 1080) },
    // Phones: 360 px is the narrowest supported width (WCAG 1.4.10 reflow).
    { name: 'phone-360', use: phone(360, 740) },
    { name: 'phone-iphone', use: phone(393, 852) },
  ],
  webServer: {
    command: 'pnpm exec vite preview --host 127.0.0.1 --port 4173 --strictPort',
    url: 'http://127.0.0.1:4173',
    reuseExistingServer: !process.env.CI,
    timeout: 60_000,
  },
})
