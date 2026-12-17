// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { type QueryClient, QueryClientProvider } from '@tanstack/react-query'

import { TooltipProvider } from '@/components/ui/tooltip'
import { BrandingProvider } from '@/lib/branding-provider'
import { type Theme, ThemeProvider } from '@/lib/theme'

import './i18n'

interface AppProvidersProps {
  queryClient: QueryClient
  defaultTheme?: Theme
  children: React.ReactNode
}

/** Context providers shared by the app, tests and Storybook. */
export function AppProviders({ queryClient, defaultTheme, children }: AppProvidersProps) {
  return (
    <QueryClientProvider client={queryClient}>
      <ThemeProvider defaultTheme={defaultTheme}>
        <BrandingProvider>
          <TooltipProvider delayDuration={300}>{children}</TooltipProvider>
        </BrandingProvider>
      </ThemeProvider>
    </QueryClientProvider>
  )
}
