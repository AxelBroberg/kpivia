// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute, redirect } from '@tanstack/react-router'

/**
 * Explore was retired in favour of documents (ADR-0029). The old address stays
 * so bookmarks and links still land somewhere useful: it replaces itself with the
 * new-document entry. Explore kept no state in its address, so there is none to carry over.
 */
export const Route = createFileRoute('/explore_/builder')({
  beforeLoad: () => {
    redirect({ to: '/documents/new', replace: true, throw: true })
  },
})
