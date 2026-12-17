// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  Boxes,
  CalendarClock,
  ChartColumn,
  FileText,
  LayoutPanelTop,
  Database,
  HardDrive,
  House,
  LayoutDashboard,
  AppWindow,
  Library,
  Network,
  Table2,
  ShieldCheck,
  Sigma,
} from 'lucide-react'

/**
 * Top-level sections, in sidebar order. `group` splits the sidebar lists.
 * `anyOf` lists the permissions that make a section useful: it is hidden
 * unless the caller holds one of them (the server still decides).
 */
export const navItems = [
  { to: '/', labelKey: 'nav.home', icon: House, group: 'main' },
  { to: '/analysis', labelKey: 'nav.analysis', icon: Sigma, group: 'main' },
  { to: '/dashboards', labelKey: 'nav.dashboards', icon: LayoutDashboard, group: 'main' },
  { to: '/apps', labelKey: 'nav.apps', icon: AppWindow, group: 'main' },
  { to: '/collections', labelKey: 'nav.collections', icon: Library, group: 'main' },
  { to: '/documents', labelKey: 'nav.documents', icon: LayoutPanelTop, group: 'main' },
  { to: '/reports', labelKey: 'nav.reports', icon: FileText, group: 'main' },
  { to: '/charts', labelKey: 'nav.charts', icon: ChartColumn, group: 'main' },
  { to: '/schedules', labelKey: 'nav.schedules', icon: CalendarClock, group: 'main' },
  {
    to: '/data-sources',
    labelKey: 'nav.dataSources',
    icon: Database,
    group: 'manage',
    anyOf: ['datasources.read'],
  },
  {
    to: '/extracts',
    labelKey: 'nav.extracts',
    icon: HardDrive,
    group: 'manage',
    anyOf: ['extracts.read'],
  },
  {
    to: '/models',
    labelKey: 'nav.models',
    icon: Boxes,
    group: 'manage',
    anyOf: ['query.builder', 'models.manage'],
  },
  {
    to: '/input-tables',
    labelKey: 'nav.inputTables',
    icon: Table2,
    group: 'manage',
    anyOf: ['input.read'],
  },
  { to: '/lineage', labelKey: 'nav.lineage', icon: Network, group: 'manage' },
  {
    to: '/admin',
    labelKey: 'nav.admin',
    icon: ShieldCheck,
    group: 'manage',
    anyOf: [
      'settings.manage',
      'users.read',
      'users.manage',
      'roles.manage',
      'groups.manage',
      'tokens.manage',
      'audit.read',
      'policies.manage',
      'schedules.admin',
      'datasources.manage',
      'extracts.manage',
      'input.manage',
      'models.manage',
    ],
  },
] as const satisfies readonly NavSpec[]

interface NavSpec {
  to: string
  labelKey: string
  icon: unknown
  group: 'main' | 'manage'
  anyOf?: readonly string[]
}

export type NavItem = (typeof navItems)[number]

/** The sections the caller may use; sections with `anyOf` stay hidden until permissions are known. */
export function visibleNavItems(permissions: readonly string[] | undefined): readonly NavItem[] {
  return navItems.filter((item) => {
    const anyOf: readonly string[] | undefined = 'anyOf' in item ? item.anyOf : undefined
    return !anyOf || anyOf.some((p) => permissions?.includes(p))
  })
}
