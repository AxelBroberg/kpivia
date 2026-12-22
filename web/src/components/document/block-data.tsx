// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Download } from 'lucide-react'
import { toast } from 'sonner'
import { useContext, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  ResizeGrip,
  tableLayout,
  useTableSizes,
  type TableSizes,
  type TableSizing,
} from '@/components/ui/table-sizes'
import { downloadCsv, resultToCsv } from '@/lib/csv'
import { cn } from '@/lib/utils'
import { Visualization } from '@/viz/Visualization'
import { cellCss, createCellStyler, STATUS_ICON } from '@/viz/conditional'
import { createFormatter } from '@/viz/format'
import { getVizPalette } from '@/viz/palette'
import { pivot } from '@/viz/pivot-data'
import { columnLabel, getColumn, isMeasure, isNumericType, toNumber } from '@/viz/result'
import type { Cell, QueryResult, ResultColumn } from '@/viz/types'

import { formatOf, numberFontSize, type BlockFormat } from './block-format'
import { borderClasses, crossLayout, zoneStyle } from './cross-style'
import { chartFormat, settingsFor, vizFor } from './block-viz'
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
import {
  crossColumnOrder,
  crossRowOrder,
  headerRuns,
  filterToValue,
  rankGroups,
  shapeResult,
  splitFields,
  sortOf,
  type SortDir,
  type SortSpec,
} from './shape'
import { SortMenu } from './sort-menu'
import { readSlots } from './slots'
import type { Drill, DrillValue } from './hierarchies'
import { markValue } from './mark-value'
import { PromptsContext, promptRun, useQueryResults } from './use-results'
import { isVariableItem, variableIdOf, withVariables, type Variable } from './variables'

const NO_VARIABLES: Variable[] = []

const MAX_ROWS = 500

const ALIGN = { left: 'text-left', center: 'text-center', right: 'text-right' } as const

/** A conditional status as icon and text, never colour alone. */
function StatusMark({ status }: { status: keyof typeof STATUS_ICON }) {
  return (
    <span className="mr-1">
      <span aria-hidden="true">{STATUS_ICON[status]}</span>
      <span className="sr-only">{status}: </span>
    </span>
  )
}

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
  /** Columns or rows of the table were resized; without it the saved sizes only apply. */
  onResize?: (sizes: TableSizes) => void
  /** The block runs drilled down a hierarchy (the server builds the query from the saved document). */
  drill?: Drill
  /** The result column whose values can be tapped to drill; taps are sent to `onDrillPick`. */
  drillField?: string
  onDrillPick?: (value: DrillValue, label: string) => void
  /** The value tapped last, shown as selected. */
  drillPending?: DrillValue
  /** Height taken by the drill bar above the block's data. */
  topInset?: number
  /** The block is selected: its CSV export button shows (it always shows in Reading mode). */
  selected?: boolean
}

