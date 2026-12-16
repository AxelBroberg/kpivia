// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { toNumber, toTime } from '@/viz/result'
import type { Cell } from '@/viz/types'
import { at, must } from '@/grid/util'

export interface FormulaErrorOptions {
  /** Machine-readable code: unknown_column, unknown_function, wrong_arg_count, syntax, step. */
  code?: string
  /** Offset just past the offending text. */
  end?: number
  /** A replacement that would fix it. */
  suggestion?: string
  /** Which property of the step the error is about, such as `expression`. */
  field?: string
}

export class FormulaError extends Error {
  position?: number
  code: string
  end?: number
  suggestion?: string
  field?: string
  constructor(message: string, position?: number, opts: FormulaErrorOptions = {}) {
    super(message)
    this.name = 'FormulaError'
    this.position = position
    this.code = opts.code ?? 'syntax'
    this.end = opts.end
    this.suggestion = opts.suggestion
    this.field = opts.field
  }
}

/* ---------------------------------------------------------------- tokens */

type Token =
  | { t: 'num'; v: number; pos: number }
  | { t: 'str'; v: string; pos: number }
  | { t: 'ref'; v: string; pos: number }
  | { t: 'id'; v: string; pos: number }
  | { t: 'op'; v: string; pos: number }
  | { t: 'end'; v: ''; pos: number }

const OPS = [
  '<>',
  '<=',
  '>=',
  '!=',
  '+',
  '-',
  '*',
  '/',
  '^',
  '&',
  '=',
  '<',
  '>',
  '(',
  ')',
  ',',
  '%',
]

export function tokenize(src: string): Token[] {
  const out: Token[] = []
  let i = 0
  while (i < src.length) {
    const c = at(src, i)
    if (/\s/.test(c)) {
      i++
    } else if (/[0-9.]/.test(c)) {
      const m = /^(\d+\.?\d*|\.\d+)(e[+-]?\d+)?/i.exec(src.slice(i))
      if (!m) throw new FormulaError(`Unexpected "${c}"`, i)
      out.push({ t: 'num', v: Number(m[0]), pos: i })
      i += m[0].length
    } else if (c === '"') {
      let j = i + 1
      let s = ''
      while (j < src.length && (src[j] !== '"' || src[j + 1] === '"')) {
        if (src[j] === '"') j++
        s += src.charAt(j)
        j++
      }
      if (j >= src.length) throw new FormulaError('Text is missing its closing quote', i)
      out.push({ t: 'str', v: s, pos: i })
      i = j + 1
    } else if (c === '[') {
      const j = src.indexOf(']', i)
      if (j < 0) throw new FormulaError('Column name is missing its closing "]"', i)
      out.push({ t: 'ref', v: src.slice(i + 1, j), pos: i })
      i = j + 1
    } else if (/[\p{L}_]/u.test(c)) {
      const m = must(/^[\p{L}\p{N}_.]*/u.exec(src.slice(i)))[0]
      out.push({ t: 'id', v: m, pos: i })
      i += m.length
    } else {
      const op = OPS.find((o) => src.startsWith(o, i))
      if (!op) throw new FormulaError(`Unexpected "${c}"`, i)
      out.push({ t: 'op', v: op, pos: i })
      i += op.length
    }
  }
  out.push({ t: 'end', v: '', pos: src.length })
  return out
}

/* ------------------------------------------------------------------- AST */

export type Node =
  | { k: 'lit'; v: Cell; pos: number }
  | { k: 'ref'; name: string; pos: number; bracketed: boolean }
  | { k: 'un'; op: string; a: Node; pos: number }
  | { k: 'bin'; op: string; a: Node; b: Node; pos: number }
  | {
      k: 'call'
      name: string
      args: Node[]
      orderBy: Node[]
      by: Node[]
      pos: number
    }

const PREC: Record<string, number> = {
  OR: 1,
  AND: 2,
  '=': 3,
  '<>': 3,
  '!=': 3,
  '<': 3,
  '>': 3,
  '<=': 3,
  '>=': 3,
  '&': 4,
  '+': 5,
  '-': 5,
  '*': 6,
  '/': 6,
  '^': 7,
}

