// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Dashboards as documents (ADR-0029): a pure conversion of a dashboard
 * definition into a document definition. The dashboard is never changed; the
 * caller creates a new document from the result. Question cards become
 * document queries (copied) and blocks on a canvas laid out from the card
 * grid, tabs become reports, and dashboard filters become prompts bound to the
 * queries whose model they map (ADR-0023). What has no clean equivalent is
 * listed in `skipped` and `unmapped` so the caller can say so.
 */

import type { Question } from '@/api/content'
import { isListOp, type DashboardFilter, type FilterType } from '@/components/dashboard/filters'
import type { DashboardDefinition } from '@/components/dashboard/model'

import {
  addBlock,
  autoAssign,
  emptyDocument,
  GRID,
  MAX_BLOCKS,
  MAX_NAME,
  MAX_QUERIES,
  MAX_REPORTS,
  moveBlock,
  nextId,
  resizeBlock,
  setText,
  type DocQuery,
  type DocumentDefinition,
  type DocumentReport,
} from './model'
import { MAX_PROMPT_LABEL, MAX_PROMPTS, type DocumentPrompt, type PromptValue } from './prompts'
import { queryObjects, questionBlockSpec, questionQuery } from './question'

/** Pixels per dashboard grid column and row, and the gutter between cards (all multiples of the canvas grid). */
export const COLUMN = 80
export const ROW = 40
export const GUTTER = GRID
export const MARGIN = 16
const TITLE_HEIGHT = 32
const MIN_BODY = 64
const NOTE_HEIGHT = 96

export type SkipReason =
  /** An input form or table card: writing to input tables has no block yet. */
  | 'input'
  /** SQL the caller may not author (needs `query.sql`, see ADR-0029). */
  | 'sql'
  /** The question is missing, unreadable or incomplete. */
  | 'question'
  /** The document would exceed its limit of queries or blocks. */
  | 'limit'

export interface SkippedCard {
  cardId: string
  /** The card's title, or the question's name. */
  title: string
  /** The tab (report) the card was on: its id and name. */
  tabId: string
  tab: string
  reason: SkipReason
}

export interface ConvertInput {
  dashboard: DashboardDefinition
  /** The questions of the question cards by id; undefined or absent when they could not be read. */
  questions: ReadonlyMap<string, Question | undefined>
  /** Whether the caller holds `query.sql`: without it SQL-backed cards are skipped. */
  canAuthorSql: boolean
  /** Text of a note block listing the skipped cards on a report; no note when absent. */
  note?: (skipped: readonly SkippedCard[]) => string
}

export interface Conversion {
  definition: DocumentDefinition
  skipped: SkippedCard[]
  /** Filters turned into prompts. */
  prompts: number
  /** Filters that no converted query could use (no mapping for its model, or no semantic card). */
  unmappedFilters: string[]
  /** What-if parameters: the document has no control for them, queries keep the question's own values. */
  unmappedParameters: string[]
}

const clip = (s: string, max: number) => s.trim().slice(0, max)
/** The first of the texts that is not blank, trimmed; empty when all are. */
const firstText = (...texts: (string | undefined)[]) => texts.find((x) => x?.trim())?.trim() ?? ''

/** A prompt's default from a filter's default, in the shape the prompt type and operator take; undefined when it does not fit. */
export function promptDefault(f: DashboardFilter): PromptValue | PromptValue[] | undefined {
  const parts: unknown[] = Array.isArray(f.default)
    ? (f.default as unknown[])
    : f.default === undefined || f.default === null || f.default === ''
      ? []
      : [f.default]
  const typed = parts.flatMap((p): PromptValue[] => {
    const v = coerce(f.type, p)
    return v === undefined ? [] : [v]
  })
  if (typed.length === 0 || typed.length !== parts.length) return undefined
  if (!isListOp(f.op)) return typed.length === 1 ? typed[0] : undefined
  if (f.op === 'between' && typed.length !== 2) return undefined
  return typed.slice(0, 1000)
}

function coerce(type: FilterType, raw: unknown): PromptValue | undefined {
  switch (type) {
    case 'number': {
      const n = typeof raw === 'number' ? raw : typeof raw === 'string' ? Number(raw.trim()) : NaN
      return Number.isFinite(n) && (typeof raw !== 'string' || raw.trim() !== '') ? n : undefined
    }
    case 'boolean':
      return typeof raw === 'boolean'
        ? raw
        : raw === 'true'
          ? true
          : raw === 'false'
            ? false
            : undefined
    case 'date':
      return typeof raw === 'string' && /^\d{4}-\d{2}-\d{2}/.test(raw) ? raw : undefined
    default:
      return typeof raw === 'string' && raw.length <= 1000 ? raw : undefined
  }
}

