// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Builds a model's dimensions and measures from the columns of a table. */

import type { CatalogColumn, CatalogTable } from '@/api/datasources'
import type { DataType, Dimension, Measure, ModelDefinition, PIIKind } from '@/api/semantic'

/** A valid model or field name made from any table or column name. */
export function fieldName(raw: string): string {
  const slug = raw
    .replace(/([a-z0-9])([A-Z])/g, '$1_$2')
    .normalize('NFKD')
    .replace(/\p{M}/gu, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '_')
    .replace(/^_+|_+$/g, '')
  return (/^[a-z]/.test(slug) ? slug : slug ? `c_${slug}` : 'field').slice(0, 63)
}

/** name, or name_2, name_3 … so that it is not in taken. */
export function uniqueName(name: string, taken: ReadonlySet<string>): string {
  if (!taken.has(name)) return name
  for (let i = 2; ; i++) {
    const next = `${name.slice(0, 63 - String(i).length - 1)}_${String(i)}`
    if (!taken.has(next)) return next
  }
}

// Numbers that identify or classify rows are grouped by, not added up.
const CODE_LIKE =
  /(^|_)(id|key|code|no|nr|number|year|quarter|month|week|day|zip|postcode|postnummer|ar|kvartal|manad|vecka|dag|kod)$/

const NUMERIC = new Set(['integer', 'decimal', 'float'])

function dimensionType(column: CatalogColumn): DataType | undefined {
  switch (column.type) {
    case 'string':
    case 'integer':
    case 'decimal':
    case 'float':
    case 'boolean':
    case 'date':
      return column.type
    case 'timestamp':
      return /timestamptz|with time zone/i.test(column.databaseType) ? 'timestamptz' : 'timestamp'
    default:
      return undefined // time, json, binary and unknown types stay out
  }
}

const PII_OF: Record<string, PIIKind> = {
  email: 'email',
  phone: 'phone',
  person_name: 'name',
  address: 'address',
  national_id: 'national_id',
  ip_address: 'ip_address',
}

/** The columns of a table that can become a dimension or a measure. */
export const usableColumns = (table: CatalogTable): CatalogColumn[] =>
  table.columns.filter((c) => dimensionType(c))

/** The fields taken out of a model, to put back exactly as they were. */
export interface RemovedFields {
  dimensions: Dimension[]
  measures: Measure[]
}

/** The column a dimension or measure reads; none for expressions and row counts. */
export function columnOf(field: Dimension | Measure): string | undefined {
  if (field.column) return field.column
  return 'agg' in field || field.expr ? undefined : field.name
}

/** The model without the fields that read any of the columns, and those fields. */
export function removeColumns(
  model: ModelDefinition,
  columns: ReadonlySet<string>,
): { model: ModelDefinition; removed: RemovedFields } {
  const reads = (f: Dimension | Measure) => columns.has(columnOf(f) ?? '')
  const dimensions = model.dimensions ?? []
  const measures = model.measures ?? []
  return {
    model: {
      ...model,
      dimensions: dimensions.filter((f) => !reads(f)),
      measures: measures.filter((f) => !reads(f)),
    },
    removed: { dimensions: dimensions.filter(reads), measures: measures.filter(reads) },
  }
}

/** The columns of the table that no dimension or measure of the model uses yet. */
export function unusedColumns(model: ModelDefinition, table: CatalogTable): CatalogColumn[] {
  const used = new Set([...(model.dimensions ?? []), ...(model.measures ?? [])].map(columnOf))
  return usableColumns(table).filter((c) => !used.has(c.name))
}

/**
 * The model with a field added for every column it does not use yet. Existing
 * fields are left as they are. rowsLabel names the row count added to a model
 * without measures; without it none is added. With `only`, just those columns
 * are added.
 */
export function addColumns(
  model: ModelDefinition,
  table: CatalogTable,
  rowsLabel?: string,
  only?: ReadonlySet<string>,
): ModelDefinition {
  const dimensions: Dimension[] = [...(model.dimensions ?? [])]
  const measures: Measure[] = [...(model.measures ?? [])]
  const taken = new Set([...dimensions, ...measures, ...(model.metrics ?? [])].map((f) => f.name))
  const claim = (raw: string) => {
    const name = uniqueName(fieldName(raw), taken)
    taken.add(name)
    return name
  }
  if (measures.length === 0 && rowsLabel !== undefined) {
    measures.push({ name: claim('row_count'), label: rowsLabel, agg: 'count' })
  }
  for (const c of unusedColumns(model, table)) {
    if (only && !only.has(c.name)) continue
    const type = dimensionType(c)
    if (!type) continue
    const name = claim(c.name)
    const field = {
      name,
      ...(c.name === name ? {} : { column: c.name, label: c.name }),
    }
    const key = table.primaryKey.includes(c.name)
    if (NUMERIC.has(type) && !key && !c.pii && !CODE_LIKE.test(fieldName(c.name))) {
      measures.push({ ...field, agg: 'sum', column: c.name })
    } else {
      dimensions.push({
        ...field,
        type,
        ...(c.pii ? { pii: PII_OF[c.semanticType] ?? 'other' } : {}),
      })
    }
  }
  return {
    ...model,
    dimensions,
    measures,
    primary_key: model.primary_key?.length ? model.primary_key : [...table.primaryKey],
  }
}

/** The catalogue table a model reads, matched by name and, if set, schema. */
export function findTable(
  tables: readonly CatalogTable[],
  ref: { schema?: string; name: string } | undefined,
): CatalogTable | undefined {
  if (!ref?.name) return undefined
  return tables.find((t) => t.name === ref.name && (!ref.schema || t.schema === ref.schema))
}
