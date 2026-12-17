// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  BookMarked,
  Clock,
  Database,
  Play,
  Plus,
  Sparkles,
  Square,
  Table2,
  Trash2,
} from 'lucide-react'
import { lazy, Suspense, useCallback, useMemo, useRef, useState, type ReactNode } from 'react'
import type { TFunction } from 'i18next'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ApiError } from '@/api/client'
import {
  type CatalogTable,
  type QueryHistoryEntry,
  type QueryResult,
  cancelSql,
  catalogQueryOptions,
  dataSourcesQueryOptions,
  queryHistoryKey,
  queryHistoryQueryOptions,
  runSql,
} from '@/api/sql'
import { QueryError } from '@/components/admin/common'
import { FormError } from '@/components/auth/fields'
import { EmptyState } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { formatSql } from '@/lib/sql-format'
import { type ParamType, type ParamValue, applyParams, findParams } from '@/lib/sql-params'
import { BUILT_IN_SNIPPETS, type Snippet, loadSnippets, saveSnippets } from '@/lib/sql-snippets'
import { Visualization } from '@/viz/Visualization'

import { FreshnessBadge } from './freshness-badge'
import { FreshnessRefresh } from './freshness-refresh'

// CodeMirror is large: it loads only when the SQL editor opens.
const SqlEditor = lazy(() => import('./sql-editor'))

type RunState =
  | { status: 'idle' }
  | { status: 'running'; queryId: string }
  | { status: 'done'; result: QueryResult; sql: string }
  | { status: 'cancelled' }
  | { status: 'failed'; error: unknown }

/** The SQL workbench: editor, variables, results and the schema, history and snippet panels. */
export interface SqlWorkbenchProps {
  /** Start from this statement and data source (the document editor's stored query). */
  initial?: { dataSourceId: string; sql: string }
  /** Called when the statement or data source changes. */
  onChange?: (value: { dataSourceId: string; sql: string }) => void
  /** Called with each finished run, so the caller can reuse the result. */
  onResult?: (result: QueryResult, sql: string, dataSourceId: string) => void
  /**
   * The caller declares the variables (a document's stored query): it renders
   * their controls here instead of the built-in fields, and `values` are what
   * a run uses.
   */
  variables?: { controls: ReactNode; values: Record<string, ParamValue> }
}

