// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  defaultValues,
  type DashboardFilter,
  type FilterValues,
} from '@/components/dashboard/filters'

/**
 * The initial filter values of an embedded dashboard: the dashboard's
 * defaults, overridden by the `filters` search parameter, a JSON object that
 * maps filter ids to values (set in the SharePoint property pane or the
 * Teams tab). Unknown ids and non-text values are ignored.
 */
export function embedFilterValues(
  filters: readonly DashboardFilter[],
  param: string | undefined,
): FilterValues {
  const values = defaultValues(filters)
  if (!param) return values
  let parsed: unknown
  try {
    parsed = JSON.parse(param)
  } catch {
    return values
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return values
  for (const f of filters) {
    const v = (parsed as Record<string, unknown>)[f.id]
    if (typeof v === 'string' && v.length <= 1000) values[f.id] = v
  }
  return values
}
