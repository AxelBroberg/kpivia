// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import axe from 'axe-core'

/**
 * Runs axe-core against `context` and returns the violations. jsdom has no
 * layout engine, so colour contrast is checked in Storybook (a11y addon) and
 * in the browser instead.
 */
export async function axeViolations(context: Element | Document = document) {
  const results = await axe.run(context, {
    resultTypes: ['violations'],
    rules: { 'color-contrast': { enabled: false } },
  })
  return results.violations.map((v) => ({
    id: v.id,
    impact: v.impact,
    help: v.help,
    nodes: v.nodes.map((n) => n.html),
  }))
}
