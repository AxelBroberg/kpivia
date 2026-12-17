// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useEffect } from 'react'

import { DEFAULT_PRODUCT_NAME, useBranding } from './branding-provider'

/**
 * Sets the document title to "<title> · <product name>" so screen readers
 * announce the page. The product name is "Kpivia" unless the instance is
 * white-labelled.
 */
export function useDocumentTitle(title: string) {
  const { productName } = useBranding()
  useEffect(() => {
    document.title =
      title === DEFAULT_PRODUCT_NAME || title === productName
        ? productName
        : `${title} · ${productName}`
  }, [title, productName])
}