/** The dashboard filter as a prompt: optional (a dashboard filter may be left unset) and multi for list operators. */
export function filterPrompt(f: DashboardFilter, id: string): DocumentPrompt {
  const multi = f.type !== 'boolean' && isListOp(f.op)
  const fallback = promptDefault(f)
  const prompt: DocumentPrompt = {
    id,
    label: clip(f.label, MAX_PROMPT_LABEL) || id,
    type: f.type,
    optional: true,
  }
  if (multi) prompt.multi = true
  if (fallback !== undefined && Array.isArray(fallback) === multi) prompt.default = fallback
  return prompt
}

/** Converts a dashboard into a document definition. Pure: nothing is fetched or stored. */
export function dashboardToDocument(input: ConvertInput): Conversion {
  const { dashboard, questions, canAuthorSql } = input
  const skipped: SkippedCard[] = []
  const tabs = dashboard.tabs.slice(0, MAX_REPORTS)
  let doc: DocumentDefinition = {
    ...emptyDocument(),
    reports: (tabs.length > 0 ? tabs : [{ id: '', name: '' }]).map((t, i) => ({
      id: `r${String(i + 1)}`,
      name: clip(t.name, MAX_NAME) || `Report ${String(i + 1)}`,
      layout: 'canvas' as const,
      blocks: [],
    })),
  }
  const reportOf = new Map(tabs.map((t, i) => [t.id, `r${String(i + 1)}`]))
  const tabName = (id: string) => tabs.find((t) => t.id === id)?.name ?? ''

  // Filters become prompts only when a converted query uses them: decided after the queries exist.
  const filters = dashboard.filters ?? []
  const used = new Set<string>()
  const queryIds = new Map<string, string>() // question id -> document query id

  const cards = [...dashboard.cards].sort((a, b) => a.y - b.y || a.x - b.x)

  for (const card of cards) {
    const reportId = reportOf.get(card.tab) ?? (tabs.length === 0 ? 'r1' : undefined)
    const skip = (reason: SkipReason, title?: string) => {
      skipped.push({
        cardId: card.id,
        title: title ?? card.title ?? '',
        tabId: card.tab,
        tab: tabName(card.tab),
        reason,
      })
    }
    if (!reportId) continue
    const x = MARGIN + card.x * COLUMN
    const y = MARGIN + card.y * ROW
    const w = Math.max(card.w * COLUMN - GUTTER, 24)
    const h = Math.max(card.h * ROW - GUTTER, 24)
    const add = (
      spec: { type: 'table' | 'chart' | 'cell'; kind: string },
      at: { x: number; y: number },
      size: { w: number; h: number },
    ): string | undefined => {
      const r = addBlock(doc, reportId, spec, at)
      if (!r.id) return undefined
      doc = resizeBlock(
        moveBlock(r.definition, reportId, r.id, at.x, at.y),
        reportId,
        r.id,
        size.w,
        size.h,
      )
      return r.id
    }

    if (card.type === 'text') {
      const text = [card.title, card.markdown].filter((s) => s && s.trim() !== '').join('\n\n')
      const id = add({ type: 'cell', kind: 'blank' }, { x, y }, { w, h })
      if (id) doc = setText(doc, reportId, id, text)
      else skip('limit')
      continue
    }
    if (card.type !== 'question') {
      skip('input')
      continue
    }
    const question = card.questionId ? questions.get(card.questionId) : undefined
    const title = firstText(card.title, question?.name)
    const query = question && questionQuery(question.definition)
    if (!question || !query || !card.questionId) {
      skip('question', title)
      continue
    }
    if (query.kind === 'sql' && !canAuthorSql) {
      skip('sql', title)
      continue
    }

    // One document query per question, however many cards show it.
    let queryId = queryIds.get(card.questionId)
    if (!queryId) {
      if (doc.queries.length >= MAX_QUERIES) {
        skip('limit', title)
        continue
      }
      queryId = nextId(
        'q',
        doc.queries.map((q) => q.id),
      )
      const stored = withFilterPrompts(query, question, filters, used)
      doc = {
        ...doc,
        queries: [
          ...doc.queries,
          {
            id: queryId,
            name: clip(firstText(card.title, question.name), MAX_NAME) || queryId,
            query: { ...stored },
          },
        ],
      }
      queryIds.set(card.questionId, queryId)
    }

    const spec = questionBlockSpec(question.definition)
    const titled = title !== '' && h > TITLE_HEIGHT + MIN_BODY
    const top = titled ? TITLE_HEIGHT : 0
    const body = add(spec, { x, y: y + top }, { w, h: h - top })
    if (!body) {
      skip('limit', title)
      continue
    }
    if (query.kind === 'semantic') {
      doc = autoAssign(doc, reportId, body, queryId, queryObjects(query))
    }
    // A block that takes everything its query returns (SQL columns are only known when it runs).
    doc = withQueryId(doc, reportId, body, queryId)
    if (titled) {
      const heading = add({ type: 'cell', kind: 'blank' }, { x, y }, { w, h: TITLE_HEIGHT })
      if (heading) doc = setText(doc, reportId, heading, title)
    }
  }

  // Prompts: the filters that some converted query uses, numbered in dashboard order.
  const prompts: DocumentPrompt[] = []
  const promptIds = new Map<string, string>()
  for (const f of filters.slice(0, MAX_PROMPTS)) {
    if (!used.has(f.id)) continue
    const id = `p${String(prompts.length + 1)}`
    promptIds.set(f.id, id)
    prompts.push(filterPrompt(f, id))
  }
  doc = {
    ...doc,
    queries: doc.queries.map((q) => ({ ...q, query: resolvePrompts(q.query, promptIds) })),
  }
  if (prompts.length > 0) doc = { ...doc, prompts }

  // A visible note on each report that lost cards.
  if (input.note) {
    for (const report of doc.reports) {
      const lost = skipped.filter((s) => (reportOf.get(s.tabId) ?? 'r1') === report.id)
      if (lost.length === 0) continue
      const bottom = report.blocks.reduce((m, b) => Math.max(m, b.y + b.h), 0)
      const r = addBlock(
        doc,
        report.id,
        { type: 'cell', kind: 'blank' },
        { x: MARGIN, y: bottom + MARGIN },
      )
      if (!r.id) continue
      doc = resizeBlock(r.definition, report.id, r.id, 12 * COLUMN - GUTTER, NOTE_HEIGHT)
      doc = setText(doc, report.id, r.id, input.note(lost).slice(0, 2000))
    }
  }

  return {
    definition: capBlocks(doc),
    skipped,
    prompts: prompts.length,
    unmappedFilters: filters.filter((f) => !used.has(f.id)).map((f) => f.label),
    unmappedParameters: (dashboard.parameters ?? []).map((p) => p.label),
  }
}

