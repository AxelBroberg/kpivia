// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * The shortest way from data to a report: the model for a table (made from its
 * columns if there is none) and a first query on a model.
 */

import type { QueryClient } from '@tanstack/react-query'

import { api, unwrap } from '@/api/client'
import { catalogQueryOptions, dataSourcesQueryOptions } from '@/api/datasources'
import { modelsQueryOptions, type ModelDefinition, type SemanticModel } from '@/api/semantic'
import { addColumns, fieldName, findTable, uniqueName } from '@/lib/model-from-table'

import type { DocQuery } from './model'

/** Totals of the first measures, grouped by the first plain text dimension. */
export function starterQuery(model: ModelDefinition): DocQuery {
  const ref = (field: string) => `${model.name}.${field}`
  const shown = (model.dimensions ?? []).filter((d) => !d.hidden && !d.pii)
  const group = shown.find((d) => d.type === 'string') ?? shown[0]
  const measures = (model.measures ?? []).filter((m) => !m.hidden)
  // Sums say more than a row count, which is used when there is nothing else.
  const sums = measures.filter((m) => m.agg !== 'count')
  return {
    kind: 'semantic',
    dimensions: group ? [{ field: ref(group.name) }] : [],
    measures: (sums.length > 0 ? sums : measures).slice(0, 3).map((m) => ref(m.name)),
  }
}

const SYNC_TRIES = 30

/**
 * The model that reads a table of a data source. Without one, it is created
 * with a field for every column. A table uploaded moments ago may not be in
 * the catalogue yet, so this waits a little for it.
 */
export async function modelForTable(
  queryClient: QueryClient,
  sourceName: string,
  tableName: string,
  rowsLabel: string,
  { schema, wait = 1000 }: { schema?: string; wait?: number } = {},
): Promise<SemanticModel['model']> {
  const models = await queryClient.query({ ...modelsQueryOptions, staleTime: 0 })
  const existing = models.find(
    (m) =>
      m.model.data_source === sourceName &&
      m.model.table?.name === tableName &&
      (!schema || !m.model.table.schema || m.model.table.schema === schema),
  )
  if (existing) return existing.model

  const sources = await queryClient.query(dataSourcesQueryOptions)
  const source = sources.find((s) => s.name === sourceName)
  if (!source) throw new Error('no such data source')
  for (let i = 0; i < SYNC_TRIES; i++) {
    const catalog = await queryClient.query({ ...catalogQueryOptions(source.id), staleTime: 0 })
    const table = findTable(catalog.tables, { schema, name: tableName })
    if (table) {
      const definition = addColumns(
        {
          name: uniqueName(fieldName(table.name), new Set(models.map((m) => m.model.name))),
          data_source: sourceName,
          table: { name: table.name, ...(table.schema ? { schema: table.schema } : {}) },
          primary_key: [],
          dimensions: [],
          measures: [],
        },
        table,
        rowsLabel,
      )
      const created = unwrap(await api.POST('/api/v1/semantic/models', { body: definition }))
      await queryClient.invalidateQueries({ queryKey: modelsQueryOptions.queryKey })
      return created.model
    }
    await new Promise((resolve) => setTimeout(resolve, wait))
  }
  throw new Error('table not found')
}
