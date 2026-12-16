// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { toNumber, toTime } from '@/viz/result'
import type { Cell, ColumnType, QueryResult, ResultColumn } from '@/viz/types'

import type {
  GridBucketStep,
  GridColumn,
  GridDiagnostic,
  GridEngine,
  GridQuery,
  GridResult,
  GridStep,
  GridStepStatus,
  PivotView,
  QuickCalc,
} from './contract'
import {
  AGG,
  binIndex,
  closest,
  compareCells,
  compile,
  edgeLabels,
  FormulaError,
  parse,
  quantileEdges,
  type Node,
  type Scope,
} from './formula'
import { at, must } from './util'

type Kind = NonNullable<GridResult['rowKinds']>[number]
type Meta = Omit<GridColumn, 'name' | 'type'> & { byIndex?: number }

interface Table {
  columns: ResultColumn[]
  meta: Meta[]
  data: Cell[][]
  rows: number
  kinds?: Kind[]
}

const toTable = (r: QueryResult): Table => ({
  columns: r.columns.map((c) => ({ ...c })),
  meta: r.columns.map(() => ({ origin: 'base' })),
  data: r.data.map((c) => [...c]),
  rows: r.rowCount,
})

const fromTable = (t: Table): QueryResult => ({
  columns: t.columns,
  data: t.data,
  rowCount: t.rows,
  truncated: false,
})

/** The generated types mark spec defaults as required; wire data may still omit them. */
const dflt = <T>(v: T | undefined, d: T): T => v ?? d

const stepError = (message: string, field?: string, suggestion?: string) =>
  new FormulaError(message, undefined, { code: 'step', field, suggestion })

function idx(t: Table, name: string, field?: string): number {
  const i = t.columns.findIndex((c) => c.name === name)
  if (i >= 0) return i
  const hint = closest(
    name,
    t.columns.map((c) => c.name),
  )
  throw new FormulaError(
    `There is no column "${name}"${hint ? `. Did you mean "${hint}"?` : ''}`,
    undefined,
    { code: 'unknown_column', field, suggestion: hint },
  )
}

/** Keeps the given rows, in the given order. Row kinds do not survive. */
const pick = (t: Table, rows: number[]): Table => ({
  columns: t.columns,
  meta: t.meta,
  data: t.data.map((col) => rows.map((r) => col[r] ?? null)),
  rows: rows.length,
})

const keyOf = (t: Table, cols: number[], r: number) =>
  cols.map((c) => String(at(t.data, c)[r] ?? '')).join('\u0001')

function groupRows(t: Table, cols: number[]): Map<string, number[]> {
  const groups = new Map<string, number[]>()
  for (let r = 0; r < t.rows; r++) {
    const k = keyOf(t, cols, r)
    const g = groups.get(k)
    if (g) g.push(r)
    else groups.set(k, [r])
  }
  return groups
}

function typeOf(values: Cell[]): ColumnType {
  const v = values.find((x) => x !== null)
  if (typeof v === 'number')
    return values.every((x) => x === null || Number.isInteger(x)) ? 'integer' : 'float'
  if (typeof v === 'boolean') return 'boolean'
  return 'string'
}

const scopeOf = (t: Table): Scope => ({
  rowCount: t.rows,
  columnNames: t.columns.map((c) => c.name),
  column: (name: string) => {
    const i = t.columns.findIndex((c) => c.name === name)
    return i < 0 ? undefined : t.data[i]
  },
})

/** Runs `fn`; a FormulaError without a field gets `field`. */
function inField<T>(field: string, fn: () => T): T {
  try {
    return fn()
  } catch (e) {
    if (e instanceof FormulaError) e.field ??= field
    throw e
  }
}

/** Parses and checks a formula against the table, returning the parsed tree. */
function check(t: Table, src: string, field: string): Node {
  return inField(field, () => {
    const ast = parse(src)
    compile(ast, scopeOf(t))
    return ast
  })
}

/** Evaluates a formula over the whole table: one value per row. */
function evalColumn(t: Table, src: string, field: string): Cell[] {
  return inField(field, () => compile(src, scopeOf(t)).evaluate().values)
}

