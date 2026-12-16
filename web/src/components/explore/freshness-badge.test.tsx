// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'

import { AppProviders } from '@/app-providers'
import { createQueryClient } from '@/router'

import { FreshnessBadge } from './freshness-badge'

function show(freshness: Parameters<typeof FreshnessBadge>[0]['freshness']) {
  return render(
    <AppProviders queryClient={createQueryClient()}>
      <FreshnessBadge freshness={freshness} />
    </AppProviders>,
  )
}

describe('FreshnessBadge', () => {
  it('shows when an extract answered', () => {
    show({ mode: 'extract', refreshedAt: '2026-12-16T01:00:00Z' })
    expect(screen.getByText(/^Extract, as of /)).toBeVisible()
  })

  it('shows nothing for live or missing freshness', () => {
    const { container } = show({ mode: 'live' })
    expect(container).toBeEmptyDOMElement()
    const none = show(undefined)
    expect(none.container).toBeEmptyDOMElement()
  })
})
