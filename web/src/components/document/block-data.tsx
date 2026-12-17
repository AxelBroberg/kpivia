// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useContext, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'
import { Visualization } from '@/viz/Visualization'
import { createFormatter } from '@/viz/format'
import { pivot } from '@/viz/pivot-data'
import { columnLabel, getColumn, isMeasure, toNumber } from '@/viz/result'
import type { Cell, QueryResult, ResultColumn } from '@/viz/types'

import { settingsFor, vizFor } from './block-viz'
import { isObjectDrag, type DragPayload } from './dnd'
import { dropRing, useDraggable, useDropTarget } from './dnd-context'
import {
  assignedFields,
  findQuery,
  type DocumentBlock,
  type DocumentDefinition,
  type StoredQuery,
} from './model'
import {
  filterNormalised,
  involvedQueries,
  joinResults,
  needsJoin,
  sectionColumn,
  type MergeKey,
} from './merge'
import { classifyIn } from './objects'
import { filterToValue, shapeResult, sortOf, type SortDir, type SortSpec } from './shape'
import { SortMenu } from './sort-menu'
import { readSlots } from './slots'
import { PromptsContext, promptRun, useQueryResults } from './use-results'
import { isVariableItem, variableIdOf, withVariables, type Variable } from './variables'

const NO_VARIABLES: Variable[] = []

const MAX_ROWS = 500

interface Props {
  definition: DocumentDefinition
  block: DocumentBlock
  readOnly: boolean
  /** An object or column was dropped on a header: insert it at this index of the block's list. */
  onInsert?: (payload: DragPayload, index: number) => void
  /** The block repeats in a section: only the rows of one value of the section's dimension. */
  sectionValue?: { field: string; value: Cell; queryId?: string | undefined }
  /** A column header's sort menu was used; `undefined` clears the column's sort. */
  onSort?: (field: string, dir: SortDir | undefined) => void
}

