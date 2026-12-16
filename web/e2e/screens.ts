// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ids } from './api-mock'

/** The main screens, one entry per area, shared by the layout and screenshot specs. */
export const SCREENS = [
  { name: 'home', path: '/' },
  { name: 'dashboards', path: '/dashboards' },
  { name: 'dashboard', path: `/dashboards/${ids.dashboard}` },
  { name: 'explore', path: '/explore' },
  { name: 'query-builder', path: '/explore/builder' },
  { name: 'sql-editor', path: '/explore/sql' },
  { name: 'models', path: '/models' },
  { name: 'model-editor', path: `/models/${ids.model}` },
  { name: 'data-sources', path: '/data-sources' },
  { name: 'apps', path: '/apps' },
  { name: 'input-tables', path: '/input-tables' },
  { name: 'schedules', path: '/schedules' },
  { name: 'admin', path: '/admin' },
  { name: 'admin-users', path: '/admin/users' },
  { name: 'account', path: '/account' },
] as const
