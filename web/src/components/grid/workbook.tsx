// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { keepPreviousData, useQuery } from '@tanstack/react-query'
import {
  Filter,
  FunctionSquare,
  Layers,
  ListOrdered,
  Redo2,
  Table2,
  Undo2,
  Braces,
} from 'lucide-react'
import { useEffect, useMemo, useReducer, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import type {
  GridBucketStep,
  GridEngine,
  GridQuery,
  PivotView,
  QuickCalc,
  StepDraft,
} from '@/grid/contract'
import { buildPivot } from '@/grid/engine'
import { formulaStep, hideStep } from '@/grid/steps'
import type { GridFormulaCheck, GridFormulaCheckRequest } from '@/api/grid'
import type { FnDoc, Scope } from '@/grid/formula'
import { historyReducer, initialHistory, newStepId } from '@/grid/history'
import { Button } from '@/components/ui/button'
import type { FormatOptions } from '@/viz/format'

import { ColumnFormatDialog } from './column-format-dialog'
import { ColumnMenu } from './column-menu'
import { FormulaBar } from './formula-bar'
import { GridTable } from './grid-table'
import { StepDialog, type DialogKind, type DialogRequest, type SubmitOptions } from './step-dialogs'
import { baseModelName } from '@/grid/dimension-name'
import { SaveDimensionDialog } from './save-dimension-dialog'
import { StepHistory } from './step-history'
import { at } from '@/grid/util'

interface Props {
  engine: GridEngine
  base: GridQuery['base']
  /** Server function library; the built-in set is used when absent. */
  docs?: readonly FnDoc[]
  /** A saved analysis to start from: its steps, ordering and totals. */
  initial?: GridQuery
  /** Called with the current query whenever it changes, so the page can save it. */
  onQueryChange?: (query: GridQuery) => void
  /** Server formula check (columns in scope are added here). */
  checkFormula?: (req: GridFormulaCheckRequest, signal: AbortSignal) => Promise<GridFormulaCheck>
  /** Pivot as a server step (set with the server engine). */
  serverPivot?: boolean
  /** The engine can return the compiled SQL (server engine). */
  explainable?: boolean
}

const PAGE_SIZE = 1000

export function Workbook({
  engine,
  base,
  initial,
  onQueryChange,
  docs,
  checkFormula,
  serverPivot,
  explainable,
}: Props) {
  const { t } = useTranslation()
  const [history, dispatch] = useReducer(historyReducer, {
    ...initialHistory,
    steps: initial?.steps ?? [],
  })
  const [dialog, setDialog] = useState<DialogRequest | null>(null)
  const [showSteps, setShowSteps] = useState(true)
  const [sort, setSort] = useState<{ column: string; desc: boolean } | null>(
    initial?.sort?.[0] ? { column: initial.sort[0].column, desc: !!initial.sort[0].desc } : null,
  )
  const [totals, setTotals] = useState(initial?.totals ?? false)
  const [formats, setFormats] = useState(
    () => (initial?.formats ?? {}) as Record<string, FormatOptions>,
  )
  const [formatting, setFormatting] = useState<string | null>(null)
  const [pivot, setPivot] = useState<PivotView | null>(null)
  const [savingGroup, setSavingGroup] = useState<GridBucketStep | null>(null)
  const baseModel = explainable ? baseModelName(base) : undefined

  // The saved/shared query has no page or explain flag; they only shape what is fetched.
  const gridQuery: GridQuery = {
    base,
    steps: history.steps,
    sort: sort ? [sort] : undefined,
    offset: 0,
    totals,
    ...(Object.keys(formats).length > 0 ? { formats: formats as GridQuery['formats'] } : {}),
    explain: false,
  }
  const [showSql, setShowSql] = useState(false)
  const shapeKey = useMemo(() => ({}), [base, history.steps, sort, totals]) // eslint-disable-line react-hooks/exhaustive-deps
  const [pageState, setPageState] = useState({ key: shapeKey, page: 0 })
  const page = pageState.key === shapeKey ? pageState.page : 0
  const runQuery: GridQuery = {
    ...gridQuery,
    offset: page * PAGE_SIZE,
    limit: PAGE_SIZE,
    explain: showSql,
  }

  useEffect(() => {
    onQueryChange?.(gridQuery)
    // gridQuery is rebuilt each render; its parts are the dependencies.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [base, history.steps, sort, totals, formats])

  const query = useQuery({
    queryKey: ['grid', base, history.steps, sort, totals, page, showSql],
    queryFn: ({ signal }) => engine.run(runQuery, signal),
    placeholderData: keepPreviousData,
    staleTime: Infinity,
  })
  // With the server engine an edit is first answered from a sample, so the
  // grid reacts at once, and the exact result replaces it when it arrives. A
  // query that a newer edit supersedes is aborted through its signal, and the
  // server cancels the statement at the source (#151).
  const preview = useQuery({
    queryKey: ['grid', 'preview', base, history.steps, sort, totals],
    queryFn: ({ signal }) => engine.run({ ...runQuery, offset: 0, preview: true }, signal),
    enabled: !!serverPivot && page === 0,
    placeholderData: keepPreviousData,
    staleTime: Infinity,
  })
  const exactReady = !!query.data && !query.isPlaceholderData
  const showPreview = !exactReady && !!preview.data && !preview.isPlaceholderData
  const data = showPreview ? preview.data : query.data
  const approximate = showPreview && !!data?.approximate
  const result = data?.result

  const scope = useMemo<Scope | null>(() => {
    if (!result) return null
    return {
      rowCount: result.rowCount,
      columnNames: result.columns.map((c) => c.name),
      column: (n) => {
        const i = result.columns.findIndex((c) => c.name === n)
        return i < 0 ? undefined : result.data[i]
      },
    }
  }, [result])

  const failed = data?.steps.find((st) => st.status === 'error')
  const error = failed ? { stepId: failed.id, message: failed.error?.message ?? '' } : undefined
  const shown = useMemo(
    () => (result && pivot ? buildPivot(result, pivot) : result),
    [result, pivot],
  )

  const add = (steps: StepDraft[], editingId?: string, opts?: SubmitOptions) => {
    if (opts?.totals !== undefined) setTotals(opts.totals)
    if (opts?.pivot) setPivot(opts.pivot)
    if (editingId && steps[0]) dispatch({ type: 'update', id: editingId, step: steps[0] })
    else if (steps.length) dispatch({ type: 'add', steps, ids: steps.map(() => newStepId()) })
  }

  const openDialog = (kind: DialogKind, column?: string) => {
    setDialog({ kind, column })
  }

  const tools: { kind: Exclude<DialogKind, 'quick' | 'group'>; icon: typeof Filter }[] = [
    { kind: 'filter', icon: Filter },
    { kind: 'summarize', icon: Table2 },
    { kind: 'bucket', icon: Layers },
    { kind: 'topn', icon: ListOrdered },
    { kind: 'pivot', icon: FunctionSquare },
  ]

  const onKeyDown = (e: React.KeyboardEvent) => {
    const target = e.target as HTMLElement
    if (
      target.closest('input, textarea, select') ||
      !(e.ctrlKey || e.metaKey) ||
      e.key.toLowerCase() !== 'z'
    )
      return
    e.preventDefault()
    dispatch({ type: e.shiftKey ? 'redo' : 'undo' })
  }

  return (
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions -- shortcut scope only; every action also has a button
    <div className="space-y-4" onKeyDown={onKeyDown}>
      <div
        role="toolbar"
        aria-label={t('grid.toolbarLabel')}
        className="flex flex-wrap items-center gap-2"
      >
        {tools.map(({ kind, icon: Icon }) => (
          <Button
            key={kind}
            variant="outline"
            size="sm"
            onClick={() => {
              openDialog(kind)
            }}
          >
            <Icon aria-hidden="true" />
            {t(`grid.tool.${kind}`)}
          </Button>
        ))}
        <span className="mx-1 h-5 w-px bg-border" aria-hidden="true" />
        <Button
          variant="ghost"
          size="sm"
          disabled={!history.past.length}
          onClick={() => {
            dispatch({ type: 'undo' })
          }}
        >
          <Undo2 aria-hidden="true" />
          {t('grid.undo')}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={!history.future.length}
          onClick={() => {
            dispatch({ type: 'redo' })
          }}
        >
          <Redo2 aria-hidden="true" />
          {t('grid.redo')}
        </Button>
        <div className="ml-auto flex gap-2">
          <Button
            variant="ghost"
            size="sm"
            onClick={() => {
              void (navigator.clipboard as Clipboard | undefined)?.writeText(
                JSON.stringify(gridQuery, null, 2),
              )
              toast.success(t('grid.copiedJson'))
            }}
          >
            <Braces aria-hidden="true" />
            {t('grid.copyJson')}
          </Button>
          <Button
            variant="outline"
            size="sm"
            aria-pressed={showSteps}
            onClick={() => {
              setShowSteps((s) => !s)
            }}
          >
            {t('grid.stepsToggle')} ({history.steps.length})
          </Button>
        </div>
      </div>

      {scope && (
        <FormulaBar
          scope={scope}
          docs={docs}
          check={
            checkFormula && result
              ? (expression, signal) =>
                  checkFormula(
                    {
                      expression,
                      context: 'row',
                      columns: result.columns.map((c) => ({ name: c.name, type: c.type })),
                    },
                    signal,
                  )
              : undefined
          }
          onAdd={(name, formula) => {
            add([formulaStep(name, formula)])
          }}
        />
      )}

      <div className="flex flex-col gap-4 lg:flex-row">
        <div className="min-w-0 flex-1" aria-busy={query.isFetching}>
          {result && (
            <>
              <GridTable
                result={shown ?? result}
                pivot={data.pivot}
                formats={formats}
                columnMenu={(c, trigger) => {
                  if (pivot) return trigger
                  const col = at(result.columns, c)
                  return (
                    <ColumnMenu
                      column={col}
                      trigger={trigger}
                      onSort={(dir) => {
                        setSort({ column: col.name, desc: dir === 'desc' })
                      }}
                      onDialog={(kind) => {
                        openDialog(kind, col.name)
                      }}
                      onQuick={(calc: QuickCalc) => {
                        setDialog({ kind: 'quick', column: col.name, quick: calc })
                      }}
                      onFormat={() => {
                        setFormatting(col.name)
                      }}
                      onHide={() => {
                        add([
                          hideStep(
                            result.columns.map((c) => c.name),
                            col.name,
                          ),
                        ])
                      }}
                    />
                  )
                }}
              />
              {approximate && (
                <p role="status" className="text-xs text-muted-foreground">
                  {t('grid.preview')}
                </p>
              )}
              {!approximate && data.servedFrom === 'extract' && (
                <p className="text-xs text-muted-foreground">{t('grid.servedFromExtract')}</p>
              )}
              {data.warnings?.length ? (
                <ul aria-label={t('grid.costWarnings')} className="space-y-0.5 text-xs">
                  {data.warnings.map((w) => (
                    <li
                      key={`${w.stepId}-${w.code}`}
                      className="text-amber-700 dark:text-amber-400"
                    >
                      {w.message}
                    </li>
                  ))}
                </ul>
              ) : null}
              <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                <p role="status">
                  {data.totalRows !== undefined && data.totalRows > result.rowCount
                    ? t('grid.page.range', {
                        from: page * PAGE_SIZE + 1,
                        to: page * PAGE_SIZE + result.rowCount,
                        count: data.totalRows,
                      })
                    : t('grid.rows', { count: result.rowCount })}
                </p>
                {(page > 0 || (data.totalRows ?? 0) > (page + 1) * PAGE_SIZE) && (
                  <>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={page === 0}
                      onClick={() => {
                        setPageState({ key: shapeKey, page: page - 1 })
                      }}
                    >
                      {t('grid.page.prev')}
                    </Button>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      disabled={(data.totalRows ?? 0) <= (page + 1) * PAGE_SIZE}
                      onClick={() => {
                        setPageState({ key: shapeKey, page: page + 1 })
                      }}
                    >
                      {t('grid.page.next')}
                    </Button>
                  </>
                )}
                {explainable && (
                  <Button
                    type="button"
                    variant="ghost"
                    size="sm"
                    aria-expanded={showSql}
                    onClick={() => {
                      setShowSql((v) => !v)
                    }}
                  >
                    {showSql ? t('grid.sql.hide') : t('grid.sql.show')}
                  </Button>
                )}
              </div>
              {showSql && data.plan && (
                <section
                  aria-label={t('grid.sql.title')}
                  className="space-y-1 rounded-md border p-2"
                >
                  <p className="text-xs text-muted-foreground">
                    {t('grid.sql.ran', { where: data.plan.execution })}
                  </p>
                  {data.plan.sql && (
                    <pre className="max-h-48 overflow-auto text-xs whitespace-pre-wrap">
                      <code>{data.plan.sql}</code>
                    </pre>
                  )}
                  {data.plan.fallbackSteps?.map((f) => (
                    <p key={f.id} className="text-xs text-muted-foreground">
                      {f.id}: {f.reason}
                    </p>
                  ))}
                </section>
              )}
              {!!data.pivot?.truncatedColumns && (
                <p className="text-xs text-muted-foreground" role="status">
                  {t('grid.pivotTruncated', { count: data.pivot.truncatedColumns })}
                </p>
              )}
            </>
          )}
        </div>
        {showSteps && (
          <div className="w-full shrink-0 lg:w-80">
            <StepHistory
              steps={history.steps}
              error={error}
              pivot={!!pivot}
              onEditPivot={() => {
                setDialog({ kind: 'pivot', pivot: pivot ?? undefined })
              }}
              onRemovePivot={() => {
                setPivot(null)
              }}
              onEdit={(s) => {
                const kind: DialogKind =
                  s.op === 'group'
                    ? 'summarize'
                    : s.op === 'bucket'
                      ? s.bucket?.method === 'values'
                        ? 'group'
                        : 'bucket'
                      : s.op === 'topN'
                        ? 'topn'
                        : s.op === 'pivot'
                          ? 'pivot'
                          : 'filter'
                setDialog({ kind, editing: { id: s.id, step: s } })
              }}
              onRemove={(id) => {
                dispatch({ type: 'remove', id })
              }}
              onToggle={(id) => {
                dispatch({ type: 'toggle', id })
              }}
              onSaveDimension={
                baseModel
                  ? (s) => {
                      if (s.bucket) setSavingGroup(s.bucket)
                    }
                  : undefined
              }
              onMove={(id, by) => {
                dispatch({ type: 'move', id, by })
              }}
            />
          </div>
        )}
      </div>

      {savingGroup && baseModel && (
        <SaveDimensionDialog
          bucket={savingGroup}
          model={baseModel}
          onClose={() => {
            setSavingGroup(null)
          }}
        />
      )}

      {result && formatting && (
        <ColumnFormatDialog
          result={result}
          column={formatting}
          value={formats[formatting]}
          onClose={() => {
            setFormatting(null)
          }}
          onChange={(next) => {
            setFormats((f) => {
              const rest = Object.fromEntries(Object.entries(f).filter(([k]) => k !== formatting))
              return next ? { ...rest, [formatting]: next } : rest
            })
          }}
        />
      )}

      {result && (
        <StepDialog
          request={dialog}
          result={result}
          onClose={() => {
            setDialog(null)
          }}
          onSubmit={add}
          serverPivot={serverPivot}
        />
      )}
    </div>
  )
}
