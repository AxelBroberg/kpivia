// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  Boxes,
  CalendarClock,
  ChartColumn,
  FileText,
  LayoutPanelTop,
  Compass,
  Database,
  HardDrive,
  House,
  LayoutDashboard,
  AppWindow,
  Library,
  Network,
  Table2,
  ShieldCheck,
} from 'lucide-react'

/** Top-level sections, in sidebar order. `group` splits the sidebar lists. */
export const navItems = [
  { to: '/', labelKey: 'nav.home', icon: House, group: 'main' },
  { to: '/explore', labelKey: 'nav.explore', icon: Compass, group: 'main' },
  { to: '/dashboards', labelKey: 'nav.dashboards', icon: LayoutDashboard, group: 'main' },
  { to: '/apps', labelKey: 'nav.apps', icon: AppWindow, group: 'main' },
  { to: '/collections', labelKey: 'nav.collections', icon: Library, group: 'main' },
  { to: '/documents', labelKey: 'nav.documents', icon: LayoutPanelTop, group: 'main' },
  { to: '/reports', labelKey: 'nav.reports', icon: FileText, group: 'main' },
  { to: '/charts', labelKey: 'nav.charts', icon: ChartColumn, group: 'main' },
  { to: '/schedules', labelKey: 'nav.schedules', icon: CalendarClock, group: 'main' },
  { to: '/data-sources', labelKey: 'nav.dataSources', icon: Database, group: 'manage' },
  { to: '/extracts', labelKey: 'nav.extracts', icon: HardDrive, group: 'manage' },
  { to: '/models', labelKey: 'nav.models', icon: Boxes, group: 'manage' },
  { to: '/input-tables', labelKey: 'nav.inputTables', icon: Table2, group: 'manage' },
  { to: '/lineage', labelKey: 'nav.lineage', icon: Network, group: 'manage' },
  { to: '/admin', labelKey: 'nav.admin', icon: ShieldCheck, group: 'manage' },
] as const

export type NavItem = (typeof navItems)[number]