/** Evaluates an aggregate formula over a set of rows and returns its value. */
function evalOver(t: Table, ast: Node, rows: number[]): Cell {
  return compile(ast, scopeOf(pick(t, rows))).evaluate().values[0] ?? null
}

const refName = (name: string) => (/^[\p{L}_][\p{L}\p{N}_]*$/u.test(name) ? name : `[${name}]`)

function addColumn(t: Table, name: string, type: ColumnType, values: Cell[], meta: Meta): Table {
  if (!name.trim()) throw stepError('Give the new column a name', 'name')
  if (t.columns.some((c) => c.name === name))
    throw stepError(`A column named "${name}" already exists`, 'name')
  return {
    ...t,
    columns: [...t.columns, { name, type }],
    meta: [...t.meta, meta],
    data: [...t.data, values],
  }
}

/* ------------------------------------------------------------------ steps */

function applyFormula(t: Table, s: GridStep): Table {
  const spec = must(s.formula)
  const values = evalColumn(t, spec.expression, 'expression')
  const meta: Meta = { origin: 'formula', stepId: s.id, expression: spec.expression }
  const i = t.columns.findIndex((c) => c.name === spec.name)
  if (i >= 0 && spec.replace) {
    return {
      ...t,
      columns: t.columns.map((c, j) => (j === i ? { name: c.name, type: typeOf(values) } : c)),
      meta: t.meta.map((m, j) => (j === i ? meta : m)),
      data: t.data.map((c, j) => (j === i ? values : c)),
    }
  }
  return addColumn(t, spec.name, typeOf(values), values, meta)
}

function applyFilter(t: Table, s: GridStep): Table {
  const values = evalColumn(t, must(s.filter).expression, 'expression')
  const keep: number[] = []
  values.forEach((v, r) => {
    if (v === true) keep.push(r)
  })
  return pick(t, keep)
}

function applyGroup(t: Table, s: GridStep): Table {
  const spec = must(s.group)
  const byIdx = spec.by.map((b) => idx(t, b, 'by'))
  const asts = (spec.aggregates ?? []).map((a, i) =>
    check(t, a.expression, `aggregates[${i}].expression`),
  )
  const names = [...spec.by, ...(spec.aggregates ?? []).map((a) => a.name)]
  if (new Set(names).size !== names.length)
    throw stepError('Each output column needs its own name', 'aggregates')

  const groups = [...groupRows(t, byIdx).values()]
  const subtotals = dflt(spec.subtotals, false)
  if (subtotals && byIdx.length > 1) {
    // Keep the groups of each leading prefix together, in first-appearance order.
    const ranks = Array.from({ length: byIdx.length - 1 }, (_, l) => {
      const m = new Map<string, number>()
      for (const g of groups) {
        const k = keyOf(t, byIdx.slice(0, l + 1), at(g, 0))
        if (!m.has(k)) m.set(k, m.size)
      }
      return m
    })
    const rankOf = (g: number[], l: number) =>
      must(must(ranks[l]).get(keyOf(t, byIdx.slice(0, l + 1), at(g, 0))))
    groups
      .map((g, i) => ({ g, i }))
      .sort((a, b) => {
        for (let l = 0; l < ranks.length; l++) {
          const d = rankOf(a.g, l) - rankOf(b.g, l)
          if (d) return d
        }
        return a.i - b.i
      })
      .forEach((x, i) => {
        groups[i] = x.g
      })
  }

  const columns: ResultColumn[] = [
    ...byIdx.map((i) => at(t.columns, i)),
    ...asts.map((_, j) => ({ name: at(names, byIdx.length + j), type: 'float' as const })),
  ]
  const data: Cell[][] = columns.map(() => [])
  const kinds: Kind[] = []
  const emit = (rows: number[], kind: Kind) => {
    const level = kind.kind === 'subtotal' ? (kind.level ?? 0) : byIdx.length
    byIdx.forEach((c, j) => at(data, j).push(j < level ? at(at(t.data, c), at(rows, 0)) : null))
    asts.forEach((ast, j) => at(data, byIdx.length + j).push(evalOver(t, ast, rows)))
    kinds.push(kind)
  }
  groups.forEach((g, gi) => {
    emit(g, { kind: 'data' })
    if (!subtotals) return
    const nextG = groups[gi + 1]
    for (let l = byIdx.length - 1; l >= 1; l--) {
      const prefix = byIdx.slice(0, l)
      const key = keyOf(t, prefix, at(g, 0))
      if (nextG && keyOf(t, prefix, at(nextG, 0)) === key) break
      const rows = groups.filter((x) => keyOf(t, prefix, at(x, 0)) === key).flat()
      emit(rows, { kind: 'subtotal', level: l })
    }
  })
  asts.forEach((_, j) => {
    at(columns, byIdx.length + j).type = typeOf(at(data, byIdx.length + j))
  })
  const meta: Meta[] = [
    ...byIdx.map((_, j) => ({
      origin: 'group' as const,
      stepId: s.id,
      isGroup: true,
      byIndex: j,
    })),
    ...(spec.aggregates ?? []).map((a) => ({
      origin: 'aggregate' as const,
      stepId: s.id,
      expression: a.expression,
    })),
  ]
  return { columns, meta, data, rows: kinds.length, kinds: subtotals ? kinds : undefined }
}

