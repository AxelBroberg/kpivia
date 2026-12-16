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
import { useMemo, useReducer, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import type { GridEngine, GridSource, GridStep, GridStepBody, QuickCalc } from '@/grid/contract'
import type { Scope } from '@/grid/formula'
import { historyReducer, initialHistory, newStepId } from '@/grid/history'
import { Button } from '@/components/ui/button'

import { ColumnMenu } from './column-menu'
import { FormulaBar } from './formula-bar'
import { GridTable } from './grid-table'
import { StepDialog, type DialogKind, type DialogRequest } from './step-dialogs'
import { StepHistory } from './step-history'
import { at } from '@/grid/util'

interface Props {
  engine: GridEngine
  source: GridSource
}

export function Workbook({ engine, source }: Props) {
  const { t } = useTranslation()
  const [history, dispatch] = useReducer(historyReducer, initialHistory)
  const [dialog, setDialog] = useState<DialogRequest | null>(null)
  const [showSteps, setShowSteps] = useState(true)

  const query = useQuery({
    queryKey: ['grid', source, history.steps],
    queryFn: ({ signal }) => engine.run({ source, steps: history.steps }, signal),
    placeholderData: keepPreviousData,
    staleTime: Infinity,
  })
  const data = query.data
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

  const add = (steps: GridStepBody[], editingId?: string) => {
    if (editingId && steps[0]) dispatch({ type: 'update', id: editingId, step: steps[0] })
    else if (steps.length === 1) dispatch({ type: 'add', id: newStepId(), step: at(steps, 0) })
    else {
      // Several steps from one dialog (for example group, then sum) go in together.
      dispatch({
        type: 'reset',
        steps: [
          ...history.steps,
          ...steps.map((s): GridStep => ({ ...s, id: newStepId(), enabled: true })),
        ],
      })
    }
  }

  const openDialog = (kind: DialogKind, column?: string) => {
    setDialog({ kind, column })
  }

  const tools: { kind: DialogKind; icon: typeof Filter }[] = [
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
            {t(`grid.tool.${kind === 'group' ? 'bucket' : kind}`)}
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
                JSON.stringify({ source, steps: history.steps }, null, 2),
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
          onAdd={(name, formula) => {
            add([{ kind: 'formula', name, formula }])
          }}
        />
      )}

      <div className="flex flex-col gap-4 lg:flex-row">
        <div className="min-w-0 flex-1" aria-busy={query.isFetching}>
          {result && (
            <>
              <GridTable
                result={result}
                columnMenu={(c, trigger) => {
                  const col = at(result.columns, c)
                  return (
                    <ColumnMenu
                      column={col}
                      trigger={trigger}
                      onSort={(dir) => {
                        add([{ kind: 'sort', column: col.name, dir }])
                      }}
                      onDialog={(kind) => {
                        openDialog(kind, col.name)
                      }}
                      onQuick={(calc: QuickCalc) => {
                        add([
                          {
                            kind: 'quick',
                            calc,
                            column: col.name,
                            name: `${t(`grid.quick.${calc}`)} ${col.name}`,
                          },
                        ])
                      }}
                      onHide={() => {
                        add([{ kind: 'hide', column: col.name }])
                      }}
                    />
                  )
                }}
              />
              <p className="text-xs text-muted-foreground" role="status">
                {data.totalRows !== result.rowCount
                  ? t('grid.rowsOf', { shown: result.rowCount, count: data.totalRows })
                  : t('grid.rows', { count: result.rowCount })}
                {data.warnings?.length
                  ? ` · ${t('grid.formula.warnings')}: ${data.warnings.map((w) => w.message).join('; ')}`
                  : ''}
              </p>
            </>
          )}
        </div>
        {showSteps && (
          <div className="w-full shrink-0 lg:w-80">
            <StepHistory
              steps={history.steps}
              error={data?.error}
              onEdit={(s) => {
                setDialog({ kind: s.kind as DialogKind, editing: { id: s.id, step: s } })
              }}
              onRemove={(id) => {
                dispatch({ type: 'remove', id })
              }}
              onToggle={(id) => {
                dispatch({ type: 'toggle', id })
              }}
              onMove={(id, by) => {
                dispatch({ type: 'move', id, by })
              }}
            />
          </div>
        )}
      </div>

      {result && (
        <StepDialog
          request={dialog}
          result={result}
          onClose={() => {
            setDialog(null)
          }}
          onSubmit={add}
        />
      )}
    </div>
  )
}
