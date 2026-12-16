// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

export const CRON_PRESETS = [
  { id: 'daily', cron: '0 8 * * *' },
  { id: 'weekdays', cron: '0 8 * * 1-5' },
  { id: 'mondays', cron: '0 8 * * 1' },
  { id: 'hourly', cron: '0 * * * *' },
] as const

export type CronPresetId = (typeof CRON_PRESETS)[number]['id'] | 'custom'

/** The preset matching a cron expression, or "custom". */
export function presetFor(cron: string): CronPresetId {
  const normalised = cron.trim().replace(/\s+/g, ' ')
  return CRON_PRESETS.find((p) => p.cron === normalised)?.id ?? 'custom'
}

/** The browser's IANA time zone, or UTC when it cannot be determined. */
export function browserTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
  } catch {
    return 'UTC'
  }
}

/** All IANA zones the runtime knows, with `current` and UTC always included. */
export function timeZones(current?: string): string[] {
  let zones: string[] = []
  try {
    zones = Intl.supportedValuesOf('timeZone')
  } catch {
    // Older runtime: fall back to the zones below.
  }
  const set = new Set(zones)
  set.add('UTC')
  set.add(browserTimeZone())
  if (current) set.add(current)
  return [...set].sort()
}
