// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Registers the service worker (public/sw.js), which caches the application
 * shell so the installed app opens offline. Production builds on secure
 * origins only; development keeps Vite's own module reloading.
 */
export function registerServiceWorker(
  nav: Pick<Navigator, 'serviceWorker'> | undefined = typeof navigator === 'undefined'
    ? undefined
    : navigator,
  enabled: boolean = import.meta.env.PROD,
): void {
  if (!enabled || !nav?.serviceWorker) return
  const register = () => {
    nav.serviceWorker.register('/sw.js', { scope: '/' }).catch(() => {
      // The app works without it; there is nothing to tell the user.
    })
  }
  if (document.readyState === 'complete') register()
  else window.addEventListener('load', register, { once: true })
}
