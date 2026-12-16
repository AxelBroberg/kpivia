import { toNumber, toTime } from '@/viz/result'
import type { Cell } from '@/viz/types'
import { at, must } from '@/grid/util'

export class FormulaError extends Error {
  position?: number
  constructor(message: string, position?: number) {
    super(message)
    this.name = 'FormulaError'
    this.position = position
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
  | { k: 'ref'; name: string; pos: number }
  | { k: 'un'; op: string; a: Node; pos: number }
  | { k: 'bin'; op: string; a: Node; b: Node; pos: number }
  | { k: 'call'; name: string; args: Node[]; pos: number }

const PREC: Record<string, number> = {
  '=': 1,
  '<>': 1,
  '!=': 1,
  '<': 1,
  '>': 1,
  '<=': 1,
  '>=': 1,
  '&': 2,
  '+': 3,
  '-': 3,
  '*': 4,
  '/': 4,
  '^': 5,
}

export function parse(src: string): Node {
  const toks = tokenize(src.replace(/^\s*=/, ''))
  let p = 0
  const peek = () => at(toks, p)
  const next = () => at(toks, p++)
  const isOp = (v: string) => peek().t === 'op' && peek().v === v

  function expr(min: number): Node {
    let left = unary()
    for (;;) {
      const tk = peek()
      const prec = tk.t === 'op' ? PREC[tk.v] : undefined
      if (prec === undefined || prec < min) return left
      next()
      // ^ is right associative.
      const right = expr(tk.v === '^' ? prec : prec + 1)
      left = { k: 'bin', op: String(tk.v), a: left, b: right, pos: tk.pos }
    }
  }
  function unary(): Node {
    const tk = peek()
    if (tk.t === 'op' && (tk.v === '-' || tk.v === '+')) {
      next()
      return { k: 'un', op: tk.v, a: unary(), pos: tk.pos }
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
  function primary(): Node {
    const tk = next()
    switch (tk.t) {
      case 'num':
        return { k: 'lit', v: tk.v, pos: tk.pos }
      case 'str':
        return { k: 'lit', v: tk.v, pos: tk.pos }
      case 'ref':
        return { k: 'ref', name: tk.v, pos: tk.pos }
      case 'id': {
        const up = tk.v.toUpperCase()
        if (isOp('(')) {
          next()
          const args: Node[] = []
          if (!isOp(')')) {
            args.push(expr(1))
            while (isOp(',')) {
              next()
              args.push(expr(1))
            }
          }
          if (!isOp(')'))
            throw new FormulaError('Expected ")" to close the function call', peek().pos)
          next()
          return { k: 'call', name: up, args, pos: tk.pos }
        }
        if (up === 'TRUE' || up === 'FALSE') return { k: 'lit', v: up === 'TRUE', pos: tk.pos }
        if (up === 'NULL' || up === 'BLANK') return { k: 'lit', v: null, pos: tk.pos }
        // A bare word is a column reference: Revenue is the same as [Revenue].
        return { k: 'ref', name: tk.v, pos: tk.pos }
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
  } else if (node.k === 'call') node.args.forEach((a) => referencedColumns(a, out))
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

type Vec = (values: Cell[], keys: string[]) => Cell[]
interface FnImpl extends FnDoc {
  /** Row-level function over evaluated arguments. */
  scalar?: (args: Cell[]) => Cell
  /** Lazy row-level function (IF, IFERROR): receives thunks. */
  lazy?: (args: (() => Cell)[]) => Cell
  /** Column-level function: first argument is the vector, the rest are group keys. */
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

function agg(fn: (vs: Cell[]) => Cell): Vec {
  return (values, keys) => {
    const groups = new Map<string, Cell[]>()
    values.forEach((v, i) => {
      const k = keys[i] ?? ''
      const g = groups.get(k)
      if (g) g.push(v)
      else groups.set(k, [v])
    })
    const res = new Map<string, Cell>()
    for (const [k, g] of groups) res.set(k, fn(g))
    return values.map((_, i) => res.get(keys[i] ?? '') ?? null)
  }
}

export const median = (ns: number[]): number | null => {
  if (!ns.length) return null
  const s = [...ns].sort((a, b) => a - b)
  const m = s.length >> 1
  return s.length % 2 ? at(s, m) : (at(s, m - 1) + at(s, m)) / 2
}

export const AGG: Record<string, (vs: Cell[]) => Cell> = {
  SUM: (vs) => nums(vs).reduce((a, b) => a + b, 0),
  AVG: (vs) => {
    const n = nums(vs)
    return n.length ? n.reduce((a, b) => a + b, 0) / n.length : null
  },
  COUNT: (vs) => vs.filter((v) => v !== null && v !== '').length,
  COUNTD: (vs) => new Set(vs.filter((v) => v !== null).map(String)).size,
  MIN: (vs) => {
    const n = nums(vs)
    return n.length ? Math.min(...n) : null
  },
  MAX: (vs) => {
    const n = nums(vs)
    return n.length ? Math.max(...n) : null
  },
  MEDIAN: (vs) => median(nums(vs)),
}

/** Applies `fn` to the rows of each group, in row order. */
function perGroup(fn: (idx: number[], values: Cell[]) => Cell[]): Vec {
  return (values, keys) => {
    const groups = new Map<string, number[]>()
    values.forEach((_, i) => {
      const k = keys[i] ?? ''
      const g = groups.get(k)
      if (g) g.push(i)
      else groups.set(k, [i])
    })
    const out: Cell[] = new Array<Cell>(values.length).fill(null)
    for (const idx of groups.values()) {
      const r = fn(
        idx,
        idx.map((i) => at(values, i)),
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

export const FUNCTIONS: FnImpl[] = [
  // Aggregates: one value per group, repeated on each row.
  ...(
    [
      ['SUM', 'Add up the values.', 'SUM([Revenue])'],
      ['AVG', 'Average of the values.', 'AVG([Revenue], [Region])'],
      ['COUNT', 'Count the non-blank values.', 'COUNT([Order])'],
      ['COUNTD', 'Count the distinct values.', 'COUNTD([Customer])'],
      ['MIN', 'Smallest value.', 'MIN([Price])'],
      ['MAX', 'Largest value.', 'MAX([Price], [Region])'],
      ['MEDIAN', 'Middle value.', 'MEDIAN([Revenue])'],
    ] as const
  ).map(([n, d, ex]) =>
    f(
      doc(
        n,
        'aggregate',
        `${n}(column, [group column, …])`,
        `${d} Add group columns to get one value per group.`,
        ex,
        1,
        6,
      ),
      {
        vector: agg(at(AGG, n)),
      },
    ),
  ),
  f(
    doc(
      'SHARE',
      'group',
      'SHARE(column, [group column, …])',
      'Each row as a share of its group total (of the grand total without a group).',
      'SHARE([Revenue], [Region])',
      1,
      6,
    ),
    {
      vector: (values, keys) => {
        const totals = agg(must(AGG.SUM))(values, keys)
        return values.map((v, i) => {
          const a = num(v)
          const t = num(totals[i] ?? null)
          return a === null || !t ? null : a / t
        })
      },
    },
  ),
  f(
    doc(
      'GROUPAVG',
      'group',
      'GROUPAVG(column, group column, …)',
      'Average of the row’s group. Compare rows with it: [Revenue] < GROUPAVG([Revenue], [Region]).',
      'GROUPAVG([Revenue], [Region])',
      2,
      6,
    ),
    {
      vector: agg(must(AGG.AVG)),
    },
  ),
  f(
    doc(
      'RANK',
      'group',
      'RANK(column, [group column, …])',
      'Rank within the group, 1 is largest. Use RANK(...) <= 3 for top 3 per group.',
      'RANK([Revenue], [Region])',
      1,
      6,
    ),
    {
      vector: perGroup((_, vs) => {
        const ns = vs.map(num)
        return ns.map((n) => (n === null ? null : 1 + ns.filter((m) => m !== null && m > n).length))
      }),
    },
  ),
  f(
    doc(
      'RUNNING_SUM',
      'window',
      'RUNNING_SUM(column, [group column, …])',
      'Running total in row order, restarting in each group.',
      'RUNNING_SUM([Revenue])',
      1,
      6,
    ),
    {
      vector: perGroup((_, vs) => {
        let s = 0
        return vs.map((v) => (s += num(v) ?? 0))
      }),
    },
  ),
  f(
    doc(
      'MOVING_AVG',
      'window',
      'MOVING_AVG(column, window, [group column, …])',
      'Average of the current and previous rows.',
      'MOVING_AVG([Revenue], 3)',
      2,
      6,
    ),
    {
      vector: () => [], // evaluated specially: the second argument is the window size
    },
  ),
  f(
    doc(
      'PREVIOUS',
      'window',
      'PREVIOUS(column, [group column, …])',
      'Value of the previous row, restarting in each group. Blank on the first row.',
      'PREVIOUS([Revenue])',
      1,
      6,
    ),
    {
      vector: perGroup((_, vs) => vs.map((_, j) => (j === 0 ? null : (vs[j - 1] ?? null)))),
    },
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
      if (y === 0) throw new FormulaError('Division by zero')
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
      'Group a number into ranges, for example BUCKET([Revenue], 100, 500) gives "<100", "100–500", "500+".',
      'BUCKET([Revenue], 100, 500)',
      2,
      20,
    ),
    {
      scalar: ([x, ...edges]) =>
        bucketLabel(
          num(x ?? null),
          nums(edges).sort((a, b) => a - b),
        ),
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
      'Use the fallback when the value is an error, such as division by zero.',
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

export const FUNCTION_DOCS: FnDoc[] = FUNCTIONS.map(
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

export function bucketLabel(x: number | null, edges: number[]): Cell {
  if (x === null) return null
  const fmt = (n: number) => String(n)
  if (!edges.length) return null
  if (x < at(edges, 0)) return `<${fmt(at(edges, 0))}`
  for (let i = 1; i < edges.length; i++)
    if (x < at(edges, i)) return `${fmt(at(edges, i - 1))}–${fmt(at(edges, i))}`
  return `${fmt(at(edges, edges.length - 1))}+`
}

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

function closest(name: string, options: string[]): string | undefined {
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

const cmp = (a: Cell, b: Cell): number => {
  const x = num(a)
  const y = num(b)
  if (x !== null && y !== null && typeof a !== 'string' && typeof b !== 'string') return x - y
  if (x !== null && y !== null) return x - y
  return str(a).localeCompare(str(b))
}

export function compile(src: string, scope: Scope): Compiled {
  const ast = parse(src)
  const n = scope.rowCount
  const refs = [...referencedColumns(ast)]

  function resolve(name: string, pos: number): Cell[] {
    const exact = scope.column(name)
    if (exact) return exact
    const ci = scope.columnNames.find((c) => c.toLowerCase() === name.toLowerCase())
    if (ci) return must(scope.column(ci))
    const hint = closest(name, scope.columnNames)
    throw new FormulaError(
      `There is no column "${name}"${hint ? `. Did you mean [${hint}]?` : ''}`,
      pos,
    )
  }

  // Compile to closures; column-level calls are computed once and memoised.
  function build(node: Node): (i: number) => Cell {
    switch (node.k) {
      case 'lit':
        return () => node.v
      case 'ref': {
        const col = resolve(node.name, node.pos)
        return (i) => col[i] ?? null
      }
      case 'un': {
        const a = build(node.a)
        return (i) => {
          const v = a(i)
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
          if (op === '&') return str(x) + str(y)
          if (op === '=' || op === '<>' || op === '!=') {
            const eq =
              x === y || (x !== null && y !== null && cmp(x, y) === 0 && typeof x === typeof y)
            return op === '=' ? eq : !eq
          }
          if (op === '<' || op === '>' || op === '<=' || op === '>=') {
            if (x === null || y === null) return false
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
              if (q === 0) throw new FormulaError('Division by zero', node.pos)
              return p / q
            default:
              return p ** q
          }
        }
      }
      case 'call': {
        const fn = BY_NAME.get(node.name)
        if (!fn) {
          const hint = closest(node.name, [...BY_NAME.keys()])
          throw new FormulaError(
            `Unknown function ${node.name}${hint ? `. Did you mean ${hint}?` : ''}`,
            node.pos,
          )
        }
        if (node.args.length < fn.min || node.args.length > fn.max)
          throw new FormulaError(
            `${fn.name} expects ${fn.min === fn.max ? fn.min : `${fn.min} to ${fn.max}`} argument(s). Usage: ${fn.signature}`,
            node.pos,
          )
        const args = node.args.map(build)
        if (fn.vector) {
          let memo: Cell[] | undefined
          return (i) => {
            memo ??= computeVector(fn, args)
            return memo[i] ?? null
          }
        }
        if (fn.lazy) return (i) => must(fn.lazy)(args.map((a) => () => a(i)))
        return (i) => must(fn.scalar)(args.map((a) => a(i)))
      }
    }
  }

  function computeVector(fn: FnImpl, args: ((i: number) => Cell)[]): Cell[] {
    const col = (a: (i: number) => Cell) => Array.from({ length: n }, (_, i) => a(i))
    const values = col(at(args, 0))
    if (fn.name === 'MOVING_AVG') {
      const w = Math.max(1, num(at(args, 1)(0)) ?? 1)
      const keyCols = args.slice(2).map(col)
      const keys = values.map((_, i) => keyCols.map((k) => str(k[i] ?? null)).join('\u0001'))
      return perGroup((_, vs) =>
        vs.map((_, j) => {
          const win = nums(vs.slice(Math.max(0, j - w + 1), j + 1))
          return win.length ? win.reduce((a, b) => a + b, 0) / win.length : null
        }),
      )(values, keys)
    }
    const keyCols = args.slice(1).map(col)
    const keys = values.map((_, i) => keyCols.map((k) => str(k[i] ?? null)).join('\u0001'))
    return must(fn.vector)(values, keys)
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