export function parse(src: string): Node {
  const lead = /^\s*=/.exec(src)
  const toks = tokenize(lead ? ' '.repeat(lead[0].length) + src.slice(lead[0].length) : src)
  let p = 0
  const peek = () => at(toks, p)
  const next = () => at(toks, p++)
  const isOp = (v: string) => peek().t === 'op' && peek().v === v
  const isKw = (v: string, off = 0) => {
    const tk = at(toks, Math.min(p + off, toks.length - 1))
    return tk.t === 'id' && tk.v.toUpperCase() === v
  }
  const infix = (tk: Token): string | undefined => {
    if (tk.t === 'op') return tk.v in PREC ? tk.v : undefined
    if (tk.t === 'id') {
      const up = tk.v.toUpperCase()
      return up === 'AND' || up === 'OR' ? up : undefined
    }
    return undefined
  }

  function expr(min: number): Node {
    let left = unary()
    for (;;) {
      const tk = peek()
      const op = infix(tk)
      const prec = op === undefined ? undefined : PREC[op]
      if (op === undefined || prec === undefined || prec < min) return left
      next()
      // ^ is right associative.
      const right = expr(op === '^' ? prec : prec + 1)
      left = { k: 'bin', op, a: left, b: right, pos: tk.pos }
    }
  }
  function unary(): Node {
    const tk = peek()
    if (tk.t === 'op' && (tk.v === '-' || tk.v === '+')) {
      next()
      return { k: 'un', op: tk.v, a: unary(), pos: tk.pos }
    }
    if (tk.t === 'id' && tk.v.toUpperCase() === 'NOT') {
      next()
      // NOT binds looser than comparison: NOT a = b is NOT (a = b).
      return { k: 'un', op: 'NOT', a: expr(3), pos: tk.pos }
    }
    return postfix()
  }
  function postfix(): Node {
    let n = primary()
    while (isOp('%')) {
      const tk = next()
      n = { k: 'bin', op: '/', a: n, b: { k: 'lit', v: 100, pos: tk.pos }, pos: tk.pos }
    }
    return n
  }
  function exprList(): Node[] {
    const out = [expr(1)]
    while (isOp(',')) {
      next()
      out.push(expr(1))
    }
    return out
  }
  const atClause = () => isKw('BY') || (isKw('ORDER') && isKw('BY', 1))
  function primary(): Node {
    const tk = next()
    switch (tk.t) {
      case 'num':
        return { k: 'lit', v: tk.v, pos: tk.pos }
      case 'str':
        return { k: 'lit', v: tk.v, pos: tk.pos }
      case 'ref':
        return { k: 'ref', name: tk.v, pos: tk.pos, bracketed: true }
      case 'id': {
        const up = tk.v.toUpperCase()
        if (isOp('(')) {
          next()
          let args: Node[] = []
          let orderBy: Node[] = []
          let by: Node[] = []
          if (!isOp(')') && !atClause()) args = exprList()
          if (isKw('ORDER') && isKw('BY', 1)) {
            next()
            next()
            orderBy = exprList()
          }
          if (isKw('BY')) {
            next()
            by = exprList()
          }
          if (!isOp(')'))
            throw new FormulaError('Expected ")" to close the function call', peek().pos)
          next()
          return { k: 'call', name: up, args, orderBy, by, pos: tk.pos }
        }
        if (up === 'TRUE' || up === 'FALSE') return { k: 'lit', v: up === 'TRUE', pos: tk.pos }
        if (up === 'NULL' || up === 'BLANK') return { k: 'lit', v: null, pos: tk.pos }
        // A bare word is a column reference: revenue is the same as [revenue].
        return { k: 'ref', name: tk.v, pos: tk.pos, bracketed: false }
      }
      case 'op':
        if (tk.v === '(') {
          const n = expr(1)
          if (!isOp(')')) throw new FormulaError('Expected ")"', peek().pos)
          next()
          return n
        }
        throw new FormulaError(`Unexpected "${tk.v}"`, tk.pos)
      default:
        throw new FormulaError('The formula ends too early', tk.pos)
    }
  }

  if (peek().t === 'end')
    throw new FormulaError('Type a formula, for example [Price] * [Quantity]', 0)
  const n = expr(1)
  if (peek().t !== 'end') throw new FormulaError(`Unexpected "${peek().v}"`, peek().pos)
  return n
}

/** Names of the columns a formula reads, in order of first use. */
export function referencedColumns(node: Node, out = new Set<string>()): Set<string> {
  if (node.k === 'ref') out.add(node.name)
  else if (node.k === 'un') referencedColumns(node.a, out)
  else if (node.k === 'bin') {
    referencedColumns(node.a, out)
    referencedColumns(node.b, out)
  } else if (node.k === 'call')
    [...node.args, ...node.orderBy, ...node.by].forEach((a) => referencedColumns(a, out))
  return out
}

/* ------------------------------------------------------------- functions */

export type FnCategory = 'math' | 'text' | 'logic' | 'date' | 'aggregate' | 'group' | 'window'

export interface FnDoc {
  name: string
  category: FnCategory
  signature: string
  description: string
  example: string
  min: number
  max: number
}

/** Column-level function: argument columns, the row groups (each in ORDER BY order) and the row count. */
type Vec = (cols: Cell[][], groups: number[][], n: number) => Cell[]
interface FnImpl extends FnDoc {
  /** Aliases are callable but not listed in the documentation. */
  alias?: boolean
  /** Row-level function over evaluated arguments. */
  scalar?: (args: Cell[]) => Cell
  /** Lazy row-level function (IF, IFERROR): receives thunks. */
  lazy?: (args: (() => Cell)[]) => Cell
  /** Column-level function: aggregates, groups and windows. */
  vector?: Vec
}

const num = (c: Cell) => toNumber(c)
const str = (c: Cell) => (c === null ? '' : String(c))
const truthy = (c: Cell) =>
  c === true ||
  (typeof c === 'number' && c !== 0) ||
  (typeof c === 'string' && c.toUpperCase() === 'TRUE')
const nums = (vs: Cell[]) => vs.map(num).filter((n): n is number => n !== null)