export function SqlWorkbench({ initial, onChange, onResult, variables }: SqlWorkbenchProps = {}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const sources = useQuery(dataSourcesQueryOptions)
  const [chosenId, setChosenId] = useState(initial?.dataSourceId ?? '')
  const dataSourceId = chosenId === '' ? (sources.data?.[0]?.id ?? '') : chosenId
  const kind = sources.data?.find((s) => s.id === dataSourceId)?.kind

  const catalog = useQuery({ ...catalogQueryOptions(dataSourceId), enabled: dataSourceId !== '' })
  const tables = useMemo<readonly CatalogTable[]>(() => catalog.data?.tables ?? [], [catalog.data])

  const [sql, setSqlRaw] = useState(initial?.sql ?? '')
  const setSql = useCallback(
    (next: string) => {
      setSqlRaw(next)
      onChange?.({ dataSourceId, sql: next })
    },
    [dataSourceId, onChange],
  )
  const [selected, setSelected] = useState('')
  const [params, setParams] = useState<Record<string, ParamValue>>({})
  const [run, setRun] = useState<RunState>({ status: 'idle' })
  const [paramError, setParamError] = useState<string>()
  const abort = useRef<AbortController | null>(null)

  const [snippets, setSnippets] = useState<Snippet[]>(loadSnippets)
  const text = selected.trim() === '' ? sql : selected
  const names = useMemo(() => findParams(text), [text])
  const running = run.status === 'running'

  const execute = useCallback(
    async (statement: string, values: Record<string, ParamValue>) => {
      if (!dataSourceId || statement.trim() === '') return
      const applied = applyParams(statement, values)
      if (!applied.ok) {
        setParamError(t(`sql.params.${applied.error}`, { name: applied.name }))
        return
      }
      setParamError(undefined)
      const queryId = crypto.randomUUID()
      const controller = new AbortController()
      abort.current = controller
      setRun({ status: 'running', queryId })
      try {
        const result = await runSql({
          dataSourceId,
          sql: applied.sql,
          queryId,
          signal: controller.signal,
        })
        setRun({ status: 'done', result, sql: applied.sql })
        onResult?.(result, applied.sql, dataSourceId)
      } catch (error) {
        if (controller.signal.aborted) setRun({ status: 'cancelled' })
        else setRun({ status: 'failed', error })
      } finally {
        abort.current = null
        void queryClient.invalidateQueries({ queryKey: queryHistoryKey })
      }
    },
    [dataSourceId, queryClient, t, onResult],
  )

  const runNow = () => {
    void execute(text, variables?.values ?? params)
  }

  const cancel = () => {
    if (run.status !== 'running') return
    abort.current?.abort()
    void cancelSql(run.queryId).catch(() => undefined)
  }

  const format = async () => {
    try {
      setSql(await formatSql(sql, kind))
    } catch {
      toast.error(t('sql.formatFailed'))
    }
  }

  const setParam = (name: string, patch: Partial<ParamValue>) => {
    setParams((current) => ({
      ...current,
      [name]: { type: 'text', value: '', ...current[name], ...patch },
    }))
  }

  const updateSnippets = (next: Snippet[]) => {
    setSnippets(next)
    saveSnippets(next)
  }

  if (sources.isPending) return <Skeleton className="h-96 w-full" />
  if (sources.isError) {
    return (
      <QueryError
        error={sources.error}
        icon={Database}
        title={t('sql.title')}
        permission="datasources.read"
      />
    )
  }
  if (sources.data.length === 0) {
    return (
      <EmptyState icon={Database} title={t('sql.noSourcesTitle')}>
        {t('sql.noSourcesBody')}
      </EmptyState>
    )
  }

  const selectionRun = selected.trim() !== ''

  return (
    <div className="grid gap-4 lg:grid-cols-[18rem_minmax(0,1fr)]">
      <aside aria-label={t('sql.sidePanel')} className="min-w-0">
        <div className="mb-3 grid gap-2">
          <Label htmlFor="sql-source">{t('sql.dataSource')}</Label>
          <NativeSelect
            id="sql-source"
            value={dataSourceId}
            onChange={(e) => {
              setChosenId(e.target.value)
              onChange?.({ dataSourceId: e.target.value, sql })
            }}
          >
            {sources.data.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name}
              </option>
            ))}
          </NativeSelect>
        </div>
        <Tabs defaultValue="schema">
          <TabsList className="w-full">
            <TabsTrigger value="schema">{t('sql.tabs.schema')}</TabsTrigger>
            <TabsTrigger value="history">{t('sql.tabs.history')}</TabsTrigger>
            <TabsTrigger value="snippets">{t('sql.tabs.snippets')}</TabsTrigger>
          </TabsList>
          <TabsContent value="schema">
            <SchemaPanel tables={tables} loading={catalog.isPending} failed={catalog.isError} />
          </TabsContent>
          <TabsContent value="history">
            <HistoryPanel
              dataSourceId={dataSourceId}
              onPick={(entry) => {
                setSql(entry.sql)
              }}
            />
          </TabsContent>
          <TabsContent value="snippets">
            <SnippetsPanel
              snippets={[...BUILT_IN_SNIPPETS, ...snippets]}
              canSave={sql.trim() !== ''}
              onPick={(s) => {
                setSql(s.sql)
              }}
              onSave={(name) => {
                updateSnippets([...snippets, { id: crypto.randomUUID(), name, sql }])
              }}
              onDelete={(id) => {
                updateSnippets(snippets.filter((s) => s.id !== id))
              }}
            />
          </TabsContent>
        </Tabs>
      </aside>

      <section aria-label={t('sql.workspace')} className="grid min-w-0 content-start gap-3">
        <div className="flex flex-wrap items-center gap-2">
          {running ? (
            <Button variant="destructive" onClick={cancel}>
              <Square aria-hidden="true" />
              {t('sql.cancel')}
            </Button>
          ) : (
            <Button onClick={runNow} disabled={text.trim() === ''}>
              <Play aria-hidden="true" />
              {selectionRun ? t('sql.runSelection') : t('sql.run')}
            </Button>
          )}
          <Button
            variant="outline"
            onClick={() => {
              void format()
            }}
            disabled={sql.trim() === '' || running}
          >
            <Sparkles aria-hidden="true" />
            {t('sql.format')}
          </Button>
          <span className="text-xs text-muted-foreground">{t('sql.shortcutHint')}</span>
        </div>

        <div className="h-64">
          <Suspense fallback={<Skeleton className="h-full w-full" />}>
            <SqlEditor
              value={sql}
              onChange={setSql}
              onSelectionChange={setSelected}
              onRun={runNow}
              kind={kind}
              tables={tables}
              ariaLabel={t('sql.editorLabel')}
              placeholder={t('sql.placeholder')}
            />
          </Suspense>
        </div>

        {variables?.controls}
        {!variables && names.length > 0 && (
          <fieldset className="grid gap-2 rounded-md border p-3">
            <legend className="px-1 text-sm font-medium">{t('sql.params.title')}</legend>
            <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
              {names.map((name) => {
                const param = params[name] ?? { type: 'text' as const, value: '' }
                return (
                  <div key={name} className="grid gap-1.5">
                    <Label htmlFor={`param-${name}`}>{name}</Label>
                    <div className="flex gap-2">
                      <NativeSelect
                        aria-label={t('sql.params.type', { name })}
                        className="w-28"
                        value={param.type}
                        onChange={(e) => {
                          setParam(name, { type: e.target.value as ParamType })
                        }}
                      >
                        <option value="text">{t('sql.params.text')}</option>
                        <option value="number">{t('sql.params.number')}</option>
                        <option value="date">{t('sql.params.date')}</option>
                      </NativeSelect>
                      <Input
                        id={`param-${name}`}
                        type={param.type === 'date' ? 'date' : 'text'}
                        inputMode={param.type === 'number' ? 'decimal' : undefined}
                        value={param.value}
                        onChange={(e) => {
                          setParam(name, { value: e.target.value })
                        }}
                      />
                    </div>
                  </div>
                )
              })}
            </div>
          </fieldset>
        )}
        {paramError && (
          <p
            role="alert"
            className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive"
          >
            {paramError}
          </p>
        )}

        <ResultPane run={run} />
      </section>
    </div>
  )
}

