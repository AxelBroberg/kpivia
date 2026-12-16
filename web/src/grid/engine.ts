import { toNumber } from '@/viz/result'
import type { Cell, ColumnType, QueryResult, ResultColumn } from '@/viz/types'

import type {
  AggregateSpec,
  GridEngine,
  GridQuery,
  GridResult,
  GridStep,
  QuickCalc,
} from './contract'
import { AGG, bucketLabel, compile, FormulaError } from './formula'
import { at, must } from '@/grid/util'

interface Table {
  columns: ResultColumn[]
  data: Cell[][]
  rows: number
}

const toTable = (r: QueryResult): Table => ({
  columns: r.columns.map((c) => ({ ...c })),
  data: r.data.map((c) => [...c]),
  rows: r.rowCount,
})

const fromTable = (t: Table): QueryResult => ({
  columns: t.columns,
  data: t.data,
  rowCount: t.rows,
  truncated: false,
})

const idx = (t: Table, name: string): number => {
  const i = t.columns.findIndex((c) => c.name === name)
  if (i < 0) {
    const hint = t.columns.find((c) => c.name.toLowerCase() === name.toLowerCase())
    throw new FormulaError(
      `There is no column "${name}"${hint ? `. Did you mean "${hint.name}"?` : ''}`,
    )
  }
  return i
}

const select = (t: Table, rows: number[]): Table => ({
  columns: t.columns,
  data: t.data.map((col) => rows.map((r) => col[r] ?? null)),
  rows: rows.length,
})

const keyOf = (t: Table, cols: number[], r: number) =>
  cols.map((c) => String(at(t.data, c)[r] ?? '')).join('\u0001')

function addColumn(t: Table, name: string, type: ColumnType, values: Cell[]): Table {
  if (t.columns.some((c) => c.name === name))
    throw new FormulaError(`A column named "${name}" already exists`)
  return { columns: [...t.columns, { name, type }], data: [...t.data, values], rows: t.rows }
}

function typeOf(values: Cell[]): ColumnType {
  const v = values.find((x) => x !== null)
  if (typeof v === 'number')
    return values.every((x) => x === null || Number.isInteger(x)) ? 'integer' : 'float'
  if (typeof v === 'boolean') return 'boolean'
  return 'string'
}

export function compare(a: Cell, op: string, b: Cell | undefined): boolean {
  if (op === 'blank') return a === null || a === ''
  if (op === 'notblank') return !(a === null || a === '')
  if (op === 'contains')
    return String(a ?? '')
      .toLowerCase()
      .includes(String(b ?? '').toLowerCase())
  if (a === null) return op === '!='
  const x = toNumber(a)
  const y = b === undefined ? null : toNumber(b)
  const c = x !== null && y !== null ? x - y : String(a).localeCompare(String(b ?? ''))
  switch (op) {
    case '=':
      return c === 0
    case '!=':
      return c !== 0
    case '>':
      return c > 0
    case '>=':
      return c >= 0
    case '<':
      return c < 0
    default:
      return c <= 0
  }
}

const scopeOf = (t: Table) => ({
  rowCount: t.rows,
  columnNames: t.columns.map((c) => c.name),
  column: (name: string) => {
    const i = t.columns.findIndex((c) => c.name === name)
    return i < 0 ? undefined : t.data[i]
  },
})

const QUICK: Record<QuickCalc, (c: string, by?: string) => string> = {
  running_sum: (c, by) => `RUNNING_SUM([${c}]${by ? `, [${by}]` : ''})`,
  pct_total: (c, by) => `SHARE([${c}]${by ? `, [${by}]` : ''})`,
  diff_prev: (c, by) => `[${c}] - PREVIOUS([${c}]${by ? `, [${by}]` : ''})`,
  pct_change: (c, by) =>
    `([${c}] - PREVIOUS([${c}]${by ? `, [${by}]` : ''})) / PREVIOUS([${c}]${by ? `, [${by}]` : ''})`,
  rank: (c, by) => `RANK([${c}]${by ? `, [${by}]` : ''})`,
  moving_avg: (c, by) => `MOVING_AVG([${c}], 3${by ? `, [${by}]` : ''})`,
}
export const quickFormula = (calc: QuickCalc, column: string, by?: string) =>
  QUICK[calc](column, by)

function quantileEdges(values: number[], q: number): number[] {
  const s = [...values].sort((a, b) => a - b)
  if (!s.length) return []
  return Array.from({ length: q - 1 }, (_, i) =>
    at(s, Math.min(s.length - 1, Math.floor(((i + 1) * s.length) / q))),
  )
}

