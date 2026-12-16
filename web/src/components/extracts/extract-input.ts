// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { ExtractInput } from '@/api/extracts'
import { formText } from '@/lib/form'

export const MB = 1024 * 1024
const HHMM = /^([01]\d|2[0-3]):[0-5]\d$/

export function browserTimeZone(): string {
  return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC'
}

function splitList(value: string): string[] {
  return value
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean)
}

function num(value: string): number | undefined {
  if (value.trim() === '') return undefined
  const n = Number(value)
  return Number.isFinite(n) && n >= 0 ? Math.floor(n) : Number.NaN
}

export type FormErrorKey =
  | 'name'
  | 'dataSource'
  | 'table'
  | 'model'
  | 'watermark'
  | 'keys'
  | 'cron'
  | 'timezone'
  | 'window'
  | 'number'

/**
 * Reads the form into an ExtractInput. UI units (minutes, MB) become the API's
 * seconds and bytes. Returns the first validation problem instead if any.
 */
export function readExtractForm(
  form: FormData,
  version?: number,
): { input: ExtractInput } | { error: FormErrorKey } {
  const name = formText(form, 'name').trim()
  const sourceKind = formText(form, 'sourceKind') === 'model' ? 'model' : 'table'
  const strategyRaw = formText(form, 'strategy')
  const strategy = strategyRaw === 'append' || strategyRaw === 'upsert' ? strategyRaw : 'full'
  const cron = formText(form, 'cron').trim()
  const timezone = formText(form, 'timezone').trim()
  const windowStart = formText(form, 'windowStart').trim()
  const windowEnd = formText(form, 'windowEnd').trim()
  const staleness = num(formText(form, 'maxStalenessMinutes'))
  const lookback = num(formText(form, 'lookbackSeconds'))
  const fullEvery = num(formText(form, 'fullRefreshEverySeconds'))
  const maxRows = num(formText(form, 'maxRows'))
  const maxMb = num(formText(form, 'maxMegabytes'))
  const idle = num(formText(form, 'idleRetentionDays'))
  const dataSourceId = formText(form, 'dataSourceId')
  const modelId = formText(form, 'modelId')

  if (!name) return { error: 'name' }
  if (sourceKind === 'table' && !dataSourceId) return { error: 'dataSource' }
  if (sourceKind === 'model' && !modelId) return { error: 'model' }
  const schema = formText(form, 'sourceSchema').trim()
  const table = formText(form, 'sourceTable').trim()
  if (sourceKind === 'table' && !table) return { error: 'table' }
  const watermark = formText(form, 'watermarkColumn').trim()
  const keys = splitList(formText(form, 'keyColumns'))
  if (strategy !== 'full' && !watermark) return { error: 'watermark' }
  if (strategy === 'upsert' && keys.length === 0) return { error: 'keys' }
  if (!cron) return { error: 'cron' }
  if (!timezone) return { error: 'timezone' }
  if (!!windowStart !== !!windowEnd) return { error: 'window' }
  if (windowStart && (!HHMM.test(windowStart) || !HHMM.test(windowEnd))) return { error: 'window' }
  if ([staleness, lookback, fullEvery, maxRows, maxMb, idle].some((n) => Number.isNaN(n))) {
    return { error: 'number' }
  }

  const input: ExtractInput = {
    name,
    sourceKind,
    cron,
    timezone,
    maxStalenessSeconds: (staleness ?? 60) * 60,
    maxRows: maxRows ?? 0,
    maxBytes: (maxMb ?? 0) * MB,
    idleRetentionDays: idle ?? 0,
    enabled: form.get('enabled') === 'on',
    strategy,
    ...(version !== undefined && { version }),
  }
  if (sourceKind === 'table') {
    input.dataSourceId = dataSourceId
    input.sourceTable = table
    if (schema) input.sourceSchema = schema
    const columns = splitList(formText(form, 'columns'))
    if (columns.length) input.columns = columns
    const filter = formText(form, 'filter').trim()
    if (filter) input.filter = filter
  } else {
    input.modelId = modelId
  }
  if (strategy !== 'full') {
    input.strategyConfig = {
      watermarkColumn: watermark,
      ...(strategy === 'upsert' && { keyColumns: keys }),
      ...(lookback !== undefined && { lookbackSeconds: lookback }),
      ...(fullEvery !== undefined && { fullRefreshEverySeconds: fullEvery }),
    }
  } else if (fullEvery !== undefined) {
    input.strategyConfig = { fullRefreshEverySeconds: fullEvery }
  }
  if (windowStart) {
    input.windowStart = windowStart
    input.windowEnd = windowEnd
  }
  return { input }
}