function ResultPane({ run }: { run: RunState }) {
  const { t } = useTranslation()
  if (run.status === 'idle') {
    return (
      <EmptyState icon={Table2} title={t('sql.resultEmptyTitle')}>
        {t('sql.resultEmptyBody')}
      </EmptyState>
    )
  }
  if (run.status === 'running') {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t('sql.running')}
      </p>
    )
  }
  if (run.status === 'cancelled') {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t('sql.cancelled')}
      </p>
    )
  }
  if (run.status === 'failed') return <FormError error={run.error} />

  const { result } = run
  return (
    <div className="grid gap-2">
      <p role="status" className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
        {t('sql.summary', { count: result.rowCount, ms: result.durationMs ?? 0 })}
        {result.cached && <Badge variant="secondary">{t('sql.cached')}</Badge>}
        <FreshnessBadge freshness={result.freshness} />
        <FreshnessRefresh
          freshness={result.freshness}
          className="min-h-11"
          label={t('documents.queryPanel.refreshExtract')}
        />
        {result.truncated && <Badge variant="outline">{t('sql.truncated')}</Badge>}
      </p>
      <div className="rounded-lg border bg-card p-3">
        <Visualization result={result} height={360} />
      </div>
    </div>
  )
}

function SchemaPanel({
  tables,
  loading,
  failed,
}: {
  tables: readonly CatalogTable[]
  loading: boolean
  failed: boolean
}) {
  const { t } = useTranslation()
  const [filter, setFilter] = useState('')
  if (loading) return <Skeleton className="mt-2 h-40 w-full" />
  if (failed) return <p className="mt-2 text-sm text-muted-foreground">{t('sql.schema.failed')}</p>
  if (tables.length === 0) {
    return <p className="mt-2 text-sm text-muted-foreground">{t('sql.schema.empty')}</p>
  }
  const q = filter.trim().toLowerCase()
  const shown = tables.filter((tb) => tb.name.toLowerCase().includes(q))
  return (
    <div className="mt-2 grid gap-2">
      <Input
        type="search"
        aria-label={t('sql.schema.filter')}
        placeholder={t('sql.schema.filter')}
        value={filter}
        onChange={(e) => {
          setFilter(e.target.value)
        }}
      />
      <ul className="max-h-96 overflow-auto text-sm">
        {shown.map((tb) => (
          <li key={tb.id}>
            <details>
              <summary className="cursor-pointer rounded px-1 py-1 hover:bg-accent">
                {tb.schema ? `${tb.schema}.` : ''}
                {tb.name}
              </summary>
              <ul className="mb-1 ml-4 border-l pl-2">
                {tb.columns.map((c) => (
                  <li key={c.id} className="flex justify-between gap-2 py-0.5 text-xs">
                    <span className="truncate">{c.name}</span>
                    <span className="shrink-0 text-muted-foreground">{c.type}</span>
                  </li>
                ))}
              </ul>
            </details>
          </li>
        ))}
      </ul>
    </div>
  )
}

