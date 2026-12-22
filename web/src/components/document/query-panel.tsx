// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQueryClient } from '@tanstack/react-query'
import {
  BookOpen,
  ChevronDown,
  Code2,
  Combine,
  Copy,
  Link2,
  Plus,
  SlidersHorizontal,
  TriangleAlert,
  Trash2,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { QueryResult as ApiResult } from '@/api/sql'
import { SqlWorkbench } from '@/components/explore/sql-workbench'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import type { QueryResult } from '@/viz/types'

import {
  addQuery,
  duplicateQuery,
  emptySemantic,
  emptySql,
  findQuery,
  MAX_QUERIES,
  parseQuery,
  removeQuery,
  renameQuery,
  semanticBody,
  setQuery,
  setRefreshOnOpen,
  type DocQuery,
  type DocumentDefinition,
  type SqlVariable,
  type StoredQuery,
} from './model'
import { brokenCombinations, canCombine } from './combine'
import { CombineDialog, CombineForm } from './combine-editor'
import { filterQueryChoices } from './filter-query-choices'
import { MergeDialog } from './merge-dialog'
import { QueryDesigner } from './query-designer'
import { appendPrompt } from './prompts'
import { questionQuery } from './question'
import { QuestionPicker } from './question-picker'
import { SqlVariablesPanel } from './sql-variables-panel'
import { previewParams, reconcileVariables } from './sql-variables'
import { resultKey } from './use-results'

/**
 * Larger touch targets for the shared Explore components inside the panel
 * (they stay compact on the Explore pages themselves).
 */
const TOUCH =
  '[&_button]:min-h-11 [&_button]:min-w-11 [&_select]:min-h-11 [&_input:not([type=checkbox])]:min-h-11 [&_label:has(input[type=checkbox])]:min-h-11 [&_input[type=checkbox]]:size-5 [&_summary]:min-h-11 [&_summary]:py-2'

interface QueryPanelProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  definition: DocumentDefinition
  queryId: string | undefined
  onSelect: (id: string | undefined) => void
  /** A structural edit (add, delete, duplicate, switch mode): one undo step. */
  onCommit: (d: DocumentDefinition) => void
  /** Typing in a query: changes the present state without extra undo steps. */
  onEdit: (fn: (d: DocumentDefinition) => DocumentDefinition) => void
}

