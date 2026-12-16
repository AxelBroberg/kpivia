// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import '@fontsource-variable/inter/wght.css'
import '../src/index.css'

import type { Decorator, Preview } from '@storybook/react-vite'
import { useEffect } from 'react'

import { AppProviders } from '../src/app-providers'
import { changeLanguage, isLanguage } from '../src/i18n'
import { createQueryClient } from '../src/router'

const queryClient = createQueryClient()

function AppContext({
  theme,
  locale,
  children,
}: {
  theme: 'light' | 'dark'
  locale: unknown
  children: React.ReactNode
}) {
  useEffect(() => {
    if (isLanguage(locale)) void changeLanguage(locale)
  }, [locale])

  return (
    <AppProviders key={theme} queryClient={queryClient} defaultTheme={theme}>
      <div className="bg-background p-6 text-foreground">{children}</div>
    </AppProviders>
  )
}

/** Applies the toolbar's theme and language, and the app's providers. */
const withAppContext: Decorator = (Story, context) => {
  const { theme, locale } = context.globals as { theme?: string; locale?: string }
  return (
    <AppContext theme={theme === 'dark' ? 'dark' : 'light'} locale={locale}>
      <Story />
    </AppContext>
  )
}

const preview: Preview = {
  decorators: [withAppContext],
  globalTypes: {
    theme: {
      description: 'Colour theme',
      toolbar: {
        title: 'Theme',
        icon: 'mirror',
        items: [
          { value: 'light', title: 'Light', icon: 'sun' },
          { value: 'dark', title: 'Dark', icon: 'moon' },
        ],
        dynamicTitle: true,
      },
    },
    locale: {
      description: 'Language',
      toolbar: {
        title: 'Language',
        icon: 'globe',
        items: [
          { value: 'en', title: 'English' },
          { value: 'sv', title: 'Svenska' },
        ],
        dynamicTitle: true,
      },
    },
  },
  initialGlobals: { theme: 'light', locale: 'en' },
  parameters: {
    layout: 'fullscreen',
    controls: { matchers: { color: /(background|color)$/i, date: /Date$/i } },
    // Fail the a11y panel (and Storybook's test runner) on any axe violation.
    a11y: { test: 'error' },
  },
  tags: ['autodocs'],
}

export default preview