function datePart(c: Cell, part: string, fiscalStart: number): Cell {
  const t = toTime(c)
  if (t === null) return null
  const d = new Date(t)
  const month = d.getUTCMonth() + 1
  const fiscalMonth = ((month - fiscalStart + 12) % 12) + 1
  switch (part) {
    case 'year':
      return d.getUTCFullYear()
    case 'quarter':
      return Math.floor((month - 1) / 3) + 1
    case 'month':
      return month
    case 'week': {
      // ISO 8601 week number.
      const x = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate()))
      x.setUTCDate(x.getUTCDate() + 4 - (x.getUTCDay() || 7))
      const start = Date.UTC(x.getUTCFullYear(), 0, 1)
      return Math.ceil(((x.getTime() - start) / 86_400_000 + 1) / 7)
    }
    case 'dayOfWeek':
      return d.getUTCDay() || 7
    case 'dayOfMonth':
      return d.getUTCDate()
    case 'hour':
      return d.getUTCHours()
    case 'fiscalYear':
      return d.getUTCFullYear() + (fiscalStart > 1 && month >= fiscalStart ? 1 : 0)
    case 'fiscalQuarter':
      return Math.floor((fiscalMonth - 1) / 3) + 1
    default:
      return fiscalMonth
  }
}

function bucketLabels(t: Table, spec: GridBucketStep): { labels: Cell[]; expression?: string } {
  if (spec.method === 'conditions') {
    const c = must(spec.conditions)
    const tests = c.tiers.map((tier, i) => evalColumn(t, tier.when, `tiers[${i}].when`))
    return {
      labels: Array.from({ length: t.rows }, (_, r) => {
        const i = tests.findIndex((v) => v[r] === true)
        return i < 0 ? (c.otherwise ?? null) : at(c.tiers, i).label
      }),
      expression: `IFS(${c.tiers.map((x) => `${x.when}, "${x.label}"`).join(', ')}${c.otherwise ? `, TRUE, "${c.otherwise}"` : ''})`,
    }
  }
  const col = at(t.data, idx(t, spec.column ?? '', 'column'))
  const ref = refName(spec.column ?? '')
  const ns = col.map(toNumber)
  switch (spec.method) {
    case 'width': {
      const w = must(spec.width)
      const start = w.start ?? 0
      if (!(w.size > 0)) throw stepError('Width must be greater than zero', 'width.size')
      const round = (x: number) => Number(x.toFixed(10))
      return {
        labels: ns.map((n) => {
          if (n === null) return null
          const lo = start + Math.floor((n - start) / w.size) * w.size
          return `${round(lo)} to ${round(lo + w.size)}`
        }),
      }
    }
    case 'edges': {
      const e = must(spec.edges)
      const edges = [...e.edges].sort((a, b) => a - b)
      if (!edges.length) throw stepError('Add at least one edge, for example 100, 500', 'edges')
      const labels = e.labels ?? edgeLabels(edges)
      if (labels.length !== edges.length + 1)
        throw stepError(`Give ${edges.length + 1} labels, one more than there are edges`, 'edges')
      return {
        labels: ns.map((n) => (n === null ? null : at(labels, binIndex(n, edges, e.rightClosed)))),
        expression: `BUCKET(${ref}, ${edges.join(', ')})`,
      }
    }
    case 'quantile': {
      const q = must(spec.quantile)
      const edges = quantileEdges(
        ns.filter((n): n is number => n !== null),
        q.count,
      )
      const labels = q.labels ?? Array.from({ length: q.count }, (_, i) => `Q${i + 1}`)
      return {
        labels: ns.map((n) => {
          if (n === null) return null
          const i = binIndex(n, edges)
          return labels[i] ?? `Q${i + 1}`
        }),
        expression: `QUANTILE_BUCKET(${ref}, ${q.count})`,
      }
    }
    case 'values': {
      const v = must(spec.values)
      const map = new Map<string, string>()
      for (const g of v.groups) for (const x of g.values) map.set(String(x), g.label)
      return {
        labels: col.map((x) =>
          x === null ? null : (map.get(String(x)) ?? v.otherwise ?? String(x)),
        ),
      }
    }
    case 'dateParts': {
      const d = must(spec.dateParts)
      return {
        labels: col.map((x) => datePart(x, d.part, dflt(d.fiscalYearStartMonth, 1))),
      }
    }
    case 'topN': {
      const n = must(spec.topN)
      const by = n.by ?? 'COUNT()'
      const ast = check(t, by, 'by')
      const groups = groupRows(t, [idx(t, spec.column ?? '', 'column')])
      const scored = [...groups.values()]
        .filter((rows) => col[at(rows, 0)] !== null)
        .map((rows, i) => ({ rows, i, score: toNumber(evalOver(t, ast, rows)) }))
        .sort((a, b) => {
          if (a.score === null || b.score === null)
            return compareCells(a.score, b.score) || a.i - b.i
          return (n.ascending ? a.score - b.score : b.score - a.score) || a.i - b.i
        })
      const keep = new Set<string>(
        scored.slice(0, n.n).map((x) => String(col[at(x.rows, 0)] ?? '')),
      )
      return {
        labels: col.map((x) =>
          x === null ? null : keep.has(String(x)) ? x : dflt(n.otherLabel, 'Other'),
        ),
        expression: `TOP_N_OTHER(${ref}, ${n.n}, ${by})`,
      }
    }
  }
  return { labels: [] }
}

