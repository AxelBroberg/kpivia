// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { myPermissionsQueryOptions } from '@/api/access'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { cn } from '@/lib/utils'

import { visibleNavItems, type NavItem } from './nav-items'

interface SidebarNavProps {
  /** Icon-only rail: labels move into tooltips (and stay the accessible name). */
  collapsed?: boolean
  /** Called after a link is followed, e.g. to close the mobile sheet. */
  onNavigate?: () => void
}

/** The section links, shared by the desktop sidebar and the mobile sheet. */
export function SidebarNav({ collapsed = false, onNavigate }: SidebarNavProps) {
  const { t } = useTranslation()
  const permissions = useQuery(myPermissionsQueryOptions)
  const items = visibleNavItems(permissions.data)
  const groups = [
    items.filter((item) => item.group === 'main'),
    items.filter((item) => item.group === 'manage'),
  ].filter((group) => group.length > 0)

  return (
    <nav aria-label={t('shell.mainNavigation')} className="flex flex-col gap-4 px-2">
      {groups.map((items, index) => (
        <ul key={index} className="flex flex-col gap-0.5">
          {items.map((item) => (
            <li key={item.to}>
              <SidebarLink item={item} collapsed={collapsed} onNavigate={onNavigate} />
            </li>
          ))}
        </ul>
      ))}
    </nav>
  )
}

function SidebarLink({
  item,
  collapsed,
  onNavigate,
}: {
  item: NavItem
  collapsed: boolean
  onNavigate: (() => void) | undefined
}) {
  const { t } = useTranslation()
  const label = t(item.labelKey)
  const Icon = item.icon

  const link = (
    <Link
      to={item.to}
      activeOptions={{ exact: item.to === '/' }}
      onClick={onNavigate}
      className={cn(
        'group/link flex h-9 items-center gap-3 rounded-md px-2.5 text-sm font-medium text-sidebar-foreground/75 transition-colors duration-150 outline-none pointer-coarse:h-11',
        'hover:bg-sidebar-accent hover:text-sidebar-accent-foreground',
        'focus-visible:ring-2 focus-visible:ring-sidebar-ring',
        'aria-[current=page]:bg-sidebar-accent aria-[current=page]:text-sidebar-accent-foreground',
        collapsed && 'mx-auto justify-center px-0 pointer-coarse:w-11',
      )}
    >
      <Icon
        aria-hidden="true"
        className="size-4 shrink-0 text-sidebar-foreground/60 transition-colors group-hover/link:text-sidebar-foreground group-aria-[current=page]/link:text-brand"
      />
      <span className={cn('truncate', collapsed && 'sr-only')}>{label}</span>
    </Link>
  )

  if (!collapsed) return link
  return (
    <Tooltip>
      <TooltipTrigger asChild>{link}</TooltipTrigger>
      <TooltipContent side="right" sideOffset={8}>
        {label}
      </TooltipContent>
    </Tooltip>
  )
}
