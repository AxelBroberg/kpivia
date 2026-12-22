// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { lazy, Suspense, useCallback, useEffect, useState } from 'react'
import { useRouterState } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { Toaster } from '@/components/ui/sonner'
import { PageTip } from '@/help/page-tip'

import { AdminAlertNotice } from './admin-alert-notice'
import { AppSidebar } from './app-sidebar'
import { MobileNav } from './mobile-nav'
import { TopBar } from './top-bar'
import { SeatNotice } from './seat-notice'
import { UpdateNotice } from './update-notice'
import { WhatsNewNotice } from './whats-new-notice'

const loadCommandMenu = () => import('./command-menu')
const CommandMenu = lazy(loadCommandMenu)

const SIDEBAR_STORAGE_KEY = 'kpivia-sidebar-collapsed'

// Documents keep their own choice: they start collapsed, as the editor needs the width.
const DOCUMENT_SIDEBAR_STORAGE_KEY = 'kpivia-sidebar-collapsed-documents'

function readDocumentCollapsed() {
  try {
    return localStorage.getItem(DOCUMENT_SIDEBAR_STORAGE_KEY) !== 'false'
  } catch {
    return true
  }
}

function readCollapsed() {
  try {
    const stored = localStorage.getItem(SIDEBAR_STORAGE_KEY)
    if (stored !== null) return stored === 'true'
  } catch {
    // Fall through to the default.
  }
  // No saved choice: give the page the width on tablets in portrait.
  return globalThis.matchMedia('(min-width: 768px) and (max-width: 1023px)').matches
}

/**
 * Application frame: skip link, collapsible sidebar (a sheet on small
 * screens), top bar and the Cmd/Ctrl+K command palette around the page.
 */
export function AppShell({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  // The document editor needs the whole width: its panels and page sit side by side.
  const fullWidth = useRouterState({
    select: (st) => /^\/documents\/[^/]+/.test(st.location.pathname),
  })
  const [pageCollapsed, setPageCollapsed] = useState(readCollapsed)
  const [documentCollapsed, setDocumentCollapsed] = useState(readDocumentCollapsed)
  const collapsed = fullWidth ? documentCollapsed : pageCollapsed
  const [mobileNavOpen, setMobileNavOpen] = useState(false)
  const [commandOpen, setCommandOpen] = useState(false)
  // The palette's code is fetched on first use (or hover/focus of the trigger).
  const [commandMounted, setCommandMounted] = useState(false)

  const toggleCollapsed = useCallback(() => {
    const set = fullWidth ? setDocumentCollapsed : setPageCollapsed
    const key = fullWidth ? DOCUMENT_SIDEBAR_STORAGE_KEY : SIDEBAR_STORAGE_KEY
    set((value) => {
      try {
        localStorage.setItem(key, String(!value))
      } catch {
        // Not persisted.
      }
      return !value
    })
  }, [fullWidth])

  const openCommand = useCallback(() => {
    setCommandMounted(true)
    setCommandOpen(true)
  }, [])

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (!(event.metaKey || event.ctrlKey) || event.altKey || event.shiftKey) return
      const key = event.key.toLowerCase()
      if (key === 'k') {
        event.preventDefault()
        setCommandMounted(true)
        setCommandOpen((open) => !open)
      } else if (key === 'b') {
        event.preventDefault()
        toggleCollapsed()
      }
    }
    document.addEventListener('keydown', onKeyDown)
    return () => {
      document.removeEventListener('keydown', onKeyDown)
    }
  }, [toggleCollapsed])

  return (
    <div className="flex min-h-svh bg-background">
      <a
        href="#main-content"
        className="fixed top-2 left-2 z-[100] -translate-y-16 rounded-md bg-primary px-3 py-2 text-sm font-medium text-primary-foreground shadow-lg transition-transform focus:translate-y-0 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
      >
        {t('shell.skipToContent')}
      </a>

      <AppSidebar collapsed={collapsed} onToggleCollapsed={toggleCollapsed} />
      <MobileNav open={mobileNavOpen} onOpenChange={setMobileNavOpen} />

      <div className="flex min-w-0 flex-1 flex-col">
        <TopBar
          onOpenNavigation={() => {
            setMobileNavOpen(true)
          }}
          onOpenCommand={openCommand}
          onPrefetchCommand={() => void loadCommandMenu()}
        />
        <main id="main-content" tabIndex={-1} className="flex-1 outline-none">
          <div className={fullWidth ? 'w-full px-2 py-3 md:px-3' : 'w-full px-4 py-4 md:px-5'}>
            <AdminAlertNotice />
            <UpdateNotice />
            <SeatNotice />
            <WhatsNewNotice />
            <PageTip />
            {children}
          </div>
        </main>
      </div>

      {commandMounted && (
        <Suspense fallback={null}>
          <CommandMenu open={commandOpen} onOpenChange={setCommandOpen} />
        </Suspense>
      )}
      <Toaster position="bottom-right" />
    </div>
  )
}