function mapNum(f: (n: number) => number): (a: Cell[]) => Cell {
  return ([x]) => {
    const n = num(x ?? null)
    return n === null ? null : f(n)
  }
}

export const median = (ns: number[]): number | null => {
  if (!ns.length) return null
  const s = [...ns].sort((a, b) => a - b)
  const m = s.length >> 1
  return s.length % 2 ? at(s, m) : (at(s, m - 1) + at(s, m)) / 2
}

/** Compares two cells: numbers numerically, everything else as text. Nulls are not handled here. */
const cmp = (a: Cell, b: Cell): number => {
  const x = num(a)
  const y = num(b)
  if (x !== null && y !== null) return x - y
  return str(a).localeCompare(str(b))
}

function extreme(vs: Cell[], sign: 1 | -1): Cell {
  const present = vs.filter((v) => v !== null && v !== '')
  if (!present.length) return null
  if (present.every((v) => num(v) !== null)) {
    const n = nums(present)
    return sign > 0 ? Math.max(...n) : Math.min(...n)
  }
  return present.reduce((a, b) => (cmp(b, a) * sign > 0 ? b : a))
}

const average = (vs: Cell[]): Cell => {
  const n = nums(vs)
  return n.length ? n.reduce((a, b) => a + b, 0) / n.length : null
}

export const AGG: Record<string, (vs: Cell[]) => Cell> = {
  SUM: (vs) => nums(vs).reduce((a, b) => a + b, 0),
  AVERAGE: average,
  AVG: average,
  COUNT: (vs) => vs.filter((v) => v !== null && v !== '').length,
  COUNTD: (vs) => new Set(vs.filter((v) => v !== null).map(String)).size,
  MIN: (vs) => extreme(vs, -1),
  MAX: (vs) => extreme(vs, 1),
  MEDIAN: (vs) => median(nums(vs)),
}

/** One aggregate value per group, repeated on each row of the group. */
function aggregate(fn: (vs: Cell[]) => Cell): Vec {
  return (cols, groups, n) => {
    const col = cols[0] ?? []
    const out: Cell[] = new Array<Cell>(n).fill(null)
    for (const idx of groups) {
      const v = fn(idx.map((i) => col[i] ?? null))
      for (const i of idx) out[i] = v
    }
    return out
  }
}

/** Conditional aggregate: `valueFirst` functions aggregate the first column over rows meeting every other column. */
function conditional(fn: (vs: Cell[]) => Cell, valueFirst: boolean): Vec {
  return (cols, groups, n) => {
    const conds = valueFirst ? cols.slice(1) : cols
    const out: Cell[] = new Array<Cell>(n).fill(null)
    for (const idx of groups) {
      const rows = idx.filter((i) => conds.every((c) => c[i] === true))
      const v = fn(valueFirst ? rows.map((i) => cols[0]?.[i] ?? null) : rows.map(() => 1))
      for (const i of idx) out[i] = v
    }
    return out
  }
}

/** Applies `fn` to the values of each group in group order; results map back to the rows. */
function perGroup(fn: (values: Cell[], cols: Cell[][], idx: number[]) => Cell[]): Vec {
  return (cols, groups, n) => {
    const col = cols[0] ?? []
    const out: Cell[] = new Array<Cell>(n).fill(null)
    for (const idx of groups) {
      const r = fn(
        idx.map((i) => col[i] ?? null),
        cols,
        idx,
      )
      idx.forEach((row, j) => {
        out[row] = r[j] ?? null
      })
    }
    return out
  }
}

const doc = (
  name: string,
  category: FnCategory,
  signature: string,
  description: string,
  example: string,
  min: number,
  max = min,
): FnDoc => ({ name, category, signature, description, example, min, max })

const f = (d: FnDoc, impl: Partial<FnImpl>): FnImpl => ({ ...d, ...impl })

const dateParts = (c: Cell) => {
  const t = toTime(c)
  return t === null ? null : new Date(t)
}
const iso = (d: Date) => d.toISOString().slice(0, 10)

/** Readable range labels for ascending edges: "under 100", "100 to 500", "500 and over". */
export function edgeLabels(edges: number[]): string[] {
  const last = edges.length - 1
  return [
    `under ${at(edges, 0)}`,
    ...edges.slice(0, -1).map((e, i) => `${e} to ${at(edges, i + 1)}`),
    `${at(edges, last)} and over`,
  ]
}

/** Index of the bin a value falls in (0 to edges.length), bins closed on the left unless `rightClosed`. */
export function binIndex(x: number, edges: number[], rightClosed = false): number {
  let i = 0
  while (i < edges.length && (rightClosed ? x > at(edges, i) : x >= at(edges, i))) i++
  return i
}

/** Edges that split sorted values into `q` equal-count bins. */
export function quantileEdges(values: number[], q: number): number[] {
  const s = [...values].sort((a, b) => a - b)
  if (!s.length) return []
  return Array.from({ length: q - 1 }, (_, i) =>
    at(s, Math.min(s.length - 1, Math.floor(((i + 1) * s.length) / q))),
  )
}