function HistoryPanel({
  dataSourceId,
  onPick,
}: {
  dataSourceId: string
  onPick: (entry: QueryHistoryEntry) => void
}) {
  const { t } = useTranslation()
  const history = useQuery(queryHistoryQueryOptions(dataSourceId || undefined))
  if (history.isPending) return <Skeleton className="mt-2 h-40 w-full" />
  if (history.isError) {
    const forbidden = history.error instanceof ApiError && history.error.status === 403
    return (
      <p className="mt-2 text-sm text-muted-foreground">
        {forbidden ? t('sql.history.forbidden') : t('sql.history.failed')}
      </p>
    )
  }
  if (history.data.length === 0) {
    return <p className="mt-2 text-sm text-muted-foreground">{t('sql.history.empty')}</p>
  }
  return (
    <ul className="mt-2 max-h-96 overflow-auto text-sm">
      {history.data.map((entry) => (
        <li key={entry.id}>
          <button
            type="button"
            className="w-full rounded px-1 py-1.5 text-left hover:bg-accent"
            onClick={() => {
              onPick(entry)
            }}
          >
            <span className="line-clamp-2 font-mono text-xs break-all">{entry.sql}</span>
            <span className="mt-0.5 flex items-center gap-1 text-xs text-muted-foreground">
              <Clock aria-hidden="true" className="size-3" />
              {new Date(entry.startedAt).toLocaleString(defaultLocale())} ·{' '}
              {t(`sql.history.status.${entry.status}`)}
            </span>
          </button>
        </li>
      ))}
    </ul>
  )
}

function SnippetsPanel({
  snippets,
  canSave,
  onPick,
  onSave,
  onDelete,
}: {
  snippets: Snippet[]
  canSave: boolean
  onPick: (snippet: Snippet) => void
  onSave: (name: string) => void
  onDelete: (id: string) => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  return (
    <div className="mt-2 grid gap-3">
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          if (name.trim() && canSave) {
            onSave(name.trim())
            setName('')
          }
        }}
      >
        <Input
          aria-label={t('sql.snippets.name')}
          placeholder={t('sql.snippets.name')}
          value={name}
          onChange={(e) => {
            setName(e.target.value)
          }}
        />
        <Button type="submit" variant="outline" size="icon" disabled={!canSave || !name.trim()}>
          <Plus aria-hidden="true" />
          <span className="sr-only">{t('sql.snippets.save')}</span>
        </Button>
      </form>
      <ul className="max-h-80 overflow-auto text-sm">
        {snippets.map((s) => (
          <li key={s.id} className="flex items-center gap-1">
            <button
              type="button"
              className="flex min-w-0 flex-1 items-center gap-2 rounded px-1 py-1.5 text-left hover:bg-accent"
              onClick={() => {
                onPick(s)
              }}
            >
              <BookMarked aria-hidden="true" className="size-3.5 shrink-0" />
              <span className="truncate">{s.builtIn ? builtInName(s.id, t) : s.name}</span>
            </button>
            {!s.builtIn && (
              <Button
                variant="ghost"
                size="icon-sm"
                onClick={() => {
                  onDelete(s.id)
                }}
              >
                <Trash2 aria-hidden="true" />
                <span className="sr-only">{t('sql.snippets.delete', { name: s.name })}</span>
              </Button>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}

function builtInName(id: string, t: TFunction): string {
  switch (id) {
    case 'builtin-count':
      return t('sql.snippets.builtin.count')
    case 'builtin-group':
      return t('sql.snippets.builtin.group')
    default:
      return t('sql.snippets.builtin.recent')
  }
}