/** A table, chart or number block with real data, as the viewer is allowed to see it. */
export function BlockData({
  definition,
  block,
  readOnly,
  onInsert,
  sectionValue,
  onSort,
  onResize,
  drill,
  drillField,
  onDrillPick,
  drillPending,
  topInset = 0,
  selected = false,
}: Props) {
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
  const results = useQueryResults(ids.length > 0 ? storedList : [undefined], drill, block.sectionId)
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
      result:
        block.type === 'cell'
          ? calc.result
          : shapeRanked(block, calc.result, t('documents.sort.others')),
      errors: calc.errors,
      aggregates: calc.aggregates,
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [results.data, sectionValue, block, keys, joined, variables, t])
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
  const format = formatOf(block)
  const pick =
    onDrillPick && block.ranking?.others
      ? (value: DrillValue, label: string) => {
          if (value !== t('documents.sort.others')) onDrillPick(value, label)
        }
      : onDrillPick
  const content = (): React.ReactNode => {
    if (block.type === 'cell') {
      return (
        <NumberValue
          result={data}
          field={known(slots.values)[0]}
          locale={locale}
          aggregate={aggregates.has(variableIdOf(known(slots.values)[0] ?? ''))}
          format={format}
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
            format={format}
            onResize={readOnly ? undefined : onResize}
            drillField={drillField}
            onDrillPick={pick}
            drillPending={drillPending}
            shape={block}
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
          format={format}
          onInsert={onInsert}
          sorts={block.sorts}
          onSort={onSort}
          aggregates={aggregates}
          onResize={readOnly ? undefined : onResize}
          drillField={drillField}
          onDrillPick={pick}
          drillPending={drillPending}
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
    const settings = {
      ...settingsFor(block, {
        category: known(slots.category),
        series: known(slots.series),
        values,
      }),
      ...chartFormat(format),
    }
    const cols = [...new Set([...known(slots.category), ...known(slots.series), ...values])]
    return (
      <Visualization
        theme="light"
        result={project(data, cols)}
        type={map.type}
        settings={settings}
        height={Math.max(block.h - 16 - topInset, 40)}
        tableToggle={false}
        className="h-full overflow-auto p-1"
        onMarkClick={
          pick && drillField && known(slots.category).includes(drillField)
            ? (mark) => {
                const v = markValue(data, drillField, mark, locale)
                if (v !== undefined) pick(v.value, v.label)
              }
            : undefined
        }
      />
    )
  }
  // What the block shows, as the viewer may see it: the loaded rows of the columns it uses.
  const exportCsv = () => {
    const names = [
      ...new Set(
        [
          slots.fields,
          slots.rows,
          slots.columns,
          slots.category,
          slots.series,
          slots.values,
        ].flatMap((list) => known(list)),
      ),
    ]
    downloadCsv(
      present[0]?.name ?? t('documents.export.fileName'),
      resultToCsv(names.length > 0 ? project(data, names) : data),
    )
    // The loaded result stopped at a row limit: say so, never pass part off as all.
    if (results.data.some((r) => r?.truncated)) {
      toast.warning(t('documents.export.truncated'))
    }
  }
  const exportButton = (readOnly || selected) && (
    <Button
      variant="secondary"
      className="absolute top-1 right-1 z-10 min-h-11 min-w-11 shadow-sm"
      title={t('documents.export.csv')}
      aria-label={t('documents.export.csvBlock')}
      data-testid={`export-csv-${block.id}`}
      onPointerDown={(e) => {
        e.stopPropagation()
      }}
      onClick={exportCsv}
    >
      <Download aria-hidden="true" />
    </Button>
  )
  // A table keeps clear of the button, which would otherwise cover its last column.
  const beside = cn(exportButton && block.type === 'table' && 'pr-12')
  if (errors.size === 0) {
    return (
      <>
        <div className={cn('h-full', beside)}>{content()}</div>
        {exportButton}
      </>
    )
  }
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
      <div className={cn('min-h-0 flex-1', beside)}>{content()}</div>
      {exportButton}
    </div>
  )
}