function applyBucket(t: Table, s: GridStep): Table {
  const spec = must(s.bucket)
  const { labels, expression } = bucketLabels(t, spec)
  return addColumn(t, spec.name, spec.method === 'dateParts' ? 'integer' : typeOf(labels), labels, {
    origin: 'bucket',
    stepId: s.id,
    isGroup: true,
    expression,
  })
}

function applyKeepGroups(t: Table, s: GridStep): Table {
  const spec = must(s.keepGroups)
  const byIdx = spec.by.map((b) => idx(t, b, 'by'))
  const ast = check(t, spec.condition, 'condition')
  const keep: number[] = []
  for (const rows of groupRows(t, byIdx).values())
    if (evalOver(t, ast, rows) === true) keep.push(...rows)
  return pick(
    t,
    keep.sort((a, b) => a - b),
  )
}

function applyTopN(t: Table, s: GridStep): Table {
  const spec = must(s.topN)
  const rank = evalColumn(t, spec.rankBy, 'rankBy').map(toNumber)
  const byIdx = (spec.by ?? []).map((b) => idx(t, b, 'by'))
  const sign = spec.ascending ? 1 : -1
  const keep: number[] = []
  for (const rows of groupRows(t, byIdx).values()) {
    const ranked = rows
      .filter((r) => rank[r] !== null)
      .sort((a, b) => sign * (must(rank[a]) - must(rank[b])) || a - b)
    if (spec.ties === 'rank') {
      // Keep every row whose rank (1 + rows strictly ahead) is within n.
      ranked.forEach((r, j) => {
        let first = j
        while (first > 0 && rank[at(ranked, first - 1)] === rank[r]) first--
        if (first < spec.n) keep.push(r)
      })
    } else keep.push(...ranked.slice(0, spec.n))
  }
  return pick(
    t,
    keep.sort((a, b) => a - b),
  )
}

