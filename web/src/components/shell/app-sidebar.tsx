// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Link } from '@tanstack/react-router'
import { PanelLeftClose, PanelLeftOpen } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { isApplePlatform } from '@/lib/platform'
import { cn } from '@/lib/utils'

import { useBranding } from '@/lib/branding-provider'

import { Logo } from './logo'
import { SidebarNav } from './sidebar-nav'

interface AppSidebarProps {
  collapsed: boolean
  onToggleCollapsed: () => void
}

/** Desktop sidebar (md and up). On small screens the same nav opens in a sheet. */
export function AppSidebar({ collapsed, onToggleCollapsed }: AppSidebarProps) {
  const { t } = useTranslation()
  const { productName } = useBranding()
  const toggleLabel = collapsed ? t('shell.expandSidebar') : t('shell.collapseSidebar')
  const shortcut = isApplePlatform() ? '⌘B' : 'Ctrl+B'

  return (
    <aside
      data-collapsed={collapsed}
      className={cn(
        'sticky top-0 hidden h-svh shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground transition-[width] duration-200 ease-snappy md:flex',
        collapsed ? 'w-sidebar-collapsed' : 'w-sidebar',
      )}
    >
      <div className={cn('flex h-topbar items-center gap-2 px-3', collapsed && 'justify-center')}>
        <Link
          to="/"
          className="flex items-center justify-center gap-2 rounded-md text-base font-semibold tracking-tight outline-none focus-visible:ring-2 focus-visible:ring-sidebar-ring pointer-coarse:min-h-11 pointer-coarse:min-w-11"
        >
          <Logo />
          <span className={cn(collapsed && 'sr-only')}>{productName}</span>
        </Link>
      </div>

      <div className="flex-1 overflow-y-auto py-2">
        <SidebarNav collapsed={collapsed} />
      </div>

      <div className={cn('flex p-2', collapsed ? 'justify-center' : 'justify-end')}>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              variant="ghost"
              size="icon-sm"
              onClick={onToggleCollapsed}
              aria-label={toggleLabel}
              aria-expanded={!collapsed}
              aria-keyshortcuts={isApplePlatform() ? 'Meta+B' : 'Control+B'}
              className="text-sidebar-foreground/70 hover:bg-sidebar-accent"
            >
              {collapsed ? (
                <PanelLeftOpen aria-hidden="true" />
              ) : (
                <PanelLeftClose aria-hidden="true" />
              )}
            </Button>
          </TooltipTrigger>
          <TooltipContent side="right" sideOffset={8}>
            {toggleLabel} <kbd className="ml-1 font-sans opacity-70">{shortcut}</kbd>
          </TooltipContent>
        </Tooltip>
      </div>
    </aside>
  )
}
