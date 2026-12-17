// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createContext, use, useEffect, useState } from 'react'

import { brandingLogoUrl, brandingQueryOptions } from '@/api/branding'

import { applyBranding, type BrandingSettings } from './branding'

export const DEFAULT_PRODUCT_NAME = 'Kpivia'

interface BrandingContextValue {
  /** The product name to show: the instance's own, else "Kpivia". */
  productName: string
  /** URL of the custom logo, if one is set. */
  logoUrl: string | undefined
  /** Overrides from the page's URL (embedded pages), on top of the instance branding. */
  setOverrides: (overrides: BrandingSettings) => void
}

const BrandingContext = createContext<BrandingContextValue>({
  productName: DEFAULT_PRODUCT_NAME,
  logoUrl: undefined,
  setOverrides: () => undefined,
})

// eslint-disable-next-line react-refresh/only-export-components -- hook belongs with its provider
export function useBranding() {
  return use(BrandingContext)
}

/**
 * Applies the instance branding (colour, font) to the document and tells the
 * app the product name and logo. Failing to load it leaves the defaults.
 */
export function BrandingProvider({ children }: { children: React.ReactNode }) {
  const { data } = useQuery(brandingQueryOptions)
  const [overrides, setOverrides] = useState<BrandingSettings>({})

  const colour = overrides.primaryColor ?? data?.primaryColor
  // A colour from the URL replaces the instance's dark-theme colour too.
  const colourDark = overrides.primaryColor ? undefined : data?.primaryColorDark
  const font = overrides.font ?? data?.font
  useEffect(() => {
    applyBranding(document.documentElement, {
      primaryColor: colour,
      primaryColorDark: colourDark,
      font,
    })
  }, [colour, colourDark, font])

  const name = data?.productName
  const productName = name === undefined || name === '' ? DEFAULT_PRODUCT_NAME : name
  const logoUrl = data?.logoVersion ? brandingLogoUrl(data.logoVersion) : undefined
  const value: BrandingContextValue = { productName, logoUrl, setOverrides }
  return <BrandingContext value={value}>{children}</BrandingContext>
}