function summarize(t: Table, by: string[], specs: AggregateSpec[], grandTotal: boolean): Table {
  const byIdx = by.map((b) => idx(t, b))
  const groups = new Map<string, number[]>()
  for (let r = 0; r < t.rows; r++) {
    const k = keyOf(t, byIdx, r)
    const g = groups.get(k)
    if (g) g.push(r)
    else groups.set(k, [r])
  }
  const columns: ResultColumn[] = [
    ...byIdx.map((i) => at(t.columns, i)),
    ...specs.map((s) => ({
      name: s.as,
      type: s.fn === 'count' || s.fn === 'countd' ? ('integer' as const) : ('float' as const),
    })),
  ]
  const data: Cell[][] = columns.map(() => [])
  const emit = (rows: number[], label: boolean) => {
    byIdx.forEach((c, j) =>
      at(data, j).push(label ? (j === 0 ? 'Total' : null) : at(at(t.data, c), at(rows, 0))),
    )
    specs.forEach((s, j) => {
      const col = at(t.data, idx(t, s.column))
      at(data, byIdx.length + j).push(at(AGG, s.fn.toUpperCase())(rows.map((r) => at(col, r))))
    })
  }
  for (const rows of groups.values()) emit(rows, false)
  let n = groups.size
  if (grandTotal && by.length) {
    emit(
      Array.from({ length: t.rows }, (_, i) => i),
      true,
    )
    n++
  }
  return { columns, data, rows: n }
}

function pivot(t: Table, step: Extract<GridStep, { kind: 'pivot' }>): Table {
  const rowIdx = step.rows.map((r) => idx(t, r))
  const colIdx = step.columns.map((c) => idx(t, c))
  const valCol = at(t.data, idx(t, step.value.column))
  const fn = at(AGG, step.value.fn.toUpperCase())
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
    if (step.show === 'pct_row') return rowTotal ? v / rowTotal : null
    if (step.show === 'pct_col') return colTotal.get(ck) ? v / must(colTotal.get(ck)) : null
    if (step.show === 'pct_total') return grand ? v / grand : null
    return v
  }
  const columns: ResultColumn[] = [
    ...rowIdx.map((i) => at(t.columns, i)),
    ...[...colKeys.values()].map((n) => ({ name: n || '(blank)', type: 'float' as const })),
  ]
  if (step.totals) columns.push({ name: 'Total', type: 'float' })
  const data: Cell[][] = columns.map(() => [])
  for (const [rk, rows] of rowKeys) {
    rowIdx.forEach((c, j) => at(data, j).push(at(at(t.data, c), at(rows, 0))))
    const rowTotal = value(rows) ?? 0
    let j = rowIdx.length
    for (const ck of colKeys.keys())
      at(data, j++).push(show(value(cell.get(`${rk}\u0002${ck}`)), rowTotal, ck))
    if (step.totals) at(data, j).push(show(rowTotal, rowTotal, '') ?? rowTotal)
  }
  if (step.totals && rowIdx.length) {
    rowIdx.forEach((_, j) => at(data, j).push(j === 0 ? 'Total' : null))
    let j = rowIdx.length
    for (const ck of colKeys.keys()) at(data, j++).push(show(colTotal.get(ck) ?? null, grand, ck))
    at(data, j).push(show(grand, grand, '') ?? grand)
  }
  return { columns, data, rows: data[0]?.length ?? 0 }
}