const lagVec: Vec = perGroup((vs, cols) => {
  const k = Math.max(0, Math.floor(num(cols[1]?.[0] ?? null) ?? 1))
  return vs.map((_, j) => (j < k ? null : (vs[j - k] ?? null)))
})

const AGG_DOCS = [
  ['SUM', 'Add up the values.', 'SUM(revenue BY region)'],
  ['AVERAGE', 'Average of the values.', 'AVERAGE(revenue BY region)'],
  ['COUNTD', 'Count the distinct values.', 'COUNTD(customer BY region)'],
  ['MIN', 'Smallest value.', 'MIN(price BY region)'],
  ['MAX', 'Largest value.', 'MAX(price BY region)'],
  ['MEDIAN', 'Middle value.', 'MEDIAN(revenue BY region)'],
] as const

const IFS_DOCS = [
  ['SUMIFS', 'SUM', 'Sum the rows that meet every condition.', 'SUMIFS(revenue, status = "won")'],
  [
    'AVERAGEIFS',
    'AVERAGE',
    'Average of the rows that meet every condition.',
    'AVERAGEIFS(revenue, region = "EU")',
  ],
  [
    'MAXIFS',
    'MAX',
    'Largest value among the rows that meet every condition.',
    'MAXIFS(price, region = "EU")',
  ],
  [
    'MINIFS',
    'MIN',
    'Smallest value among the rows that meet every condition.',
    'MINIFS(price, region = "EU")',
  ],
] as const

