// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** What a dragged object carries: the query it belongs to and its result column. */
export interface DroppedField {
  queryId: string
  field: string
}

export const FIELD_MIME = 'application/x-kpivia-field'

export function readDroppedField(dt: DataTransfer): DroppedField | undefined {
  try {
    const v = JSON.parse(dt.getData(FIELD_MIME)) as Partial<DroppedField>
    return typeof v.queryId === 'string' && typeof v.field === 'string'
      ? { queryId: v.queryId, field: v.field }
      : undefined
  } catch {
    return undefined
  }
}