function applySelect(t: Table, s: GridStep): Table {
  const cols = must(s.select).columns
  const picked = cols.map((c, i) => ({
    i: idx(t, c.name, `columns[${i}].name`),
    as: c.as ?? c.name,
  }))
  const names = picked.map((p) => p.as)
  if (new Set(names).size !== names.length)
    throw stepError('Two columns would have the same name', 'columns')
  return {
    columns: picked.map((p) => ({ ...at(t.columns, p.i), name: p.as })),
    meta: picked.map((p) => at(t.meta, p.i)),
    data: picked.map((p) => at(t.data, p.i)),
    rows: t.rows,
    kinds: t.kinds,
  }
}

/** Runs one step over a table. Throws FormulaError with a readable message. */
function applyStep(t: Table, s: GridStep): Table {
  const need = (spec: unknown) => {
    if (!spec) throw stepError(`The "${s.op}" step needs its "${s.op}" settings`, s.op)
  }
  switch (s.op) {
    case 'formula':
      need(s.formula)
      return applyFormula(t, s)
    case 'filter':
      need(s.filter)
      return applyFilter(t, s)
    case 'group':
      need(s.group)
      return applyGroup(t, s)
    case 'bucket':
      need(s.bucket)
      return applyBucket(t, s)
    case 'keepGroups':
      need(s.keepGroups)
      return applyKeepGroups(t, s)
    case 'topN':
      need(s.topN)
      return applyTopN(t, s)
    case 'select':
      need(s.select)
      return applySelect(t, s)
    case 'pivot':
      // Pivots run on the server (ADR-0013); the in-browser engine is a mock.
      throw stepError('Pivot steps are computed by the server', s.op)
  }
}

/* -------------------------------------------------------------- the engine */

const diagnostic = (e: FormulaError): GridDiagnostic => ({
  severity: 'error',
  code: e.code,
  message: e.message,
  field: e.field,
  start: e.position,
  end: e.position === undefined ? undefined : (e.end ?? e.position + 1),
  suggestion: e.suggestion,
})

/** Re-runs the aggregates of the last group step over all rows that entered it. */
function grandTotal(t: Table, before: Table, groupId: string): Cell[] {
  return t.columns.map((_, j) => {
    const m = at(t.meta, j)
    if (m.stepId !== groupId) return null
    if (m.origin === 'group') return m.byIndex === 0 ? 'Total' : null
    if (m.origin === 'aggregate' && m.expression) {
      try {
        return evalOver(
          before,
          parse(m.expression),
          Array.from({ length: before.rows }, (_, i) => i),
        )
      } catch (e) {
        if (e instanceof FormulaError) return null
        throw e
      }
    }
    return null
  })
}

function sortTable(t: Table, sort: NonNullable<GridQuery['sort']>): Table {
  const keys = sort
    .map((k) => ({ col: t.columns.findIndex((c) => c.name === k.column), desc: !!k.desc }))
    .filter((k) => k.col >= 0)
  if (!keys.length) return t
  const order = Array.from({ length: t.rows }, (_, i) => i)
  order.sort((a, b) => {
    for (const k of keys) {
      const x = at(t.data, k.col)[a] ?? null
      const y = at(t.data, k.col)[b] ?? null
      if (x === null || y === null) {
        if (x !== y) return x === null ? 1 : -1
        continue
      }
      const d = compareCells(x, y)
      if (d) return k.desc ? -d : d
    }
    return a - b
  })
  return pick(t, order)
}

/**
 * In-memory engine over a loaded result. Used for the sample data, Storybook
 * and tests; the server engine replaces it behind the same interface and
 * speaks the same request and response shapes. `query.base` is ignored.
 */