/** The block's rows, ranked and sorted, with Others when the ranking gathers it. */
function shapeRanked(block: DocumentBlock, result: QueryResult, label: string) {
  const classify = classifyIn(result)
  const slots = readSlots(block, classify)
  const groups = rankGroups(block, slots, (f) => classify(block.queryId ?? '', f) === 'measure')
  return shapeResult(result, block, groups, { label, split: splitFields(block, slots, groups) })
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
  format,
}: {
  result: QueryResult
  field: string | undefined
  locale: string
  /** The column is one aggregate of the result: its value is the same on every row. */
  aggregate?: boolean
  /** The block's format: number format, thresholds, alignment and weight. */
  format: BlockFormat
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
  const text = createFormatter(col, locale, format.format?.[col.name])(total)
  // Thresholds colour the value: the total is a one-row result of its own.
  const style = createCellStyler(
    { columns: [col], data: [[total]], rowCount: 1, truncated: false },
    format.conditional ?? [],
    getVizPalette('light'),
  )(0, col.name)
  const own = format.columnStyle?.[col.name]
  return (
    <div
      className={cn(
        '@container flex h-full flex-col justify-center px-3',
        own?.align && ALIGN[own.align],
      )}
      style={cellCss(style)}
    >
      <span className="truncate text-[10px] font-medium text-muted-foreground uppercase">
        {columnLabel(col)}
      </span>
      <span
        className={cn('truncate', own?.bold === false ? 'font-normal' : 'font-semibold')}
        style={{ fontSize: numberFontSize(text) }}
        data-testid="number-value"
      >
        {style?.status && <StatusMark status={style.status} />}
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
  format,
  drillField,
  onDrillPick,
  drillPending,
  onResize,
  shape,
}: {
  onResize?: ((sizes: TableSizes) => void) | undefined
  shape: Parameters<typeof crossRowOrder>[3]
  result: QueryResult
  rows: string[]
  columns: string[]
  measure: string | undefined
  locale: string
  format: BlockFormat
  drillField?: string | undefined
  onDrillPick?: ((value: DrillValue, label: string) => void) | undefined
  drillPending?: DrillValue | undefined
}) {
  const { t } = useTranslation()
  const sizing = useTableSizes(savedSizes(format), onResize)
  const table = useMemo(
    () =>
      measure && rows.length + columns.length > 0 ? pivot(result, rows, columns, measure) : null,
    [result, rows, columns, measure],
  )
  // Conditional rules colour the measure cells with the same evaluation as vertical tables.
  const styleAt = useMemo(() => {
    const rules = (format.conditional ?? [])
      .filter((r) => r.column === measure)
      .map((r) => (r.kind === 'threshold' ? { ...r, wholeRow: false } : r))
    if (!table || !measure || rules.length === 0) return undefined
    const values: Cell[] = []
    table.rowKeys.forEach((_, r) => {
      table.colKeys.forEach((__, c) => values.push(table.cell(r, c)))
    })
    const styler = createCellStyler(
      {
        columns: [getColumn(result, measure)],
        data: [values],
        rowCount: values.length,
        truncated: false,
      },
      rules,
      getVizPalette(),
    )
    return (r: number, c: number) => styler(r * table.colKeys.length + c, measure)
  }, [format.conditional, table, measure, result])
  if (!table || !measure) {
    return <p className="p-3 text-xs text-muted-foreground">{t('documents.blockData.needCross')}</p>
  }
  const fmt = createFormatter(getColumn(result, measure), locale, format.format?.[measure])
  const keyFmt = (names: string[]) =>
    names.map((n) =>
      createFormatter(
        getColumn(result, n),
        locale,
        format.format?.[n] ?? {},
        result.data[result.columns.findIndex((c) => c.name === n)],
      ),
    )
  const rowFmt = keyFmt(rows)
  const colFmt = keyFmt(columns)
  const label = (key: (string | number | boolean | null)[], f: ReturnType<typeof keyFmt>) =>
    key.map((k, i) => f[i]?.(k) ?? String(k)).join(' / ')
  const cs = format.crossStyle
  const layout = crossLayout(cs, columns.length > 0)
  const head = zoneStyle(cs, 'header', 'right')
  const headLeft = zoneStyle(cs, 'header', 'left')
  const rowLabel = zoneStyle(cs, 'rowLabel', 'left')
  const body = zoneStyle(cs, 'body', 'right')
  const total = zoneStyle(cs, 'total', 'right')
  const sep = layout.separators ? 'border-b' : ''
  const lines = (last: boolean) => borderClasses(layout, last)
  const shown = crossRowOrder(table.rowKeys, rows, columns, shape).slice(0, MAX_ROWS)
  // One label column per row dimension; a table without row dimensions keeps one empty column.
  const rowDims = rows.length > 0 ? rows : ['']
  // One header row per column dimension, each label spanning its group of columns.
  // Without row dimensions a ranking ranks the columns, and their order stands.
  const colOrder = crossColumnOrder(
    table.colKeys,
    columns,
    shape.sorts,
    rows.length > 0 ? undefined : shape.ranking,
  )
  const levels = Array.from({ length: Math.max(columns.length, 1) }, (_, i) => i)
  // Widths are kept per column by its full key: all its column dimension values.
  const colNames = table.colKeys.map((k) =>
    columns.length > 0 ? label(k, colFmt) : columnLabel(getColumn(result, measure)),
  )
  const keys = [
    ...rowDims.map(rowColumnKey),
    ...colOrder.map((c) => crossKey(colNames[c] ?? '')),
    ...(layout.rowTotals ? [TOTAL_KEY] : []),
  ]
  const sized = tableLayout(sizing.sizes, keys)
  const { rowHeight, headerHeight } = sizing.sizes
  const headSize = headerHeight ? { height: headerHeight, paddingBlock: 0 } : undefined
  const rowSize = rowHeight ? { height: rowHeight, paddingBlock: 0 } : undefined
  const widthGrip = (key: string, name: string) => (
    <ResizeGrip
      sizing={sizing}
      target={{ column: key }}
      label={t('documents.blockData.resizeColumn', { name })}
    />
  )
  // With stacked headers the header row that resizes is the bottom one.
  const stacked = levels.length > 1
  const headerGrip = (
    <ResizeGrip
      sizing={sizing}
      target={{ row: 'header' }}
      label={t('documents.blockData.resizeHeader')}
    />
  )
  return (
    <div className="h-full overflow-auto p-1">
      <table
        className={cn('w-full border-collapse text-xs whitespace-nowrap', sized.className)}
        style={sized.style}
        data-testid="cross-table"
      >
        {sized.colgroup}
        <thead>
          {levels.map((level) => {
            const bottom = level === levels.length - 1
            return (
              <tr key={level}>
                {level === 0 &&
                  rowDims.map((d, i) => {
                    const name = d ? columnLabel(getColumn(result, d)) : ''
                    return (
                      <th
                        key={d}
                        scope="col"
                        rowSpan={levels.length}
                        data-col={rowColumnKey(d)}
                        aria-label={name}
                        className={cn(
                          sep,
                          'relative px-2 py-1 align-bottom font-semibold',
                          headLeft.className,
                        )}
                        style={{ ...headLeft.css, ...(stacked ? undefined : headSize) }}
                      >
                        {name}
                        {i === 0 && !stacked && headerGrip}
                        {widthGrip(rowColumnKey(d), name)}
                      </th>
                    )
                  })}
                {headerRuns(table.colKeys, colOrder, level).map(({ start, span }) => {
                  const c = colOrder[start] ?? 0
                  const k = table.colKeys[c] ?? []
                  const name =
                    columns.length > 0
                      ? label(k.slice(level, level + 1), colFmt.slice(level, level + 1))
                      : (colNames[c] ?? '')
                  const full = colNames[c] ?? ''
                  return (
                    <th
                      key={start}
                      scope={bottom ? 'col' : 'colgroup'}
                      colSpan={span}
                      data-col={bottom ? crossKey(full) : undefined}
                      aria-label={bottom ? name : undefined}
                      className={cn(sep, 'relative px-2 py-1 font-semibold', head.className)}
                      style={{ ...head.css, ...(bottom ? headSize : undefined) }}
                    >
                      {name}
                      {bottom && stacked && start === 0 && headerGrip}
                      {bottom && widthGrip(crossKey(full), full)}
                    </th>
                  )
                })}
                {level === 0 && layout.rowTotals && (
                  <th
                    scope="col"
                    rowSpan={levels.length}
                    data-col={TOTAL_KEY}
                    aria-label={t('documents.blockData.total')}
                    className={cn(
                      sep,
                      'relative px-2 py-1 align-bottom font-semibold',
                      head.className,
                    )}
                    style={{ ...head.css, ...(stacked ? undefined : headSize) }}
                  >
                    {t('documents.blockData.total')}
                    {widthGrip(TOTAL_KEY, t('documents.blockData.total'))}
                  </th>
                )}
              </tr>
            )
          })}
        </thead>
        <tbody>
          {shown.map((r) => {
            const k = table.rowKeys[r] ?? []
            return (
              <tr key={r} className="odd:bg-muted/30">
                {rowDims.map((d, i) => {
                  const text = d ? label(k.slice(i, i + 1), rowFmt.slice(i, i + 1)) : ''
                  const value = k[0]
                  return (
                    <th
                      key={d}
                      scope="row"
                      className={cn(
                        lines(false),
                        'relative px-2 py-1 font-medium',
                        rowLabel.className,
                      )}
                      style={{ ...rowLabel.css, ...rowSize }}
                    >
                      {i === 0 && (
                        <ResizeGrip
                          sizing={sizing}
                          target={{ row: 'data' }}
                          label={t('documents.blockData.resizeRows')}
                          focusable={r === shown[0]}
                        />
                      )}
                      {drillField !== undefined &&
                      onDrillPick &&
                      rows.length === 1 &&
                      rows[0] === drillField &&
                      isDrillValue(value) ? (
                        <DrillCell
                          text={text}
                          selected={drillPending === value}
                          onPick={() => {
                            onDrillPick(value, text)
                          }}
                        />
                      ) : (
                        text
                      )}
                    </th>
                  )
                })}
                {colOrder.map((c, at) => {
                  const st = styleAt?.(r, c)
                  return (
                    <td
                      key={c}
                      className={cn(
                        lines(at === colOrder.length - 1 && !layout.rowTotals),
                        'px-2 py-1 tabular-nums',
                        body.className,
                      )}
                      style={{ ...body.css, ...cellCss(st), ...rowSize }}
                    >
                      {st?.status && <StatusMark status={st.status} />}
                      {fmt(table.cell(r, c))}
                    </td>
                  )
                })}
                {layout.rowTotals && (
                  <td
                    className={cn(
                      lines(true),
                      'px-2 py-1 font-medium tabular-nums',
                      total.className,
                    )}
                    style={total.css}
                  >
                    {fmt(table.rowTotal(r))}
                  </td>
                )}
              </tr>
            )
          })}
        </tbody>
        {layout.columnTotals && (
          <tfoot>
            <tr className={layout.separators ? 'border-t-2' : undefined}>
              <th
                scope="row"
                colSpan={rowDims.length}
                className={cn(lines(false), 'px-2 py-1 font-semibold', rowLabel.className)}
                style={rowLabel.css}
              >
                {t('documents.blockData.total')}
              </th>
              {colOrder.map((c, at) => (
                <td
                  key={c}
                  className={cn(
                    lines(at === colOrder.length - 1 && !layout.rowTotals),
                    'px-2 py-1 font-semibold tabular-nums',
                    total.className,
                  )}
                  style={total.css}
                >
                  {fmt(table.colTotal(c))}
                </td>
              ))}
              {layout.rowTotals && (
                <td
                  className={cn(
                    lines(true),
                    'px-2 py-1 font-semibold tabular-nums',
                    total.className,
                  )}
                  style={total.css}
                >
                  {fmt(table.grandTotal)}
                </td>
              )}
            </tr>
          </tfoot>
        )}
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
  sizing,
  style,
  children,
}: {
  sizing: TableSizing
  style?: React.CSSProperties | undefined
  /** Resize grips. */
  children?: React.ReactNode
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
      data-col={axis === 'x' ? field : LABEL_KEY}
      // The header is named by its column, not by the resize grips inside it.
      aria-label={label}
      style={style}
      className={cn(
        'relative border-b px-2 text-left font-semibold select-none',
        sizing.resizable && 'pr-3 pointer-coarse:pr-6',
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
      {children}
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
  format,
  onInsert,
  sorts,
  onSort,
  drillField,
  onDrillPick,
  drillPending,
  aggregates,
  onResize,
}: {
  onResize?: ((sizes: TableSizes) => void) | undefined
  result: QueryResult
  fields: string[]
  layout: 'vertical' | 'horizontal' | 'form'
  blockId: string
  readOnly: boolean
  locale: string
  format: BlockFormat
  onInsert?: (payload: DragPayload, index: number) => void
  sorts?: readonly SortSpec[]
  onSort?: (field: string, dir: SortDir | undefined) => void
  drillField?: string | undefined
  onDrillPick?: ((value: DrillValue, label: string) => void) | undefined
  drillPending?: DrillValue | undefined
  /** Variables that are one aggregate of the result; a vertical table shows them in a footer. */
  aggregates?: ReadonlySet<string>
}) {
  const { t } = useTranslation()
  const sizing = useTableSizes(savedSizes(format), onResize)
  const cols = fields.map((f) => getColumn(result, f))
  const formatters = cols.map((c) =>
    createFormatter(c, locale, format.format?.[c.name], result.data[result.columns.indexOf(c)]),
  )
  const styles = format.columnStyle ?? {}
  const striped = format.striped !== false
  const styler = useMemo(
    () => createCellStyler(result, format.conditional ?? [], getVizPalette('light')),
    [result, format.conditional],
  )
  const hidden = (c: ResultColumn) => styles[c.name]?.hidden === true
  const alignOf = (c: ResultColumn, base: boolean) => {
    const a = styles[c.name]?.align
    return a ? ALIGN[a] : base ? 'text-right' : undefined
  }
  const text = (ci: number, r: number) => {
    const col = cols[ci]
    const values = col ? (result.data[result.columns.indexOf(col)] ?? []) : []
    return formatters[ci]?.(values[r] ?? null) ?? ''
  }
  // A cell of the drill dimension is a button that offers the drill; the others are text.
  const cell = (ci: number, r: number) => {
    const col = cols[ci]
    if (!col || !onDrillPick || col.name !== drillField || layout === 'form') return text(ci, r)
    const raw = (result.data[result.columns.indexOf(col)] ?? [])[r]
    if (!isDrillValue(raw)) return text(ci, r)
    return (
      <DrillCell
        text={text(ci, r)}
        selected={drillPending === raw}
        onPick={() => {
          onDrillPick(raw, text(ci, r))
        }}
      />
    )
  }
  const rowCount = Math.min(result.rowCount, MAX_ROWS)
  const isAggregateColumn = (name: string) =>
    isVariableItem(name) && (aggregates?.has(variableIdOf(name)) ?? false)
  const firstShown = cols.findIndex((c) => !hidden(c))
  const footer =
    layout === 'vertical' &&
    rowCount > 0 &&
    (format.totalsRow === true || cols.some((c) => isAggregateColumn(c.name)))
  const records = layout === 'horizontal' ? Math.min(rowCount, 50) : 1
  const keys =
    layout === 'vertical'
      ? cols.filter((c) => !hidden(c)).map((c) => c.name)
      : layout === 'form'
        ? [LABEL_KEY, VALUE_KEY]
        : [LABEL_KEY, ...Array.from({ length: records }, (_, r) => recordKey(r))]
  const sized = tableLayout(sizing.sizes, keys)
  const { rowHeight, headerHeight } = sizing.sizes
  const rowSize = rowHeight ? { height: rowHeight, paddingBlock: 0 } : undefined
  const headSize = headerHeight ? { height: headerHeight, paddingBlock: 0 } : undefined
  const widthGrip = (key: string, name: string) => (
    <ResizeGrip
      sizing={sizing}
      target={{ column: key }}
      label={t('documents.blockData.resizeColumn', { name })}
    />
  )
  const rowGrip = (row: 'data' | 'header', focusable: boolean) => (
    <ResizeGrip
      sizing={sizing}
      target={{ row }}
      label={t(
        row === 'data' ? 'documents.blockData.resizeRows' : 'documents.blockData.resizeHeader',
      )}
      focusable={focusable}
    />
  )
  const header = (
    c: ResultColumn,
    i: number,
    axis: 'x' | 'y',
    style: React.CSSProperties | undefined,
    grips: React.ReactNode,
  ) => (
    <FieldHeader
      sizing={sizing}
      style={style}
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
      className={axis === 'x' ? alignOf(c, false) : undefined}
    >
      {grips}
    </FieldHeader>
  )
  // One data cell: the column's style, conditional colours (with the status as text) and the value.
  const dataCell = (
    c: ResultColumn,
    ci: number,
    r: number,
    key: React.Key,
    column: string,
    grips?: React.ReactNode,
  ) => {
    const st = styler(r, c.name)
    const cs = styles[c.name]
    return (
      <td
        key={key}
        data-col={column}
        className={cn(
          'relative px-2 py-1',
          alignOf(c, isMeasure(c)),
          isMeasure(c) && 'tabular-nums',
          cs?.bold && 'font-semibold',
          cs?.wrap && 'break-words whitespace-normal',
        )}
        style={{ ...cellCss(st), ...rowSize }}
      >
        {st?.status && <StatusMark status={st.status} />}
        {cell(ci, r)}
        {grips}
      </td>
    )
  }
  const sum = (c: ResultColumn) =>
    (result.data[result.columns.indexOf(c)] ?? [])
      .slice(0, result.rowCount)
      .reduce<number>((acc, v) => acc + (toNumber(v) ?? 0), 0)
  const totalCell = (c: ResultColumn, ci: number, first: boolean) => {
    if (isAggregateColumn(c.name)) return cell(ci, 0)
    if (isNumericType(c.type)) return formatters[ci]?.(sum(c)) ?? ''
    return first ? t('documents.format.total') : ''
  }
  return (
    <div className="h-full overflow-auto p-1">
      <table
        className={cn('w-full border-collapse text-xs whitespace-nowrap', sized.className)}
        style={sized.style}
      >
        {sized.colgroup}
        {layout === 'vertical' && (
          <>
            <thead>
              <tr>
                {cols.map((c, i) =>
                  hidden(c)
                    ? null
                    : header(
                        c,
                        i,
                        'x',
                        headSize,
                        <>
                          {i === firstShown && rowGrip('header', true)}
                          {widthGrip(c.name, columnLabel(c))}
                        </>,
                      ),
                )}
              </tr>
            </thead>
            <tbody>
              {Array.from({ length: rowCount }, (_, r) => (
                <tr key={r} className={cn(striped && 'odd:bg-muted/30')}>
                  {cols.map((c, ci) =>
                    hidden(c)
                      ? null
                      : dataCell(
                          c,
                          ci,
                          r,
                          c.name,
                          c.name,
                          ci === firstShown && rowGrip('data', r === 0),
                        ),
                  )}
                </tr>
              ))}
            </tbody>
            {footer && (
              <tfoot>
                <tr className="border-t font-semibold">
                  {cols.map((c, ci) =>
                    hidden(c) ? null : (
                      <td key={c.name} className={cn('px-2 py-1 tabular-nums', alignOf(c, true))}>
                        {totalCell(c, ci, ci === firstShown)}
                      </td>
                    ),
                  )}
                </tr>
              </tfoot>
            )}
          </>
        )}
        {layout === 'horizontal' && (
          <tbody>
            {cols.map((c, ci) =>
              hidden(c) ? null : (
                <tr key={c.name} className={cn(striped && 'odd:bg-muted/30')}>
                  {header(
                    c,
                    ci,
                    'y',
                    rowSize,
                    <>
                      {rowGrip('data', ci === firstShown)}
                      {ci === firstShown && widthGrip(LABEL_KEY, columnLabel(c))}
                    </>,
                  )}
                  {Array.from({ length: records }, (_, r) =>
                    dataCell(
                      c,
                      ci,
                      r,
                      r,
                      recordKey(r),
                      ci === firstShown && widthGrip(recordKey(r), String(r + 1)),
                    ),
                  )}
                </tr>
              ),
            )}
          </tbody>
        )}
        {layout === 'form' && (
          <tbody>
            {cols.map((c, ci) =>
              hidden(c) ? null : (
                <tr key={c.name} className={cn(striped && 'odd:bg-muted/30')}>
                  {header(
                    c,
                    ci,
                    'y',
                    rowSize,
                    <>
                      {rowGrip('data', ci === firstShown)}
                      {ci === firstShown && widthGrip(LABEL_KEY, columnLabel(c))}
                    </>,
                  )}
                  {rowCount === 0 ? (
                    <td className="px-2 py-1">{t('documents.blockData.noRecord')}</td>
                  ) : (
                    dataCell(
                      c,
                      ci,
                      0,
                      'v',
                      VALUE_KEY,
                      ci === firstShown && widthGrip(VALUE_KEY, columnLabel(c)),
                    )
                  )}
                </tr>
              ),
            )}
          </tbody>
        )}
      </table>
    </div>
  )
}

/** The sizes a block's format keeps for its table. */
const savedSizes = (format: BlockFormat): TableSizes => ({
  widths: Object.fromEntries(
    Object.entries(format.columnStyle ?? {}).flatMap(([key, s]) =>
      s.width ? [[key, s.width]] : [],
    ),
  ),
  rowHeight: format.rowHeight,
  headerHeight: format.headerHeight,
})

/**
 * Column keys beside the column names: the columns of a list or form table and
 * of a cross table have no result column of their own.
 */
const LABEL_KEY = '$label'
/** A cross table has one label column per row dimension. */
const rowColumnKey = (dimension: string) => (dimension ? `$row:${dimension}` : LABEL_KEY)
const VALUE_KEY = '$value'
const recordKey = (r: number) => `$record:${r}`
const crossKey = (label: string) => `$col:${label}`.slice(0, 200)
const TOTAL_KEY = '$total'

const isDrillValue = (v: unknown): v is DrillValue =>
  (typeof v === 'string' && v !== '') || typeof v === 'number' || typeof v === 'boolean'

/**
 * A value that opens the drill action when tapped or pressed. At least 44 px
 * high and never hover only; its pointer events stay off the block's own drag
 * so a tap is a tap in design mode too.
 */
function DrillCell({
  text,
  selected,
  onPick,
}: {
  text: string
  selected: boolean
  onPick: () => void
}) {
  const { t } = useTranslation()
  return (
    <button
      type="button"
      aria-pressed={selected}
      aria-label={t('documents.drill.cell', { value: text })}
      className={cn(
        'inline-flex min-h-11 min-w-11 touch-manipulation items-center rounded-md px-1 text-left underline decoration-dotted underline-offset-4 outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50',
        selected && 'bg-primary/10 font-semibold text-primary',
      )}
      onPointerDown={(e) => {
        e.stopPropagation()
      }}
      onClick={onPick}
    >
      {text}
    </button>
  )
}