/** A table, chart or number block with real data, as the viewer is allowed to see it. */
export function BlockData({ definition, block, readOnly, onInsert, sectionValue, onSort }: Props) {
  const { t, i18n } = useTranslation()
  const ps = useContext(PromptsContext)
  // The queries the block takes data from: its own, and more when it merges dimensions.
  // Calculated columns (`v:<id>` items) are added after the rows are fetched, joined and filtered.
  const allItems = assignedFields(block)
  const items = allItems.filter((i) => !isVariableItem(i))
  const used = allItems.filter(isVariableItem).map(variableIdOf)
  const variables = definition.variables ?? NO_VARIABLES
  const keys = definition.mergeKeys
  const joined = needsJoin(items, block.queryId)
  const ids = useMemo(
    () =>
      block.queryId
        ? items.length === 0
          ? [block.queryId]
          : involvedQueries(items, block.queryId, keys)
        : [],
    // `items` is derived from the block's assignment.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [block.queryId, block.assignment, keys],
  )
  const storedList = ids.map((id) => findQuery(definition, id))
  const present = storedList.filter((s): s is StoredQuery => s !== undefined)
  const results = useQueryResults(ids.length > 0 ? storedList : [undefined])
  const waiting = present.some((s) => promptRun(s.query, ps).waiting)
  // The section's value first, then ranking and the block's sorts; a cell shows the filtered total.
  const shaped = useMemo(() => {
    if (results.data.some((r) => r === undefined) || present.length === 0) return undefined
    const sources = present.flatMap((s, i) => {
      const result = results.data[i]
      return result ? [{ queryId: s.id, name: s.name, result }] : []
    })
    let rows: QueryResult | undefined
    if (!joined) {
      const raw = sources[0]?.result
      if (!raw) return undefined
      rows = sectionValue ? sectionRows(raw, sectionValue, keys, present[0]?.id) : raw
    } else {
      rows = joinResults({
        items,
        primary: block.queryId,
        keys,
        sources,
        filter: sectionValue
          ? (queryId, r) => sectionRows(r, sectionValue, keys, queryId)
          : undefined,
      })
    }
    const calc = withVariables(rows, variables, used)
    return {
      result: block.type === 'cell' ? calc.result : shapeResult(calc.result, block),
      errors: calc.errors,
      aggregates: calc.aggregates,
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [results.data, sectionValue, block, keys, joined, variables])
  if (waiting) {
    return (
      <p role="status" className="p-3 text-xs text-muted-foreground">
        {t('documents.prompts.waiting')}
      </p>
    )
  }
  if (results.isError) {
    return (
      <p role="alert" className="p-3 text-xs text-destructive">
        {t('documents.blockData.error')}
      </p>
    )
  }
  if (!shaped) {
    return (
      <p role="status" className="p-3 text-xs text-muted-foreground">
        {t('documents.blockData.loading')}
      </p>
    )
  }
  const { errors, aggregates } = shaped
  const data = shaped.result
  const slots = readSlots(block, classifyIn(data))
  const known = (names: string[] | undefined) =>
    (names ?? []).filter((n) => data.columns.some((c) => c.name === n))
  const locale = i18n.language
  const content = (): React.ReactNode => {
    if (block.type === 'cell') {
      return (
        <NumberValue
          result={data}
          field={known(slots.values)[0]}
          locale={locale}
          aggregate={aggregates.has(variableIdOf(known(slots.values)[0] ?? ''))}
        />
      )
    }
    if (block.type === 'table') {
      if (block.kind === 'cross') {
        return (
          <CrossTable
            result={data}
            rows={known(slots.rows)}
            columns={known(slots.columns)}
            measure={known(slots.values)[0]}
            locale={locale}
          />
        )
      }
      return (
        <FieldTable
          result={data}
          fields={known(slots.fields)}
          layout={
            block.kind === 'horizontal' ? 'horizontal' : block.kind === 'form' ? 'form' : 'vertical'
          }
          blockId={block.id}
          readOnly={readOnly}
          locale={locale}
          onInsert={onInsert}
          sorts={block.sorts}
          onSort={onSort}
          aggregates={aggregates}
        />
      )
    }
    const map = vizFor(block)
    const values = known(slots.values)
    if (!map || values.length === 0) {
      return (
        <p className="p-3 text-xs text-muted-foreground">{t('documents.blockData.needValues')}</p>
      )
    }
    const settings = settingsFor(block, {
      category: known(slots.category),
      series: known(slots.series),
      values,
    })
    const cols = [...new Set([...known(slots.category), ...known(slots.series), ...values])]
    return (
      <Visualization
        result={project(data, cols)}
        type={map.type}
        settings={settings}
        height={Math.max(block.h - 16, 40)}
        tableToggle={false}
        className="h-full overflow-auto p-1"
      />
    )
  }
  if (errors.size === 0) return content()
  return (
    <div className="flex h-full flex-col">
      <ul
        role="alert"
        className="shrink-0 bg-destructive/10 px-2 py-1 text-[11px] text-destructive"
      >
        {[...errors].map(([id, e]) => (
          <li key={id}>
            {t('documents.variables.blockError', {
              name: variables.find((v) => v.id === id)?.name ?? id,
              message: e.message,
            })}
          </li>
        ))}
      </ul>
      <div className="min-h-0 flex-1">{content()}</div>
    </div>
  )
}

/**
 * The rows of one query that belong to a section's value. A merged dimension
 * filters a query through its mapped field and leaves a query without one
 * alone; a plain dimension filters by column name, as it always has.
 */
function sectionRows(
  result: QueryResult,
  section: { field: string; value: Cell; queryId?: string | undefined },
  keys: readonly MergeKey[] | undefined,
  queryId: string | undefined,
): QueryResult {
  const merged = section.field.startsWith('m:')
  if (!merged && (section.queryId === undefined || section.queryId === queryId)) {
    return filterToValue(result, section.field, section.value)
  }
  const column =
    queryId === undefined
      ? undefined
      : sectionColumn(keys, { dimension: section.field, queryId: section.queryId }, queryId)
  if (column !== undefined) return filterNormalised(result, column, section.value)
  // Not mapped: a merged section leaves the query alone, a plain one filters a column of the same name.
  return merged ? result : filterToValue(result, section.field, section.value)
}

function project(result: QueryResult, names: readonly string[]): QueryResult {
  const idx = names.map((n) => result.columns.findIndex((c) => c.name === n)).filter((i) => i >= 0)
  return {
    ...result,
    columns: idx.map((i) => result.columns[i]) as ResultColumn[],
    data: idx.map((i) => result.data[i] ?? []),
  }
}

function NumberValue({
  result,
  field,
  locale,
  aggregate,
}: {
  result: QueryResult
  field: string | undefined
  locale: string
  /** The column is one aggregate of the result: its value is the same on every row. */
  aggregate?: boolean
}) {
  const { t } = useTranslation()
  if (!field) {
    return (
      <p className="p-3 text-xs text-muted-foreground">{t('documents.blockData.needMeasure')}</p>
    )
  }
  const col = getColumn(result, field)
  const values = result.data[result.columns.indexOf(col)] ?? []
  const total = aggregate
    ? (toNumber(values[0] ?? null) ?? 0)
    : values.reduce<number>((sum, v) => sum + (toNumber(v) ?? 0), 0)
  const text = createFormatter(col, locale)(total)
  return (
    <div className="flex h-full flex-col justify-center px-3">
      <span className="truncate text-[10px] font-medium text-muted-foreground uppercase">
        {columnLabel(col)}
      </span>
      <span className="truncate text-2xl font-semibold" data-testid="number-value">
        {text}
      </span>
    </div>
  )
}

function CrossTable({
  result,
  rows,
  columns,
  measure,
  locale,
}: {
  result: QueryResult
  rows: string[]
  columns: string[]
  measure: string | undefined
  locale: string
}) {
  const { t } = useTranslation()
  const table = useMemo(
    () =>
      measure && rows.length + columns.length > 0 ? pivot(result, rows, columns, measure) : null,
    [result, rows, columns, measure],
  )
  if (!table || !measure) {
    return <p className="p-3 text-xs text-muted-foreground">{t('documents.blockData.needCross')}</p>
  }
  const fmt = createFormatter(getColumn(result, measure), locale)
  const keyFmt = (names: string[]) =>
    names.map((n) =>
      createFormatter(
        getColumn(result, n),
        locale,
        {},
        result.data[result.columns.findIndex((c) => c.name === n)],
      ),
    )
  const rowFmt = keyFmt(rows)
  const colFmt = keyFmt(columns)
  const label = (key: (string | number | boolean | null)[], f: ReturnType<typeof keyFmt>) =>
    key.map((k, i) => f[i]?.(k) ?? String(k)).join(' / ')
  return (
    <div className="h-full overflow-auto p-1">
      <table className="w-full border-collapse text-xs">
        <thead>
          <tr>
            <th scope="col" className="border-b px-2 py-1 text-left font-semibold">
              {rows.map((r) => columnLabel(getColumn(result, r))).join(' / ')}
            </th>
            {table.colKeys.map((k, c) => (
              <th key={c} scope="col" className="border-b px-2 py-1 text-right font-semibold">
                {columns.length > 0 ? label(k, colFmt) : columnLabel(getColumn(result, measure))}
              </th>
            ))}
            {columns.length > 0 && (
              <th scope="col" className="border-b px-2 py-1 text-right font-semibold">
                {t('documents.blockData.total')}
              </th>
            )}
          </tr>
        </thead>
        <tbody>
          {table.rowKeys.slice(0, MAX_ROWS).map((k, r) => (
            <tr key={r} className="odd:bg-muted/30">
              <th scope="row" className="px-2 py-1 text-left font-medium">
                {rows.length > 0 ? label(k, rowFmt) : ''}
              </th>
              {table.colKeys.map((_, c) => (
                <td key={c} className="px-2 py-1 text-right tabular-nums">
                  {fmt(table.cell(r, c))}
                </td>
              ))}
              {columns.length > 0 && (
                <td className="px-2 py-1 text-right font-medium tabular-nums">
                  {fmt(table.rowTotal(r))}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

/** A header (or row label) that can be dragged to reorder and takes dropped objects at its position. */
function FieldHeader({
  field,
  index,
  axis,
  blockId,
  label,
  readOnly,
  onInsert,
  className,
  sorts,
  onSort,
}: {
  field: string
  index: number
  axis: 'x' | 'y'
  blockId: string
  label: string
  readOnly: boolean
  onInsert?: (payload: DragPayload, index: number) => void
  className?: string
  sorts?: readonly SortSpec[]
  onSort?: (field: string, dir: SortDir | undefined) => void
}) {
  const drag = useDraggable({ type: 'column', blockId, field }, label, readOnly)
  const [dropRef, drop] = useDropTarget<HTMLTableCellElement>({
    accepts: (p) =>
      !readOnly &&
      (isObjectDrag(p) || (p.type === 'column' && p.blockId === blockId && p.field !== field)),
    onDrop: (p, at, el) => {
      const r = el.getBoundingClientRect()
      const after = axis === 'x' ? at.x > (r.left + r.right) / 2 : at.y > (r.top + r.bottom) / 2
      onInsert?.(p, after ? index + 1 : index)
    },
    priority: 2,
  })
  return (
    <th
      ref={dropRef}
      scope={axis === 'x' ? 'col' : 'row'}
      {...drag}
      className={cn(
        'border-b px-2 text-left font-semibold select-none',
        !readOnly && 'h-11 cursor-grab touch-manipulation [-webkit-touch-callout:none]',
        dropRing(drop),
        className,
      )}
    >
      {onSort && !readOnly ? (
        <span className="flex items-center justify-between gap-1">
          <span className="min-w-0 truncate">{label}</span>
          <SortMenu
            label={label}
            current={sortOf(sorts, field)}
            multiple={(sorts?.length ?? 0) > 1}
            onSort={(dir) => {
              onSort(field, dir)
            }}
          />
        </span>
      ) : (
        label
      )}
    </th>
  )
}

function FieldTable({
  result,
  fields,
  layout,
  blockId,
  readOnly,
  locale,
  onInsert,
  sorts,
  onSort,
  aggregates,
}: {
  result: QueryResult
  fields: string[]
  layout: 'vertical' | 'horizontal' | 'form'
  blockId: string
  readOnly: boolean
  locale: string
  onInsert?: (payload: DragPayload, index: number) => void
  sorts?: readonly SortSpec[]
  onSort?: (field: string, dir: SortDir | undefined) => void
  /** Variables that are one aggregate of the result; a vertical table shows them in a footer. */
  aggregates?: ReadonlySet<string>
}) {
  const { t } = useTranslation()
  const cols = fields.map((f) => getColumn(result, f))
  const formatters = cols.map((c) =>
    createFormatter(c, locale, {}, result.data[result.columns.indexOf(c)]),
  )
  const cell = (ci: number, r: number) => {
    const col = cols[ci]
    const values = col ? (result.data[result.columns.indexOf(col)] ?? []) : []
    return formatters[ci]?.(values[r] ?? null) ?? ''
  }
  const rowCount = Math.min(result.rowCount, MAX_ROWS)
  const isAggregateColumn = (name: string) =>
    isVariableItem(name) && (aggregates?.has(variableIdOf(name)) ?? false)
  const footer =
    layout === 'vertical' && rowCount > 0 && cols.some((c) => isAggregateColumn(c.name))
  const header = (c: ResultColumn, i: number, axis: 'x' | 'y') => (
    <FieldHeader
      key={c.name}
      field={c.name}
      index={i}
      axis={axis}
      blockId={blockId}
      label={columnLabel(c)}
      readOnly={readOnly}
      onInsert={onInsert}
      sorts={sorts}
      onSort={layout === 'form' ? undefined : onSort}
    />
  )
  return (
    <div className="h-full overflow-auto p-1">
      <table className="w-full border-collapse text-xs">
        {layout === 'vertical' && (
          <>
            <thead>
              <tr>{cols.map((c, i) => header(c, i, 'x'))}</tr>
            </thead>
            <tbody>
              {Array.from({ length: rowCount }, (_, r) => (
                <tr key={r} className="odd:bg-muted/30">
                  {cols.map((c, ci) => (
                    <td
                      key={c.name}
                      className={cn('px-2 py-1', isMeasure(c) && 'text-right tabular-nums')}
                    >
                      {cell(ci, r)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
            {footer && (
              <tfoot>
                <tr className="border-t font-semibold">
                  {cols.map((c, ci) => (
                    <td key={c.name} className="px-2 py-1 text-right tabular-nums">
                      {isAggregateColumn(c.name) ? cell(ci, 0) : ''}
                    </td>
                  ))}
                </tr>
              </tfoot>
            )}
          </>
        )}
        {layout === 'horizontal' && (
          <tbody>
            {cols.map((c, ci) => (
              <tr key={c.name} className="odd:bg-muted/30">
                {header(c, ci, 'y')}
                {Array.from({ length: Math.min(rowCount, 50) }, (_, r) => (
                  <td
                    key={r}
                    className={cn('px-2 py-1', isMeasure(c) && 'text-right tabular-nums')}
                  >
                    {cell(ci, r)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        )}
        {layout === 'form' && (
          <tbody>
            {cols.map((c, ci) => (
              <tr key={c.name} className="odd:bg-muted/30">
                {header(c, ci, 'y')}
                <td className="px-2 py-1">
                  {rowCount === 0 ? t('documents.blockData.noRecord') : cell(ci, 0)}
                </td>
              </tr>
            ))}
          </tbody>
        )}
      </table>
    </div>
  )
}