/** Runs one step over a table. Throws FormulaError with a readable message. */
export function applyStep(t: Table, s: GridStep, warn: (m: string) => void): Table {
  switch (s.kind) {
    case 'filter': {
      const c = at(t.data, idx(t, s.column))
      const keep: number[] = []
      c.forEach((v, r) => compare(v, s.op, s.value) && keep.push(r))
      return select(t, keep)
    }
    case 'sort': {
      const c = at(t.data, idx(t, s.column))
      const order = c.map((_, i) => i)
      const sign = s.dir === 'asc' ? 1 : -1
      order.sort((a, b) => {
        const x = at(c, a)
        const y = at(c, b)
        if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1
        const nx = toNumber(x)
        const ny = toNumber(y)
        const d = nx !== null && ny !== null ? nx - ny : String(x).localeCompare(String(y))
        return d * sign || a - b
      })
      return select(t, order)
    }
    case 'formula': {
      const { values, errors, firstError } = compile(s.formula, scopeOf(t)).evaluate()
      if (errors) warn(`${errors} cell(s) could not be calculated: ${firstError}`)
      return addColumn(t, s.name, typeOf(values), values)
    }
    case 'quick':
      return applyStep(
        t,
        { ...s, kind: 'formula', formula: quickFormula(s.calc, s.column, s.by) },
        warn,
      )
    case 'bucket': {
      const col = at(t.data, idx(t, s.column))
      const ns = col.map(toNumber)
      let labels: Cell[]
      if (s.method === 'width') {
        const w = s.width ?? 0
        if (!(w > 0)) throw new FormulaError('Width must be greater than zero')
        labels = ns.map((n) =>
          n === null ? null : `${Math.floor(n / w) * w}–${Math.floor(n / w) * w + w}`,
        )
      } else {
        const edges =
          s.method === 'edges'
            ? [...(s.edges ?? [])].sort((a, b) => a - b)
            : quantileEdges(
                ns.filter((n): n is number => n !== null),
                Math.max(2, s.quantiles ?? 4),
              )
        if (!edges.length)
          throw new FormulaError('Add at least one threshold, for example 100, 500')
        labels =
          s.method === 'edges'
            ? ns.map((n) => bucketLabel(n, edges))
            : ns.map((n) => (n === null ? null : `Q${edges.filter((e) => n >= e).length + 1}`))
      }
      return addColumn(t, s.name, 'string', labels)
    }
    case 'group': {
      const col = at(t.data, idx(t, s.column))
      const map = new Map<string, string>()
      for (const g of s.groups) for (const v of g.values) map.set(v, g.label)
      return addColumn(
        t,
        s.name,
        'string',
        col.map((v) => (v === null ? null : (map.get(String(v)) ?? s.other ?? String(v)))),
      )
    }
    case 'cases': {
      const tests = s.cases.map((c) => compile(c.when, scopeOf(t)).evaluate().values)
      const labels = Array.from({ length: t.rows }, (_, r) => {
        const i = tests.findIndex((v) => v[r] === true)
        return i < 0 ? s.otherwise : at(s.cases, i).label
      })
      return addColumn(t, s.name, 'string', labels)
    }
    case 'summarize':
      return summarize(t, s.by, s.aggregates, !!s.grandTotal)
    case 'topn': {
      const c = at(t.data, idx(t, s.column)).map(toNumber)
      const by = s.by ? idx(t, s.by) : -1
      const groups = new Map<string, number[]>()
      c.forEach((_, r) => {
        const k = by < 0 ? '' : String(at(t.data, by)[r] ?? '')
        const g = groups.get(k)
        if (g) g.push(r)
        else groups.set(k, [r])
      })
      const keep = new Set<number>()
      for (const rows of groups.values()) {
        rows
          .filter((r) => c[r] !== null)
          .sort(
            (a, b) =>
              (s.dir === 'top' ? must(c[b]) - must(c[a]) : must(c[a]) - must(c[b])) || a - b,
          )
          .slice(0, s.n)
          .forEach((r) => keep.add(r))
      }
      return select(
        t,
        [...keep].sort((a, b) => a - b),
      )
    }
    case 'hide': {
      const i = idx(t, s.column)
      return {
        columns: t.columns.filter((_, j) => j !== i),
        data: t.data.filter((_, j) => j !== i),
        rows: t.rows,
      }
    }
    case 'pivot':
      return pivot(t, s)
  }
}

/**
 * In-memory engine over a loaded result. Used for the sample data, Storybook
 * and tests; the server engine replaces it behind the same interface.
 */
export function createLocalEngine(base: QueryResult): GridEngine {
  return {
    run(query: GridQuery): Promise<GridResult> {
      let t = toTable(base)
      const warnings: GridResult['warnings'] = []
      for (const step of query.steps) {
        if (!step.enabled) continue
        try {
          t = applyStep(t, step, (message) => warnings.push({ stepId: step.id, message }))
        } catch (e) {
          if (!(e instanceof FormulaError)) throw e
          return Promise.resolve(
            finish(t, query, warnings, {
              stepId: step.id,
              message: e.message,
              position: e.position,
            }),
          )
        }
      }
      return Promise.resolve(finish(t, query, warnings))
    },
  }
}

function finish(
  t: Table,
  q: GridQuery,
  warnings: GridResult['warnings'],
  error?: GridResult['error'],
): GridResult {
  const offset = q.offset ?? 0
  const page =
    q.limit === undefined
      ? t
      : select(
          t,
          Array.from(
            { length: Math.max(0, Math.min(q.limit, t.rows - offset)) },
            (_, i) => offset + i,
          ),
        )
  return { result: fromTable(page), totalRows: t.rows, warnings, error }
}