export const FUNCTIONS: FnImpl[] = [
  // Aggregates: one value per group (the whole table without BY), repeated on each row.
  ...AGG_DOCS.map(([n, d, ex]) =>
    f(
      doc(
        n,
        'aggregate',
        `${n}(column [BY group, …])`,
        `${d} Add BY to get one value per group.`,
        ex,
        1,
      ),
      {
        vector: aggregate(at(AGG, n)),
      },
    ),
  ),
  f(
    doc(
      'AVG',
      'aggregate',
      'AVG(column [BY group, …])',
      'Same as AVERAGE.',
      'AVG(revenue BY region)',
      1,
    ),
    { alias: true, vector: aggregate(average) },
  ),
  f(
    doc(
      'COUNT',
      'aggregate',
      'COUNT([column] [BY group, …])',
      'Count the non-blank values. COUNT() counts rows.',
      'COUNT() or COUNT(customer BY region)',
      0,
      1,
    ),
    { vector: aggregate(at(AGG, 'COUNT')) },
  ),
  ...IFS_DOCS.map(([n, base, d, ex]) =>
    f(
      doc(
        n,
        'aggregate',
        `${n}(column, condition, … [BY group, …])`,
        `${d} Conditions are tests such as region = "EU".`,
        ex,
        2,
        40,
      ),
      { vector: conditional(at(AGG, base), true) },
    ),
  ),
  f(
    doc(
      'COUNTIFS',
      'aggregate',
      'COUNTIFS(condition, … [BY group, …])',
      'Count the rows that meet every condition.',
      'COUNTIFS(status = "won", region = "EU")',
      1,
      40,
    ),
    { vector: conditional(at(AGG, 'COUNT'), false) },
  ),
  f(
    doc(
      'SHARE',
      'group',
      'SHARE(column [BY group, …])',
      'Each row as a share of its group total (of the grand total without BY).',
      'SHARE(revenue BY region)',
      1,
    ),
    {
      vector: (cols, groups, n) => {
        const totals = aggregate(at(AGG, 'SUM'))(cols, groups, n)
        return (cols[0] ?? []).map((v, i) => {
          const a = num(v)
          const t = num(totals[i] ?? null)
          return a === null || !t ? null : a / t
        })
      },
    },
  ),
  f(
    doc(
      'RANK',
      'group',
      'RANK(column [BY group, …])',
      'Rank within the group, 1 is largest. Use RANK(...) <= 3 for top 3 per group.',
      'RANK(revenue BY region)',
      1,
    ),
    {
      vector: perGroup((vs) => {
        const ns = vs.map(num)
        return ns.map((n) => (n === null ? null : 1 + ns.filter((m) => m !== null && m > n).length))
      }),
    },
  ),
  f(
    doc(
      'QUANTILE_BUCKET',
      'group',
      'QUANTILE_BUCKET(column, count [BY group, …])',
      'Split the rows into equal-count bins, labelled Q1 to Qn (4 gives quartiles).',
      'QUANTILE_BUCKET(revenue, 4)',
      2,
    ),
    {
      vector: perGroup((vs, cols) => {
        const q = Math.max(2, Math.floor(num(cols[1]?.[0] ?? null) ?? 4))
        const ns = vs.map(num)
        const edges = quantileEdges(
          ns.filter((x): x is number => x !== null),
          q,
        )
        return ns.map((x) => (x === null ? null : `Q${binIndex(x, edges) + 1}`))
      }),
    },
  ),
  f(
    doc(
      'RUNNING_SUM',
      'window',
      'RUNNING_SUM(column [ORDER BY column, …] [BY group, …])',
      'Running total in the ORDER BY order (row order without it), restarting in each group.',
      'RUNNING_SUM(revenue ORDER BY month BY region)',
      1,
    ),
    {
      vector: perGroup((vs) => {
        let s = 0
        return vs.map((v) => (s += num(v) ?? 0))
      }),
    },
  ),
  f(
    doc(
      'MOVING_AVG',
      'window',
      'MOVING_AVG(column, window [ORDER BY column, …] [BY group, …])',
      'Average of the current and previous rows.',
      'MOVING_AVG(revenue, 3 ORDER BY month BY region)',
      2,
    ),
    {
      vector: perGroup((vs, cols) => {
        const w = Math.max(1, Math.floor(num(cols[1]?.[0] ?? null) ?? 1))
        return vs.map((_, j) => average(vs.slice(Math.max(0, j - w + 1), j + 1)))
      }),
    },
  ),
  f(
    doc(
      'LAG',
      'window',
      'LAG(column, [rows] [ORDER BY column, …] [BY group, …])',
      'Value of an earlier row (1 row back by default). Blank before the first row of a group.',
      'LAG(revenue, 1 ORDER BY month)',
      1,
      2,
    ),
    { vector: lagVec },
  ),
  f(
    doc(
      'PREVIOUS',
      'window',
      'PREVIOUS(column [ORDER BY column, …] [BY group, …])',
      'Same as LAG(column, 1).',
      'PREVIOUS(revenue ORDER BY month)',
      1,
      2,
    ),
    { alias: true, vector: lagVec },
  ),
  // Math
  f(doc('ABS', 'math', 'ABS(number)', 'Absolute value.', 'ABS([Change])', 1), {
    scalar: mapNum(Math.abs),
  }),
  f(
    doc(
      'ROUND',
      'math',
      'ROUND(number, [digits])',
      'Round to a number of decimals.',
      'ROUND([Price], 2)',
      1,
      2,
    ),
    {
      scalar: ([x, d]) => {
        const n = num(x ?? null)
        if (n === null) return null
        const m = 10 ** (num(d ?? 0) ?? 0)
        return Math.round(n * m) / m
      },
    },
  ),
  f(doc('FLOOR', 'math', 'FLOOR(number)', 'Round down.', 'FLOOR([Price])', 1), {
    scalar: mapNum(Math.floor),
  }),
  f(doc('CEILING', 'math', 'CEILING(number)', 'Round up.', 'CEILING([Price])', 1), {
    scalar: mapNum(Math.ceil),
  }),
  f(doc('SQRT', 'math', 'SQRT(number)', 'Square root.', 'SQRT([Area])', 1), {
    scalar: mapNum(Math.sqrt),
  }),
  f(doc('LN', 'math', 'LN(number)', 'Natural logarithm.', 'LN([Revenue])', 1), {
    scalar: mapNum(Math.log),
  }),
  f(doc('POWER', 'math', 'POWER(number, exponent)', 'Raise to a power.', 'POWER([Growth], 2)', 2), {
    scalar: ([a, b]) => {
      const x = num(a ?? null)
      const y = num(b ?? null)
      return x === null || y === null ? null : x ** y
    },
  }),
  f(doc('MOD', 'math', 'MOD(number, divisor)', 'Remainder after division.', 'MOD([Day], 7)', 2), {
    scalar: ([a, b]) => {
      const x = num(a ?? null)
      const y = num(b ?? null)
      if (x === null || y === null) return null
      if (y === 0) return null
      return x - y * Math.floor(x / y)
    },
  }),
  f(
    doc(
      'LEAST',
      'math',
      'LEAST(a, b, …)',
      'Smallest of several values in one row.',
      'LEAST([Price], 100)',
      2,
      20,
    ),
    {
      scalar: (a) => Math.min(...nums(a)),
    },
  ),
  f(
    doc(
      'GREATEST',
      'math',
      'GREATEST(a, b, …)',
      'Largest of several values in one row.',
      'GREATEST([Price], 0)',
      2,
      20,
    ),
    {
      scalar: (a) => Math.max(...nums(a)),
    },
  ),
  f(
    doc(
      'BUCKET',
      'math',
      'BUCKET(number, edge1, edge2, …)',
      'Group a number into ranges. BUCKET(revenue, 100, 500) gives "under 100", "100 to 500" and "500 and over".',
      'BUCKET(revenue, 100, 500)',
      2,
      40,
    ),
    {
      scalar: ([x, ...edges]) => {
        const n = num(x ?? null)
        const e = nums(edges).sort((p, q) => p - q)
        return n === null || !e.length ? null : at(edgeLabels(e), binIndex(n, e))
      },
    },
  ),
  // Logic
  f(
    doc(
      'IF',
      'logic',
      'IF(test, then, [else])',
      'Pick a value depending on a test.',
      'IF([Revenue] > 1000, "Big", "Small")',
      2,
      3,
    ),
    {
      lazy: ([t, a, b]) => (truthy(must(t)()) ? must(a)() : b ? b() : null),
    },
  ),
  f(
    doc(
      'IFS',
      'logic',
      'IFS(test1, value1, test2, value2, …)',
      'First matching test wins. Use TRUE as the last test for “otherwise”.',
      'IFS([Revenue] < 100, "Low", [Revenue] < 500, "Mid", TRUE, "High")',
      2,
      40,
    ),
    {
      lazy: (a) => {
        for (let i = 0; i + 1 < a.length; i += 2) if (truthy(at(a, i)())) return at(a, i + 1)()
        return null
      },
    },
  ),
  f(
    doc(
      'SWITCH',
      'logic',
      'SWITCH(value, match1, result1, …, [otherwise])',
      'Map exact values to results.',
      'SWITCH([Region], "N", "North", "S", "South", "Other")',
      3,
      40,
    ),
    {
      lazy: (a) => {
        const v = at(a, 0)()
        let i = 1
        for (; i + 1 < a.length; i += 2) if (at(a, i)() === v) return at(a, i + 1)()
        return i < a.length ? at(a, i)() : null
      },
    },
  ),
  f(
    doc('AND', 'logic', 'AND(a, b, …)', 'True when all are true.', 'AND([A] > 1, [B] < 5)', 2, 20),
    { scalar: (a) => a.every(truthy) },
  ),
  f(doc('OR', 'logic', 'OR(a, b, …)', 'True when any is true.', 'OR([A] > 1, [B] < 5)', 2, 20), {
    scalar: (a) => a.some(truthy),
  }),
  f(doc('NOT', 'logic', 'NOT(a)', 'Flip true and false.', 'NOT([Paid])', 1), {
    scalar: ([a]) => !truthy(a ?? null),
  }),
  f(
    doc(
      'IFERROR',
      'logic',
      'IFERROR(value, fallback)',
      'Use the fallback when the value is blank, such as after a division by zero.',
      'IFERROR([Cost] / [Units], 0)',
      2,
    ),
    {
      lazy: ([a, b]) => {
        try {
          const v = must(a)()
          return v === null || (typeof v === 'number' && !Number.isFinite(v)) ? must(b)() : v
        } catch {
          return must(b)()
        }
      },
    },
  ),
  f(
    doc(
      'COALESCE',
      'logic',
      'COALESCE(a, b, …)',
      'First value that is not blank.',
      'COALESCE([Nickname], [Name])',
      2,
      20,
    ),
    {
      scalar: (a) => a.find((v) => v !== null && v !== '') ?? null,
    },
  ),
  f(doc('ISBLANK', 'logic', 'ISBLANK(a)', 'True when the value is blank.', 'ISBLANK([Email])', 1), {
    scalar: ([a]) => a === null || a === '',
  }),
  f(
    doc(
      'BETWEEN',
      'logic',
      'BETWEEN(number, low, high)',
      'True when low ≤ number ≤ high.',
      'BETWEEN([Age], 18, 30)',
      3,
    ),
    {
      scalar: ([x, lo, hi]) => {
        const n = num(x ?? null)
        const a = num(lo ?? null)
        const b = num(hi ?? null)
        return n !== null && a !== null && b !== null && n >= a && n <= b
      },
    },
  ),
  // Text
  f(doc('UPPER', 'text', 'UPPER(text)', 'Upper case.', 'UPPER([Code])', 1), {
    scalar: ([a]) => str(a ?? null).toUpperCase(),
  }),
  f(doc('LOWER', 'text', 'LOWER(text)', 'Lower case.', 'LOWER([Email])', 1), {
    scalar: ([a]) => str(a ?? null).toLowerCase(),
  }),
  f(doc('TRIM', 'text', 'TRIM(text)', 'Remove spaces at both ends.', 'TRIM([Name])', 1), {
    scalar: ([a]) => str(a ?? null).trim(),
  }),
  f(doc('LEN', 'text', 'LEN(text)', 'Number of characters.', 'LEN([Name])', 1), {
    scalar: ([a]) => str(a ?? null).length,
  }),
  f(doc('LEFT', 'text', 'LEFT(text, count)', 'First characters.', 'LEFT([Code], 2)', 2), {
    scalar: ([a, n]) => str(a ?? null).slice(0, num(n ?? 0) ?? 0),
  }),
  f(doc('RIGHT', 'text', 'RIGHT(text, count)', 'Last characters.', 'RIGHT([Code], 2)', 2), {
    scalar: ([a, n]) => {
      const s = str(a ?? null)
      const k = num(n ?? 0) ?? 0
      return k <= 0 ? '' : s.slice(-k)
    },
  }),
  f(
    doc(
      'CONCAT',
      'text',
      'CONCAT(a, b, …)',
      'Join values into text. The & operator does the same.',
      'CONCAT([First], " ", [Last])',
      1,
      20,
    ),
    {
      scalar: (a) => a.map(str).join(''),
    },
  ),
  f(
    doc(
      'CONTAINS',
      'text',
      'CONTAINS(text, part)',
      'True when the text contains the part (case-insensitive).',
      'CONTAINS([Name], "inc")',
      2,
    ),
    {
      scalar: ([a, b]) =>
        str(a ?? null)
          .toLowerCase()
          .includes(str(b ?? null).toLowerCase()),
    },
  ),
  f(
    doc(
      'SUBSTITUTE',
      'text',
      'SUBSTITUTE(text, old, new)',
      'Replace text.',
      'SUBSTITUTE([Phone], "-", "")',
      3,
    ),
    {
      scalar: ([a, o, n]) =>
        str(a ?? null)
          .split(str(o ?? null))
          .join(str(n ?? null)),
    },
  ),
  f(doc('TEXT', 'text', 'TEXT(value)', 'Convert to text.', 'TEXT([Year])', 1), {
    scalar: ([a]) => (a === null ? null : String(a)),
  }),
  f(doc('VALUE', 'text', 'VALUE(text)', 'Convert text to a number.', 'VALUE([Amount])', 1), {
    scalar: ([a]) => num(a ?? null),
  }),
  // Dates
  f(doc('YEAR', 'date', 'YEAR(date)', 'Year of a date.', 'YEAR([Order date])', 1), {
    scalar: ([a]) => dateParts(a ?? null)?.getUTCFullYear() ?? null,
  }),
  f(doc('MONTH', 'date', 'MONTH(date)', 'Month 1 to 12.', 'MONTH([Order date])', 1), {
    scalar: ([a]) => {
      const d = dateParts(a ?? null)
      return d ? d.getUTCMonth() + 1 : null
    },
  }),
  f(doc('DAY', 'date', 'DAY(date)', 'Day of the month.', 'DAY([Order date])', 1), {
    scalar: ([a]) => dateParts(a ?? null)?.getUTCDate() ?? null,
  }),
  f(doc('QUARTER', 'date', 'QUARTER(date)', 'Quarter 1 to 4.', 'QUARTER([Order date])', 1), {
    scalar: ([a]) => {
      const d = dateParts(a ?? null)
      return d ? Math.floor(d.getUTCMonth() / 3) + 1 : null
    },
  }),
  f(
    doc(
      'MONTHSTART',
      'date',
      'MONTHSTART(date)',
      'First day of the month, handy for grouping by month.',
      'MONTHSTART([Order date])',
      1,
    ),
    {
      scalar: ([a]) => {
        const d = dateParts(a ?? null)
        return d ? iso(new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth(), 1))) : null
      },
    },
  ),
  f(
    doc(
      'DATEDIFF',
      'date',
      'DATEDIFF(start, end)',
      'Days between two dates.',
      'DATEDIFF([Ordered], [Shipped])',
      2,
    ),
    {
      scalar: ([a, b]) => {
        const x = toTime(a ?? null)
        const y = toTime(b ?? null)
        return x === null || y === null ? null : Math.round((y - x) / 86_400_000)
      },
    },
  ),
  f(doc('TODAY', 'date', 'TODAY()', 'Today’s date.', 'DATEDIFF([Ordered], TODAY())', 0), {
    scalar: () => iso(new Date()),
  }),
]

