// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useEffect } from 'react'

/** Sets the document title to "<title> · Kpivia" so screen readers announce the page. */
export function useDocumentTitle(title: string) {
  useEffect(() => {
    document.title = title === 'Kpivia' ? title : `${title} · Kpivia`
  }, [title])
}