const capBlocks = (d: DocumentDefinition): DocumentDefinition => ({
  ...d,
  reports: d.reports.map((r: DocumentReport) =>
    r.blocks.length > MAX_BLOCKS ? { ...r, blocks: r.blocks.slice(0, MAX_BLOCKS) } : r,
  ),
})

function withQueryId(d: DocumentDefinition, reportId: string, blockId: string, queryId: string) {
  return {
    ...d,
    reports: d.reports.map((r) =>
      r.id !== reportId
        ? r
        : {
            ...r,
            blocks: r.blocks.map((b) => (b.id === blockId && !b.queryId ? { ...b, queryId } : b)),
          },
    ),
  }
}

/**
 * The question's query with a prompt filter (`prompt` holds the dashboard
 * filter's id until the prompts are numbered) for every dashboard filter that
 * maps a field of the question's model. SQL queries get none.
 */
function withFilterPrompts(
  query: DocQuery,
  question: Question,
  filters: readonly DashboardFilter[],
  used: Set<string>,
): DocQuery {
  if (query.kind !== 'semantic') return query
  const modelId = question.definition.modelId
  const added = filters.flatMap((f) => {
    const mapping = modelId ? f.mappings.find((m) => m.modelId === modelId) : undefined
    if (!mapping) return []
    used.add(f.id)
    return [{ field: mapping.field, op: f.op, prompt: f.id }]
  })
  return added.length === 0 ? query : { ...query, filters: [...(query.filters ?? []), ...added] }
}

/** Replaces the dashboard filter ids in prompt filters with the numbered prompt ids; drops those with no prompt. */
function resolvePrompts(query: Record<string, unknown>, ids: ReadonlyMap<string, string>) {
  if (!Array.isArray(query.filters)) return query
  const filters = (query.filters as Record<string, unknown>[]).flatMap((f) => {
    if (typeof f.prompt !== 'string') return [f]
    const id = ids.get(f.prompt)
    return id ? [{ ...f, prompt: id }] : []
  })
  return { ...query, filters }
}
