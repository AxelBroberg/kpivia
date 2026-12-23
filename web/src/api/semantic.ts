// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, ApiError, unwrap } from './client'
import type { components } from './schema.gen'

type Schemas = components['schemas']

export type SemanticModel = Schemas['SemanticModel']
export type ModelDefinition = Schemas['SemanticModelDefinition']
export type Dimension = Schemas['SemanticDimension']
export type Measure = Schemas['SemanticMeasure']
export type Metric = Schemas['SemanticMetric']
export type Join = Schemas['SemanticJoin']
export type SemanticIssue = Schemas['SemanticIssue']
export type Dialect = Schemas['SemanticDialect']
export type DataType = Schemas['SemanticDataType']
export type Aggregation = Schemas['SemanticAggregation']
export type PIIKind = Schemas['SemanticPIIKind']
export type MetricType = Metric['type']
export type Relationship = Join['relationship']
export type TimeGrain = Schemas['SemanticTimeGrain']
export type CompiledQuery = Schemas['CompiledSemanticQuery']

export const dataTypes = [
  'string',
  'integer',
  'decimal',
  'float',
  'boolean',
  'date',
  'timestamp',
  'timestamptz',
] as const satisfies readonly DataType[]
export const aggregations = [
  'count',
  'count_distinct',
  'sum',
  'avg',
  'min',
  'max',
  'median',
] as const satisfies readonly Aggregation[]
export const piiKinds = [
  'name',
  'email',
  'phone',
  'address',
  'national_id',
  'ip_address',
  'other',
] as const satisfies readonly PIIKind[]
export const metricTypes = [
  'ratio',
  'derived',
  'cumulative',
  'period_over_period',
] as const satisfies readonly MetricType[]
export const relationships = [
  'many_to_one',
  'one_to_one',
  'one_to_many',
  'many_to_many',
] as const satisfies readonly Relationship[]
export const timeGrains = [
  'day',
  'week',
  'month',
  'quarter',
  'year',
] as const satisfies readonly TimeGrain[]
export const dialects = [
  'postgres',
  'mysql',
  'mssql',
  'sqlite',
  'duckdb',
  'clickhouse',
] as const satisfies readonly Dialect[]

export const modelsQueryOptions = queryOptions({
  queryKey: ['semantic', 'models'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/semantic/models', { signal })),
})

export const modelQueryOptions = (modelId: string) =>
  queryOptions({
    queryKey: ['semantic', 'models', modelId],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/semantic/models/{modelId}', {
          params: { path: { modelId } },
          signal,
        }),
      ),
  })

/** Validation issues carried by a 422 problem (`invalid_model`). */
export function problemIssues(error: unknown): SemanticIssue[] {
  if (!(error instanceof ApiError)) return []
  const issues = (error.problem as { issues?: unknown } | undefined)?.issues
  return Array.isArray(issues) ? (issues as SemanticIssue[]) : []
}

/** Removes empty optional strings and lists, so the server sees only what was set. */
export function cleanDefinition(m: ModelDefinition): ModelDefinition {
  const strip = <T extends object>(o: T): T =>
    Object.fromEntries(
      Object.entries(o).filter(
        ([, v]) => v !== '' && v !== undefined && !(Array.isArray(v) && v.length === 0),
      ),
    ) as T
  const out = strip({
    ...m,
    dimensions: m.dimensions?.map(strip),
    measures: m.measures?.map(strip),
    metrics: m.metrics?.map(strip),
    joins: m.joins?.map(strip),
  })
  if (out.table) {
    out.table = strip(out.table)
    if (!out.table.name) delete out.table
  }
  return out
}

/**
 * Data sources with the SQL dialect of their connector, for picking a
 * model's data source and the preview's dialect. Empty without the
 * datasources.read permission.
 */
export const dataSourceDialectsQueryOptions = queryOptions({
  queryKey: ['semantic', 'data-source-dialects'],
  queryFn: async ({ signal }) => {
    const [sources, kinds] = await Promise.all([
      api.GET('/api/v1/datasources', { signal }),
      api.GET('/api/v1/datasource-kinds', { signal }),
    ])
    if (!sources.data || !kinds.data) return []
    const dialectOf = new Map(kinds.data.items.map((k) => [k.kind, k.dialect]))
    return sources.data.items.map((s) => ({
      id: s.id,
      name: s.name,
      kind: s.kind,
      dialect: dialectOf.get(s.kind) as Dialect | undefined,
    }))
  },
  staleTime: 60 * 1000,
})

export type SemanticQuery = Schemas['SemanticQuery']

/** Runs a semantic query with the caller's data policies; aborts with `signal`. */
export async function runSemanticQuery(query: SemanticQuery, signal?: AbortSignal) {
  return unwrap(await api.POST('/api/v1/semantic/query', { body: { query, cache: 'use' }, signal }))
}