export function createLocalEngine(base: QueryResult): GridEngine {
  return {
    run(query: GridQuery): Promise<GridResult> {
      let t = toTable(base)
      const statuses: GridStepStatus[] = []
      const seen = new Set<string>()
      let lastGroup: { id: string; before: Table } | undefined
      let failed = false
      for (const step of query.steps ?? []) {
        if (step.disabled) {
          statuses.push({ id: step.id, status: 'disabled', rowCount: failed ? undefined : t.rows })
          continue
        }
        if (failed) {
          statuses.push({ id: step.id, status: 'skipped' })
          continue
        }
        try {
          if (seen.has(step.id)) throw stepError(`Step id "${step.id}" is used twice`, 'id')
          seen.add(step.id)
          const before = t
          t = applyStep(t, step)
          if (step.op === 'group') lastGroup = { id: step.id, before }
          statuses.push({ id: step.id, status: 'ok', rowCount: t.rows })
        } catch (e) {
          if (!(e instanceof FormulaError)) throw e
          failed = true
          statuses.push({ id: step.id, status: 'error', error: diagnostic(e) })
        }
      }

      let out = query.sort?.length ? sortTable(t, query.sort) : t
      const totalRows = out.rows
      const offset = dflt(query.offset, 0)
      const end = query.limit === undefined ? out.rows : Math.min(out.rows, offset + query.limit)
      let kinds = out.kinds?.slice(offset, end)
      if (offset > 0 || end < out.rows) {
        const rows = Array.from({ length: Math.max(0, end - offset) }, (_, i) => offset + i)
        out = pick(out, rows)
      }
      if (query.totals && lastGroup && !failed) {
        const row = grandTotal(out, lastGroup.before, lastGroup.id)
        kinds ??= Array.from({ length: out.rows }, (): Kind => ({ kind: 'data' }))
        out = {
          ...out,
          data: out.data.map((c, j) => [...c, row[j] ?? null]),
          rows: out.rows + 1,
        }
        kinds = [...kinds, { kind: 'grandTotal', level: 0 }]
      }
      const columns: GridColumn[] = out.columns.map((c, j) => {
        const m = at(out.meta, j)
        return {
          name: c.name,
          type: c.type,
          origin: m.origin,
          stepId: m.stepId,
          expression: m.expression,
          isGroup: m.isGroup,
        }
      })
      return Promise.resolve({
        result: fromTable(out),
        columns,
        steps: statuses,
        totalRows,
        rowKinds: kinds,
      })
    },
  }
}

/* ------------------------------------------------------------ quick calcs */

export interface QuickOptions {
  /** Group column: the calculation restarts in each group. */
  by?: string
  /** Column that gives the row order for running, moving and previous-row calculations. */
  order?: string
}

/** Calculations that depend on row order, so the user must say what orders the rows. */
export const ORDERED_QUICK: readonly QuickCalc[] = [
  'running_sum',
  'diff_prev',
  'pct_change',
  'moving_avg',
  'ytd',
  'yoy',
]

const clauses = ({ by, order }: QuickOptions) =>
  `${order ? ` ORDER BY [${order}]` : ''}${by ? ` BY [${by}]` : ''}`

const QUICK: Record<QuickCalc, (c: string, o: QuickOptions) => string> = {
  running_sum: (c, o) => `RUNNING_SUM([${c}]${clauses(o)})`,
  pct_total: (c, o) => `SHARE([${c}]${clauses({ by: o.by })})`,
  diff_prev: (c, o) => `[${c}] - LAG([${c}]${clauses(o)})`,
  pct_change: (c, o) => {
    const lag = `LAG([${c}]${clauses(o)})`
    return `([${c}] - ${lag}) / ${lag}`
  },
  rank: (c, o) => `RANK([${c}]${clauses({ by: o.by })})`,
  moving_avg: (c, o) => `MOVING_AVG([${c}], 3${clauses(o)})`,
  // Year to date: the running total restarts each year of the ordering column.
  ytd: (c, o) =>
    `RUNNING_SUM([${c}] ORDER BY [${o.order ?? ''}] BY YEAR([${o.order ?? ''}])${o.by ? `, [${o.by}]` : ''})`,
  // Change from the same period last year, for monthly rows (12 rows back).
  yoy: (c, o) => {
    const lag = `LAG([${c}], 12${clauses(o)})`
    return `([${c}] - ${lag}) / ${lag}`
  },
}