const BY_NAME = new Map(FUNCTIONS.map((fn) => [fn.name, fn]))

export const FUNCTION_DOCS: FnDoc[] = FUNCTIONS.filter((fn) => !fn.alias).map(
  ({ name, category, signature, description, example, min, max }) => ({
    name,
    category,
    signature,
    description,
    example,
    min,
    max,
  }),
)

/* ------------------------------------------------------------- evaluator */

export interface Scope {
  rowCount: number
  /** Column values by name; undefined for an unknown column. */
  column(name: string): Cell[] | undefined
  columnNames: string[]
}

export interface Compiled {
  /** One value per row. Cells that raise a formula error become null. */
  evaluate(): { values: Cell[]; errors: number; firstError?: string }
  references: string[]
}

/** The option closest to `name` (a likely typo fix), if any is near enough. */
export function closest(name: string, options: string[]): string | undefined {
  const lower = name.toLowerCase()
  let best: [number, string] | undefined
  for (const o of options) {
    const d = distance(lower, o.toLowerCase())
    if (d <= Math.max(2, Math.floor(o.length / 3)) && (!best || d < best[0])) best = [d, o]
  }
  return best?.[1]
}

function distance(a: string, b: string): number {
  const dp = Array.from({ length: a.length + 1 }, (_, i) => [
    i,
    ...new Array<number>(b.length).fill(0),
  ])
  for (let j = 1; j <= b.length; j++) at(dp, 0)[j] = j
  for (let i = 1; i <= a.length; i++)
    for (let j = 1; j <= b.length; j++)
      at(dp, i)[j] = Math.min(
        at(at(dp, i - 1), j) + 1,
        at(at(dp, i), j - 1) + 1,
        at(at(dp, i - 1), j - 1) + (a[i - 1] === b[j - 1] ? 0 : 1),
      )
  return at(at(dp, a.length), b.length)
}

