// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import '@testing-library/jest-dom/vitest'

import { cleanup } from '@testing-library/react'
import { afterEach } from 'vitest'

afterEach(() => {
  cleanup()
})

// jsdom does not implement scrolling; the router's scroll restoration calls it.
window.scrollTo = () => undefined

// jsdom lacks APIs that Radix UI and cmdk use for positioning and scrolling.
const noop = () => undefined
globalThis.ResizeObserver = class {
  observe = noop
  unobserve = noop
  disconnect = noop
}
Element.prototype.scrollIntoView = noop
Element.prototype.hasPointerCapture = () => false
Element.prototype.releasePointerCapture = noop