/** The formula behind a quick calculation, in the contract syntax. */
export const quickFormula = (calc: QuickCalc, column: string, options: QuickOptions = {}) =>
  QUICK[calc](column, options)

/* ------------------------------------------------------------------ pivot */

/** Client-side pivot over a result: rows by columns, one aggregate in the cells. */
export function buildPivot(result: QueryResult, view: PivotView): QueryResult {
  const t = toTable(result)
  const rowIdx = view.rows.map((r) => idx(t, r))
  const colIdx = view.columns.map((c) => idx(t, c))
  const valCol = at(t.data, idx(t, view.value.column))
  const fn = at(AGG, view.value.fn.toUpperCase())
  const rowKeys = new Map<string, number[]>()
  const colKeys = new Map<string, string>()
  const cell = new Map<string, number[]>()
  for (let r = 0; r < t.rows; r++) {
    const rk = keyOf(t, rowIdx, r)
    const ck = keyOf(t, colIdx, r)
    const rr = rowKeys.get(rk)
    if (rr) rr.push(r)
    else rowKeys.set(rk, [r])
    colKeys.set(ck, colIdx.map((c) => String(at(t.data, c)[r] ?? '')).join(' / '))
    const k = `${rk}\u0002${ck}`
    const cc = cell.get(k)
    if (cc) cc.push(r)
    else cell.set(k, [r])
  }
  const value = (rows: number[] | undefined) =>
    rows ? toNumber(fn(rows.map((r) => at(valCol, r)))) : null
  const all = Array.from({ length: t.rows }, (_, i) => i)
  const grand = value(all) ?? 0
  const colTotal = new Map<string, number>()
  for (const ck of colKeys.keys()) {
    colTotal.set(ck, value(all.filter((r) => keyOf(t, colIdx, r) === ck)) ?? 0)
  }
  const show = (v: number | null, rowTotal: number, ck: string) => {
    if (v === null) return null
    if (view.show === 'pct_row') return rowTotal ? v / rowTotal : null
    if (view.show === 'pct_col') return colTotal.get(ck) ? v / must(colTotal.get(ck)) : null
    if (view.show === 'pct_total') return grand ? v / grand : null
    return v
  }
  const withColumns = colIdx.length > 0
  const columns: ResultColumn[] = [
    ...rowIdx.map((i) => at(t.columns, i)),
    ...[...colKeys.values()].map((n) => ({
      name: withColumns ? n || '(blank)' : view.value.column,
      type: 'float' as const,
    })),
  ]
  const showTotalColumn = view.totals && withColumns
  if (showTotalColumn) columns.push({ name: 'Total', type: 'float' })
  const data: Cell[][] = columns.map(() => [])
  for (const [rk, rows] of rowKeys) {
    rowIdx.forEach((c, j) => at(data, j).push(at(at(t.data, c), at(rows, 0))))
    const rowTotal = value(rows) ?? 0
    let j = rowIdx.length
    for (const ck of colKeys.keys())
      at(data, j++).push(show(value(cell.get(`${rk}\u0002${ck}`)), rowTotal, ck))
    if (showTotalColumn) at(data, j).push(show(rowTotal, rowTotal, '') ?? rowTotal)
  }
  if (view.totals && rowIdx.length) {
    rowIdx.forEach((_, j) => at(data, j).push(j === 0 ? 'Total' : null))
    let j = rowIdx.length
    for (const ck of colKeys.keys()) at(data, j++).push(show(colTotal.get(ck) ?? null, grand, ck))
    if (showTotalColumn) at(data, j).push(show(grand, grand, '') ?? grand)
  }
  const rows = data[0]?.length ?? 0
  return { columns, data, rowCount: rows, truncated: false }
}