/** Sort order for cells: nulls last, numbers numerically, otherwise as text. */
export function compareCells(a: Cell, b: Cell): number {
  if (a === null || b === null) return a === b ? 0 : a === null ? 1 : -1
  return cmp(a, b)
}

export function compile(source: string | Node, scope: Scope): Compiled {
  const ast = typeof source === 'string' ? parse(source) : source
  const n = scope.rowCount
  const refs = [...referencedColumns(ast)]

  function resolve(node: Extract<Node, { k: 'ref' }>): Cell[] {
    const exact = scope.column(node.name)
    if (exact) return exact
    const ci = scope.columnNames.find((c) => c.toLowerCase() === node.name.toLowerCase())
    if (ci) return must(scope.column(ci))
    const hint = closest(node.name, scope.columnNames)
    throw new FormulaError(
      `There is no column "${node.name}"${hint ? `. Did you mean [${hint}]?` : ''}`,
      node.pos,
      {
        code: 'unknown_column',
        suggestion: hint,
        end: node.pos + node.name.length + (node.bracketed ? 2 : 0),
      },
    )
  }

  const column = (f: (i: number) => Cell) => Array.from({ length: n }, (_, i) => f(i))

  // Compile to closures; column-level calls are computed once and memoised.
  function build(node: Node): (i: number) => Cell {
    switch (node.k) {
      case 'lit':
        return () => node.v
      case 'ref': {
        const col = resolve(node)
        return (i) => col[i] ?? null
      }
      case 'un': {
        const a = build(node.a)
        return (i) => {
          const v = a(i)
          if (node.op === 'NOT') return v === null ? null : !truthy(v)
          if (node.op === '+') return v
          const x = num(v)
          return x === null ? null : -x
        }
      }
      case 'bin': {
        const a = build(node.a)
        const b = build(node.b)
        const op = node.op
        return (i) => {
          const x = a(i)
          const y = b(i)
          if (op === 'AND' || op === 'OR') {
            // Three-valued logic: NULL AND false is false, NULL OR true is true.
            const p = x === null ? null : truthy(x)
            const q = y === null ? null : truthy(y)
            if (op === 'AND')
              return p === false || q === false ? false : p === null || q === null ? null : true
            return p === true || q === true ? true : p === null || q === null ? null : false
          }
          if (op === '&') return str(x) + str(y)
          if (x === null || y === null) return null
          if (op === '=' || op === '<>' || op === '!=') {
            const eq = x === y || (typeof x === typeof y && cmp(x, y) === 0)
            return op === '=' ? eq : !eq
          }
          if (op === '<' || op === '>' || op === '<=' || op === '>=') {
            const c = cmp(x, y)
            return op === '<' ? c < 0 : op === '>' ? c > 0 : op === '<=' ? c <= 0 : c >= 0
          }
          const p = num(x)
          const q = num(y)
          if (p === null || q === null) return null
          switch (op) {
            case '+':
              return p + q
            case '-':
              return p - q
            case '*':
              return p * q
            case '/':
              return q === 0 ? null : p / q
            default:
              return p ** q
          }
        }
      }
      case 'call': {
        const fn = BY_NAME.get(node.name)
        const end = node.pos + node.name.length
        if (!fn) {
          const hint = closest(node.name, [...BY_NAME.keys()])
          throw new FormulaError(
            `Unknown function ${node.name}${hint ? `. Did you mean ${hint}?` : ''}`,
            node.pos,
            { code: 'unknown_function', suggestion: hint, end },
          )
        }
        if (node.args.length < fn.min || node.args.length > fn.max)
          throw new FormulaError(
            `${fn.name} expects ${fn.min === fn.max ? fn.min : `${fn.min} to ${fn.max}`} argument(s). Usage: ${fn.signature}`,
            node.pos,
            { code: 'wrong_arg_count', end },
          )
        const args = node.args.map(build)
        const keys = node.by.map(build)
        const order = node.orderBy.map(build)
        if (!fn.vector) {
          if (keys.length || order.length)
            throw new FormulaError(
              `${fn.name} does not take BY or ORDER BY. Usage: ${fn.signature}`,
              node.pos,
              { code: 'syntax', end },
            )
          if (fn.lazy) return (i) => must(fn.lazy)(args.map((a) => () => a(i)))
          return (i) => must(fn.scalar)(args.map((a) => a(i)))
        }
        const vector = fn.vector
        let memo: Cell[] | undefined
        const compute = (): Cell[] => {
          const cols = args.length ? args.map(column) : [new Array<Cell>(n).fill(1)]
          const keyCols = keys.map(column)
          const orderCols = order.map(column)
          const byKey = new Map<string, number[]>()
          for (let i = 0; i < n; i++) {
            const k = keyCols.map((c) => String(c[i] ?? '')).join('\u0001')
            const g = byKey.get(k)
            if (g) g.push(i)
            else byKey.set(k, [i])
          }
          const groups = [...byKey.values()]
          if (orderCols.length)
            for (const g of groups)
              g.sort((x, y) => {
                for (const oc of orderCols) {
                  const d = compareCells(oc[x] ?? null, oc[y] ?? null)
                  if (d) return d
                }
                return x - y
              })
          return vector(cols, groups, n)
        }
        return (i) => (memo ??= compute())[i] ?? null
      }
    }
  }

  const root = build(ast)
  return {
    references: refs,
    evaluate() {
      const values: Cell[] = []
      let errors = 0
      let firstError: string | undefined
      for (let i = 0; i < n; i++) {
        try {
          const v = root(i)
          values.push(typeof v === 'number' && !Number.isFinite(v) ? null : v)
        } catch (e) {
          if (!(e instanceof FormulaError)) throw e
          errors++
          firstError ??= e.message
          values.push(null)
        }
      }
      return { values, errors, firstError }
    },
  }
}