/** The document's queries, edited with the Explore builder or SQL workbench. */
export function QueryPanel({
  open,
  onOpenChange,
  definition,
  queryId,
  onSelect,
  onCommit,
  onEdit,
}: QueryPanelProps) {
  const { t } = useTranslation()
  const selected = queryId ? findQuery(definition, queryId) : undefined
  const atMax = definition.queries.length >= MAX_QUERIES
  const [picking, setPicking] = useState(false)
  const [merging, setMerging] = useState(false)
  const [combining, setCombining] = useState(false)
  const broken = new Set(brokenCombinations(definition))
  const kindOf = (q: StoredQuery) => parseQuery(q.query)?.kind

  // Fall back to the first query when the selected one is gone or nothing is selected.
  useEffect(() => {
    if (open && !selected && definition.queries[0]) onSelect(definition.queries[0].id)
  }, [open, selected, definition.queries, onSelect])

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        showCloseButton={false}
        className={cn(
          'top-0 left-0 h-dvh w-dvw max-w-none translate-x-0 translate-y-0 grid-rows-[auto_auto_minmax(0,1fr)] gap-2 overflow-hidden rounded-none p-3 sm:max-w-none',
          'min-[1100px]:top-1/2 min-[1100px]:left-1/2 min-[1100px]:h-[96dvh] min-[1100px]:w-[98vw] min-[1100px]:-translate-x-1/2 min-[1100px]:-translate-y-1/2 min-[1100px]:rounded-lg',
        )}
      >
        <DialogHeader className="flex-row items-center gap-3 text-left">
          <DialogTitle className="shrink-0">{t('documents.queries.title')}</DialogTitle>
          <DialogDescription className="sr-only">{t('documents.editor.panels')}</DialogDescription>
          <nav
            aria-label={t('documents.queries.title')}
            className="flex min-w-0 flex-1 flex-wrap items-center gap-2"
          >
            <ul className="contents">
              {definition.queries.map((q) => (
                <li
                  key={q.id}
                  className={cn(
                    'flex items-center rounded-md border',
                    q.id === selected?.id
                      ? 'border-primary bg-primary/10 font-medium text-primary'
                      : 'hover:bg-accent',
                  )}
                >
                  <button
                    type="button"
                    aria-current={q.id === selected?.id ? 'true' : undefined}
                    onClick={() => {
                      onSelect(q.id)
                    }}
                    className="flex min-h-11 min-w-0 touch-manipulation items-center gap-2 rounded-md px-2 text-left text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                  >
                    {kindOf(q) === 'sql' ? (
                      <Code2 aria-hidden="true" className="size-4 shrink-0" />
                    ) : kindOf(q) === 'combine' ? (
                      <Combine aria-hidden="true" className="size-4 shrink-0" />
                    ) : (
                      <SlidersHorizontal aria-hidden="true" className="size-4 shrink-0" />
                    )}
                    <span className="max-w-48 truncate">{q.name}</span>
                    {broken.has(q.id) && (
                      <>
                        <TriangleAlert
                          aria-hidden="true"
                          className="size-4 shrink-0 text-destructive"
                        />
                        <span className="sr-only">{t('documents.combine.needsAttention')}</span>
                      </>
                    )}
                  </button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-11 shrink-0"
                    disabled={atMax}
                    aria-label={t('documents.queries.duplicate', { name: q.name })}
                    onClick={() => {
                      const r = duplicateQuery(definition, q.id)
                      onCommit(r.definition)
                      if (r.id) onSelect(r.id)
                    }}
                  >
                    <Copy aria-hidden="true" />
                  </Button>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-11 shrink-0"
                    aria-label={t('documents.queries.delete', { name: q.name })}
                    onClick={() => {
                      const next = removeQuery(definition, q.id)
                      onCommit(next)
                      if (q.id === selected?.id) onSelect(next.queries[0]?.id)
                    }}
                  >
                    <Trash2 aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <Button variant="ghost" className="min-h-11 text-primary">
                  <Plus aria-hidden="true" />
                  {t('documents.queries.new')}
                  <ChevronDown aria-hidden="true" />
                </Button>
              </DropdownMenuTrigger>
              <DropdownMenuContent align="start" className="w-72">
                <DropdownMenuItem
                  className="min-h-11"
                  disabled={atMax}
                  onSelect={() => {
                    const r = addQuery(definition)
                    onCommit(r.definition)
                    if (r.id) onSelect(r.id)
                  }}
                >
                  <Plus aria-hidden="true" />
                  {t('documents.queries.add')}
                </DropdownMenuItem>
                <DropdownMenuItem
                  className="min-h-11"
                  disabled={atMax}
                  onSelect={() => {
                    setPicking(true)
                  }}
                >
                  <BookOpen aria-hidden="true" />
                  {t('documents.queries.addQuestion')}
                </DropdownMenuItem>
                <DropdownMenuItem
                  className="min-h-11"
                  disabled={!canCombine(definition)}
                  onSelect={() => {
                    setCombining(true)
                  }}
                >
                  <Combine aria-hidden="true" />
                  {t('documents.combine.open')}
                </DropdownMenuItem>
                {!canCombine(definition) && (
                  <p className="px-2 pb-1 text-xs text-muted-foreground">
                    {t('documents.combine.none')}
                  </p>
                )}
                <DropdownMenuItem
                  className="min-h-11"
                  disabled={definition.queries.length < 2}
                  onSelect={() => {
                    setMerging(true)
                  }}
                >
                  <Link2 aria-hidden="true" />
                  {t('documents.merge.open')}
                </DropdownMenuItem>
                <p className="border-t px-2 py-1 text-xs text-muted-foreground">
                  {t('documents.queries.count', {
                    used: definition.queries.length,
                    max: MAX_QUERIES,
                  })}
                </p>
              </DropdownMenuContent>
            </DropdownMenu>
          </nav>
          <Button
            className="min-h-11 shrink-0"
            onClick={() => {
              onOpenChange(false)
            }}
          >
            {t('documents.queries.done')}
          </Button>
        </DialogHeader>
        <section
          aria-label={t('documents.merge.title')}
          className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground empty:hidden"
          data-testid="query-merged-dimensions"
        >
          {(definition.mergeKeys ?? []).length > 0 && (
            <>
              <h3 className="font-semibold tracking-wide uppercase">
                {t('documents.merge.title')}
              </h3>
              <ul className="contents">
                {(definition.mergeKeys ?? []).map((k) => (
                  <li key={k.name} className="flex items-center gap-1 text-sm">
                    <Link2 aria-hidden="true" className="size-4 shrink-0 text-primary" />
                    <span className="truncate">{k.name}</span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </section>
        <div className="min-h-0 min-w-0 overflow-y-auto">
          {selected ? (
            <QueryEditor
              key={selected.id}
              stored={selected}
              onCommit={(next) => {
                onCommit(next)
              }}
              definition={definition}
              onEdit={onEdit}
            />
          ) : (
            <div className="rounded-lg border border-dashed p-6 text-sm">
              <p className="font-medium">{t('documents.queries.empty')}</p>
              <p className="mt-1 text-muted-foreground">{t('documents.queries.emptyBody')}</p>
            </div>
          )}
        </div>
        {merging && (
          <MergeDialog
            definition={definition}
            onCommit={onCommit}
            onClose={() => {
              setMerging(false)
            }}
          />
        )}
        {combining && (
          <CombineDialog
            definition={definition}
            onCreate={(next, id) => {
              onCommit(next)
              onSelect(id)
            }}
            onClose={() => {
              setCombining(false)
            }}
          />
        )}
        {picking && (
          <QuestionPicker
            onClose={() => {
              setPicking(false)
            }}
            onPick={(question) => {
              const query = questionQuery(question.definition)
              if (!query) return
              // A copy: later edits to the document's query never reach the saved question.
              const r = addQuery(definition, question.name, query)
              onCommit(r.definition)
              if (r.id) onSelect(r.id)
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  )
}

function QueryEditor({
  stored,
  definition,
  onCommit,
  onEdit,
}: {
  stored: StoredQuery
  definition: DocumentDefinition
  onCommit: (d: DocumentDefinition) => void
  onEdit: (fn: (d: DocumentDefinition) => DocumentDefinition) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const query = parseQuery(stored.query) ?? emptySemantic()
  const [name, setName] = useState(stored.name)
  // The other mode keeps what was typed there, so switching back loses nothing.
  const drafts = useRef(new Map<string, DocQuery>())

  // Typing updates the present document, not the undo history.
  const latest = useRef(onEdit)
  useEffect(() => {
    latest.current = onEdit
  })
  const edit = useCallback(
    (next: DocQuery) => {
      latest.current((d) => setQuery(d, stored.id, next))
    },
    [stored.id],
  )

  const storedSql = useRef('')
  const storedVariables = useRef<SqlVariable[] | undefined>(undefined)
  useEffect(() => {
    storedSql.current = query.kind === 'sql' ? query.sql : ''
    storedVariables.current = query.kind === 'sql' ? query.variables : undefined
  })
  const prompts = definition.prompts ?? []
  // A statement opened with `{{names}}` that were never declared declares them now.
  const sqlText = query.kind === 'sql' ? query.sql : undefined
  useEffect(() => {
    if (sqlText === undefined) return
    const variables = reconcileVariables(sqlText, storedVariables.current)
    if (variables === storedVariables.current) return
    storedVariables.current = variables
    latest.current((d) => {
      const cur = parseQuery(findQuery(d, stored.id)?.query ?? {})
      if (cur?.kind !== 'sql') return d
      const { dataSourceId, sql } = cur
      return setQuery(d, stored.id, {
        kind: 'sql',
        dataSourceId,
        sql,
        ...(variables ? { variables } : {}),
      })
    })
  }, [sqlText, stored.id])

  const switchTo = (kind: DocQuery['kind']) => {
    if (kind === query.kind) return
    drafts.current.set(query.kind, query)
    const next = drafts.current.get(kind) ?? (kind === 'sql' ? emptySql() : emptySemantic())
    onCommit(setQuery(definition, stored.id, next))
  }

  const onSqlChange = useCallback(
    (v: { dataSourceId: string; sql: string }) => {
      // The declared variables follow the `{{names}}` the statement uses.
      const variables = reconcileVariables(v.sql, storedVariables.current)
      storedVariables.current = variables
      edit({ kind: 'sql', ...v, ...(variables ? { variables } : {}) })
    },
    [edit],
  )
  const onVariablesChange = (variables: SqlVariable[]) => {
    if (query.kind !== 'sql') return
    storedVariables.current = variables
    edit({ ...query, variables })
  }
  // A run in the panel also fills the cache the blocks read, so it is not run twice.
  const onSqlResult = useCallback(
    (result: ApiResult, sql: string, dataSourceId: string) => {
      queryClient.setQueryData(resultKey({ kind: 'sql', dataSourceId, sql }), result as QueryResult)
      if (sql === storedSql.current) {
        const variables = storedVariables.current
        edit({ kind: 'sql', dataSourceId, sql, ...(variables ? { variables } : {}) })
      }
    },
    [edit, queryClient],
  )

  return (
    <div
      className={cn(
        query.kind === 'sql' ? 'grid content-start gap-3' : 'flex h-full min-h-0 flex-col gap-2',
      )}
    >
      <div className="flex flex-wrap items-center gap-3">
        <div className="min-w-48 flex-1">
          <label htmlFor="query-name" className="sr-only">
            {t('documents.queries.name')}
          </label>
          <Input
            id="query-name"
            className="h-11 max-w-md"
            value={name}
            maxLength={200}
            onChange={(e) => {
              setName(e.target.value)
            }}
            onBlur={() => {
              if (name.trim() && name.trim() !== stored.name) {
                onCommit(renameQuery(definition, stored.id, name))
              } else setName(stored.name)
            }}
          />
        </div>
        {query.kind !== 'combine' && (
          <div
            role="group"
            aria-label={t('documents.queries.title')}
            className="flex rounded-md border p-0.5"
          >
            {(['semantic', 'sql'] as const).map((kind) => (
              <Button
                key={kind}
                variant={query.kind === kind ? 'default' : 'ghost'}
                className="min-h-11"
                aria-pressed={query.kind === kind}
                onClick={() => {
                  switchTo(kind)
                }}
              >
                {kind === 'sql' ? (
                  <Code2 aria-hidden="true" />
                ) : (
                  <SlidersHorizontal aria-hidden="true" />
                )}
                {t(kind === 'sql' ? 'documents.queries.modeSql' : 'documents.queries.modeBuilder')}
              </Button>
            ))}
          </div>
        )}
        <label className="flex min-h-11 items-center gap-3 text-sm">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={Boolean(stored.refreshOnOpen)}
            onChange={(e) => {
              onCommit(setRefreshOnOpen(definition, stored.id, e.target.checked))
            }}
          />
          {t('documents.queries.refreshOnOpen')}
        </label>
      </div>
      <div className={query.kind === 'sql' ? TOUCH : 'min-h-0 flex-1 overflow-y-auto'}>
        {query.kind === 'combine' ? (
          <div className="grid max-w-xl content-start gap-3">
            <CombineForm
              definition={definition}
              selfId={stored.id}
              value={{ op: query.op, left: query.left, right: query.right }}
              onChange={(next) => {
                edit({ kind: 'combine', ...next })
              }}
            />
            <p className="text-sm text-muted-foreground">{t('documents.combine.saveToRun')}</p>
            <p className="text-sm text-muted-foreground">{t('documents.combine.operandsHint')}</p>
          </div>
        ) : query.kind === 'sql' ? (
          <SqlWorkbench
            key={`${stored.id}:sql`}
            initial={{ dataSourceId: query.dataSourceId, sql: query.sql }}
            onChange={onSqlChange}
            onResult={onSqlResult}
            variables={{
              values: previewParams(query.variables, prompts),
              controls: (
                <SqlVariablesPanel
                  variables={query.variables ?? []}
                  prompts={prompts}
                  onChange={onVariablesChange}
                  onAddPrompt={(prompt) => {
                    onEdit((d) => appendPrompt(d, prompt))
                  }}
                />
              ),
            }}
          />
        ) : (
          <QueryDesigner
            key={`${stored.id}:semantic`}
            initial={semanticBody(query)}
            prompts={definition.prompts}
            onAddPrompt={(prompt) => {
              onEdit((d) => appendPrompt(d, prompt))
            }}
            queryChoices={filterQueryChoices(definition, stored.id)}
            onQueryChange={(q) => {
              edit({ kind: 'semantic', measures: [], dimensions: [], ...q })
            }}
          />
        )}
      </div>
    </div>
  )
}
