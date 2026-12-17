// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import '@fontsource-variable/inter/wght.css'
import './index.css'

import { RouterProvider } from '@tanstack/react-router'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { i18nReady } from './i18n'
import { applyInstanceDefault } from './i18n/instance-default'
import { AppProviders } from './app-providers'
import { registerServiceWorker } from './lib/pwa'
import { createAppRouter, createQueryClient } from './router'

const queryClient = createQueryClient()
const router = createAppRouter(queryClient)

const rootElement = document.getElementById('root')
if (!rootElement) {
  throw new Error('Root element #root not found')
}

await i18nReady

createRoot(rootElement).render(
  <StrictMode>
    <AppProviders queryClient={queryClient}>
      <RouterProvider router={router} />
    </AppProviders>
  </StrictMode>,
)

void applyInstanceDefault()
registerServiceWorker()
