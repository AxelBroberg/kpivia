// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it, vi } from 'vitest'

import { registerServiceWorker } from './pwa'

describe('registerServiceWorker', () => {
  it('registers /sw.js at the site root when enabled', () => {
    const register = vi.fn().mockResolvedValue(undefined)
    registerServiceWorker({ serviceWorker: { register } } as unknown as Navigator, true)
    expect(register).toHaveBeenCalledWith('/sw.js', { scope: '/' })
  })

  it('does nothing in development', () => {
    const register = vi.fn()
    registerServiceWorker({ serviceWorker: { register } } as unknown as Navigator, false)
    expect(register).not.toHaveBeenCalled()
  })

  it('does nothing where service workers are missing', () => {
    expect(() => {
      registerServiceWorker({} as Navigator, true)
    }).not.toThrow()
  })
})
