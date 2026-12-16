// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus, Trash2 } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Aggregate, GridStep, PivotView, QuickCalc, StepDraft } from '@/grid/contract'
import { ORDERED_QUICK } from '@/grid/engine'
import { PivotBuilder, type PivotLayout } from './pivot-builder'
import { aggExpr, formulaStep, parseAgg, quickStep, ref, text } from '@/grid/steps'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { isNumericType } from '@/viz/result'
import type { QueryResult } from '@/viz/types'
import { at } from '@/grid/util'

export type DialogKind = 'filter' | 'summarize' | 'bucket' | 'group' | 'topn' | 'pivot' | 'quick'

export interface DialogRequest {
  kind: DialogKind
  /** Column the dialog was opened from, if any. */
  column?: string
  /** Existing step when editing. */
  editing?: { id: string; step: GridStep }
  /** Quick calculation to configure. */
  quick?: QuickCalc
  /** Existing pivot view when editing it. */
  pivot?: PivotView
}

type CompareOp = '=' | '!=' | '>' | '>=' | '<' | '<=' | 'contains' | 'blank' | 'notblank'

export interface SubmitOptions {
  totals?: boolean
  pivot?: PivotView
}

interface Props {
  request: DialogRequest | null
  result: QueryResult
  onClose: () => void
  onSubmit: (steps: StepDraft[], editingId?: string, opts?: SubmitOptions) => void
  /** Pivot runs as a server step (otherwise a client-side view over the result). */
  serverPivot?: boolean
}

const AGGS: Aggregate[] = ['sum', 'avg', 'count', 'countd', 'min', 'max', 'median']
const OPS: CompareOp[] = ['=', '!=', '>', '>=', '<', '<=', 'contains', 'blank', 'notblank']

function Field({
  label,
  children,
  hint,
  error,
  id,
}: {
  label: string
  children: React.ReactNode
  hint?: string
  error?: string
  id: string
}) {
  return (
    <div className="space-y-1">
      <Label htmlFor={id}>{label}</Label>
      {children}
      {hint && !error && <p className="text-xs text-muted-foreground">{hint}</p>}
      {error && (
        <p role="alert" className="text-xs text-destructive">
          {error}
        </p>
      )}
    </div>
  )
}

function ColumnSelect({
  id,
  value,
  onChange,
  columns,
  numericOnly,
  none,
}: {
  id: string
  value: string
  onChange: (v: string) => void
  columns: QueryResult['columns']
  numericOnly?: boolean
  none?: string
}) {
  return (
    <NativeSelect
      id={id}
      value={value}
      onChange={(e) => {
        onChange(e.target.value)
      }}
    >
      {none !== undefined && <option value="">{none}</option>}
      {columns
        .filter((c) => !numericOnly || isNumericType(c.type))
        .map((c) => (
          <option key={c.name} value={c.name}>
            {c.name}
          </option>
        ))}
    </NativeSelect>
  )
}

export function StepDialog({ request, result, onClose, onSubmit, serverPivot }: Props) {
  const { t } = useTranslation()
  if (!request) return null
  const titles: Record<DialogKind, [string, string]> = {
    filter: ['grid.dialog.filterTitle', 'grid.dialog.filterDesc'],
    summarize: ['grid.dialog.summarizeTitle', 'grid.dialog.summarizeDesc'],
    bucket: ['grid.dialog.bucketTitle', 'grid.dialog.bucketDesc'],
    group: ['grid.dialog.groupsTitle', 'grid.dialog.groupsDesc'],
    topn: ['grid.dialog.topnTitle', 'grid.dialog.topnDesc'],
    pivot: ['grid.dialog.pivotTitle', 'grid.dialog.pivotDesc'],
    quick: ['grid.dialog.quickTitle', 'grid.dialog.quickDesc'],
  } as const
  const [title, desc] = titles[request.kind]
  const form = { request, result, onClose, onSubmit, serverPivot }
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-h-[85dvh] overflow-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t(title as 'grid.dialog.filterTitle')}</DialogTitle>
          <DialogDescription>{t(desc as 'grid.dialog.filterDesc')}</DialogDescription>
        </DialogHeader>
        {request.kind === 'filter' && <FilterForm {...form} />}
        {request.kind === 'summarize' && <SummarizeForm {...form} />}
        {request.kind === 'bucket' && <BucketForm {...form} />}
        {request.kind === 'group' && <GroupForm {...form} />}
        {request.kind === 'topn' && <TopNForm {...form} />}
        {request.kind === 'pivot' &&
          (serverPivot ? <ServerPivotForm {...form} /> : <PivotForm {...form} />)}
        {request.kind === 'quick' && <QuickForm {...form} />}
      </DialogContent>
    </Dialog>
  )
}

type FormProps = Omit<Props, 'request'> & { request: DialogRequest }

function Footer({
  onClose,
  editing,
  disabled,
}: {
  onClose: () => void
  editing: boolean
  disabled?: boolean
}) {
  const { t } = useTranslation()
  return (
    <DialogFooter>
      <Button type="button" variant="outline" onClick={onClose}>
        {t('grid.dialog.cancel')}
      </Button>
      <Button type="submit" disabled={disabled}>
        {editing ? t('grid.dialog.save') : t('grid.dialog.apply')}
      </Button>
    </DialogFooter>
  )
}

function filterExpression(column: string, op: CompareOp, value: string): string {
  const c = ref(column)
  if (op === 'blank') return `ISBLANK(${c})`
  if (op === 'notblank') return `NOT ISBLANK(${c})`
  if (op === 'contains') return `CONTAINS(${c}, ${text(value)})`
  const lit = value.trim() !== '' && Number.isFinite(Number(value)) ? value.trim() : text(value)
  return `${c} ${op === '!=' ? '<>' : op} ${lit}`
}

function FilterForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev =
    request.editing?.step.op === 'filter' ? request.editing.step.filter?.expression : undefined
  const [expr, setExpr] = useState(prev ?? '')
  const [column, setColumn] = useState(request.column ?? at(result.columns, 0).name)
  const [op, setOp] = useState<CompareOp>('=')
  const [value, setValue] = useState('')
  const noValue = op === 'blank' || op === 'notblank'
  const editingText = prev !== undefined
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        const expression = editingText ? expr.trim() : filterExpression(column, op, value)
        if (!expression) return
        onSubmit([{ op: 'filter', filter: { expression } }], request.editing?.id)
        onClose()
      }}
    >
      {editingText ? (
        <Field id={`${id}-x`} label={t('grid.formula.label')}>
          <Input
            id={`${id}-x`}
            className="font-mono"
            value={expr}
            onChange={(e) => {
              setExpr(e.target.value)
            }}
          />
        </Field>
      ) : (
        <>
          <Field id={`${id}-c`} label={t('grid.dialog.column')}>
            <ColumnSelect
              id={`${id}-c`}
              value={column}
              onChange={setColumn}
              columns={result.columns}
            />
          </Field>
          <Field id={`${id}-o`} label={t('grid.dialog.show')}>
            <NativeSelect
              id={`${id}-o`}
              value={op}
              onChange={(e) => {
                setOp(e.target.value as CompareOp)
              }}
            >
              {OPS.map((o) => (
                <option key={o} value={o}>
                  {t(`grid.op.${o}`)}
                </option>
              ))}
            </NativeSelect>
          </Field>
          {!noValue && (
            <Field id={`${id}-v`} label={t('grid.dialog.value')}>
              <Input
                id={`${id}-v`}
                value={value}
                onChange={(e) => {
                  setValue(e.target.value)
                }}
              />
            </Field>
          )}
        </>
      )}
      <Footer onClose={onClose} editing={!!request.editing} />
    </form>
  )
}

interface Measure {
  fn: Aggregate
  column: string
}

function SummarizeForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const prev = request.editing?.step.op === 'group' ? request.editing.step.group : undefined
  const numeric =
    result.columns.find((c) => isNumericType(c.type))?.name ?? at(result.columns, 0).name
  const [by, setBy] = useState<string[]>(prev?.by ?? (request.column ? [request.column] : []))
  const [measures, setMeasures] = useState<Measure[]>(
    prev?.aggregates?.flatMap((a) => parseAgg(a.expression) ?? []) ?? [
      { fn: 'sum', column: numeric },
    ],
  )
  const [grand, setGrand] = useState(false)
  const [havingMeasure, setHavingMeasure] = useState(0)
  const [havingOp, setHavingOp] = useState<CompareOp | ''>('')
  const [havingValue, setHavingValue] = useState('')
  const names = measures.map((m) => `${t(`grid.agg.${m.fn}`)} ${m.column}`)
  const valid = by.length > 0 && measures.length > 0
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!valid) return
        const body: StepDraft[] = [
          {
            op: 'group',
            group: {
              by,
              aggregates: measures.map((m, i) => ({
                name: at(names, i),
                expression: aggExpr(m.fn, m.column),
              })),
              subtotals: false,
            },
          },
        ]
        if (havingOp && !request.editing) {
          body.push({
            op: 'filter',
            filter: {
              expression: `${ref(at(names, havingMeasure))} ${havingOp} ${Number(havingValue)}`,
            },
          })
        }
        onSubmit(body, request.editing?.id, { totals: grand })
        onClose()
      }}
    >
      <fieldset className="space-y-1">
        <legend className="text-sm font-medium">{t('grid.dialog.groupBy')}</legend>
        <div className="flex flex-wrap gap-x-4 gap-y-1">
          {result.columns.map((c) => (
            <label key={c.name} className="flex items-center gap-1.5 text-sm">
              <input
                type="checkbox"
                checked={by.includes(c.name)}
                onChange={(e) => {
                  setBy((b) => (e.target.checked ? [...b, c.name] : b.filter((x) => x !== c.name)))
                }}
              />
              {c.name}
            </label>
          ))}
        </div>
        {!by.length && (
          <p className="text-xs text-muted-foreground">{t('grid.dialog.pickGroup')}</p>
        )}
      </fieldset>
      <fieldset className="space-y-2">
        <legend className="text-sm font-medium">{t('grid.dialog.measures')}</legend>
        {measures.map((m, i) => (
          <div key={i} className="flex items-center gap-2">
            <NativeSelect
              aria-label={`${t('grid.dialog.measures')} ${i + 1}`}
              value={m.fn}
              onChange={(e) => {
                setMeasures((ms) =>
                  ms.map((x, j) => (j === i ? { ...x, fn: e.target.value as Aggregate } : x)),
                )
              }}
            >
              {AGGS.map((a) => (
                <option key={a} value={a}>
                  {t(`grid.agg.${a}`)}
                </option>
              ))}
            </NativeSelect>
            <NativeSelect
              aria-label={`${t('grid.dialog.column')} ${i + 1}`}
              value={m.column}
              onChange={(e) => {
                setMeasures((ms) =>
                  ms.map((x, j) => (j === i ? { ...x, column: e.target.value } : x)),
                )
              }}
            >
              {result.columns.map((c) => (
                <option key={c.name} value={c.name}>
                  {c.name}
                </option>
              ))}
            </NativeSelect>
            {measures.length > 1 && (
              <Button
                type="button"
                variant="ghost"
                size="icon-sm"
                aria-label={t('grid.dialog.removeMeasure')}
                onClick={() => {
                  setMeasures((ms) => ms.filter((_, j) => j !== i))
                }}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            )}
          </div>
        ))}
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => {
            setMeasures((ms) => [...ms, { fn: 'sum', column: numeric }])
          }}
        >
          <Plus aria-hidden="true" />
          {t('grid.dialog.addMeasure')}
        </Button>
      </fieldset>
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={grand}
          onChange={(e) => {
            setGrand(e.target.checked)
          }}
        />
        {t('grid.dialog.grandTotal')}
      </label>
      {!request.editing && (
        <fieldset className="space-y-2">
          <legend className="text-sm font-medium">{t('grid.dialog.having')}</legend>
          <div className="flex flex-wrap items-center gap-2">
            <NativeSelect
              aria-label={t('grid.dialog.having')}
              className="w-44"
              value={havingOp}
              onChange={(e) => {
                setHavingOp(e.target.value as CompareOp | '')
              }}
            >
              <option value="">{t('grid.dialog.havingNone')}</option>
              {(['>', '>=', '<', '<='] as const).map((o) => (
                <option key={o} value={o}>
                  {t(`grid.op.${o}`)}
                </option>
              ))}
            </NativeSelect>
            {havingOp && (
              <>
                <NativeSelect
                  aria-label={t('grid.dialog.measures')}
                  className="w-48"
                  value={havingMeasure}
                  onChange={(e) => {
                    setHavingMeasure(Number(e.target.value))
                  }}
                >
                  {names.map((n, i) => (
                    <option key={i} value={i}>
                      {n}
                    </option>
                  ))}
                </NativeSelect>
                <Input
                  aria-label={t('grid.dialog.havingValue')}
                  className="w-28"
                  type="number"
                  value={havingValue}
                  onChange={(e) => {
                    setHavingValue(e.target.value)
                  }}
                  required
                />
              </>
            )}
          </div>
        </fieldset>
      )}
      <Footer onClose={onClose} editing={!!request.editing} disabled={!valid} />
    </form>
  )
}

function BucketForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev = request.editing?.step.op === 'bucket' ? request.editing.step.bucket : undefined
  const numericCols = result.columns.filter((c) => isNumericType(c.type))
  const [column, setColumn] = useState(
    prev?.column ?? request.column ?? numericCols[0]?.name ?? at(result.columns, 0).name,
  )
  const [method, setMethod] = useState<'edges' | 'width' | 'quantile' | 'conditions'>(
    prev?.method === 'width' || prev?.method === 'quantile' || prev?.method === 'conditions'
      ? prev.method
      : 'edges',
  )
  const [tiers, setTiers] = useState<{ when: string; label: string }[]>(
    prev?.conditions?.tiers ?? [{ when: `${ref(column)} >= 100`, label: '' }],
  )
  const [otherwise, setOtherwise] = useState(prev?.conditions?.otherwise ?? '')
  const [edges, setEdges] = useState(prev?.edges?.edges.join(', ') ?? '100, 500')
  const [width, setWidth] = useState(String(prev?.width?.size ?? 100))
  const [quantiles, setQuantiles] = useState(String(prev?.quantile?.count ?? 4))
  const [name, setName] = useState(prev?.name ?? `${column} group`)
  const [thenFn, setThenFn] = useState<Aggregate | ''>('')
  const [thenColumn, setThenColumn] = useState(
    numericCols.find((c) => c.name !== column)?.name ?? column,
  )

  const parsedEdges = edges
    .split(',')
    .map((x) => x.trim())
    .filter(Boolean)
    .map(Number)
  const edgesError =
    method === 'edges' && (!parsedEdges.length || parsedEdges.some((n) => !Number.isFinite(n)))
      ? t('grid.dialog.invalidNumbers')
      : undefined
  const widthError =
    method === 'width' && !(Number(width) > 0) ? t('grid.dialog.invalidPositive') : undefined
  const qError =
    method === 'quantile' && !(Number(quantiles) >= 2)
      ? t('grid.dialog.invalidPositive')
      : undefined
  const tiersError =
    method === 'conditions' &&
    (!tiers.length || tiers.some((x) => !x.when.trim() || !x.label.trim()))
      ? t('grid.dialog.tiersIncomplete')
      : undefined
  const taken = !request.editing && result.columns.some((c) => c.name === name.trim())
  const ok = !edgesError && !widthError && !qError && !tiersError && !!name.trim() && !taken

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        const bucket: StepDraft = {
          op: 'bucket',
          bucket: {
            name: name.trim(),
            ...(method === 'conditions' ? {} : { column }),
            method,
            ...(method === 'conditions'
              ? {
                  conditions: {
                    tiers: tiers.map((x) => ({ when: x.when.trim(), label: x.label.trim() })),
                    ...(otherwise.trim() ? { otherwise: otherwise.trim() } : {}),
                  },
                }
              : method === 'edges'
                ? { edges: { edges: [...parsedEdges].sort((x, y) => x - y), rightClosed: false } }
                : method === 'width'
                  ? { width: { size: Number(width) } }
                  : { quantile: { count: Math.floor(Number(quantiles)) } }),
          },
        }
        const steps: StepDraft[] = [bucket]
        if (thenFn && !request.editing) {
          steps.push({
            op: 'group',
            group: {
              by: [name.trim()],
              aggregates: [
                {
                  name: `${t(`grid.agg.${thenFn}`)} ${thenColumn}`,
                  expression: aggExpr(thenFn, thenColumn),
                },
              ],
              subtotals: false,
            },
          })
        }
        onSubmit(steps, request.editing?.id)
        onClose()
      }}
    >
      {method !== 'conditions' && (
        <Field id={`${id}-c`} label={t('grid.dialog.column')}>
          <ColumnSelect
            id={`${id}-c`}
            value={column}
            onChange={(v) => {
              setColumn(v)
              setName(`${v} group`)
            }}
            columns={result.columns}
            numericOnly
          />
        </Field>
      )}
      <Field id={`${id}-m`} label={t('grid.dialog.method')}>
        <NativeSelect
          id={`${id}-m`}
          value={method}
          onChange={(e) => {
            setMethod(e.target.value as typeof method)
          }}
        >
          <option value="edges">{t('grid.dialog.methodEdges')}</option>
          <option value="width">{t('grid.dialog.methodWidth')}</option>
          <option value="quantile">{t('grid.dialog.methodQuantile')}</option>
          <option value="conditions">{t('grid.dialog.methodConditions')}</option>
        </NativeSelect>
      </Field>
      {method === 'conditions' && (
        <div className="space-y-2">
          <p className="text-xs text-muted-foreground">{t('grid.dialog.tiersHint')}</p>
          {tiers.map((tier, i) => (
            <div key={i} className="flex items-end gap-2">
              <Field id={`${id}-tw${String(i)}`} label={t('grid.dialog.tierWhen', { n: i + 1 })}>
                <Input
                  id={`${id}-tw${String(i)}`}
                  className="font-mono"
                  value={tier.when}
                  onChange={(e) => {
                    setTiers(tiers.map((x, j) => (j === i ? { ...x, when: e.target.value } : x)))
                  }}
                />
              </Field>
              <Field id={`${id}-tl${String(i)}`} label={t('grid.dialog.tierLabel', { n: i + 1 })}>
                <Input
                  id={`${id}-tl${String(i)}`}
                  value={tier.label}
                  onChange={(e) => {
                    setTiers(tiers.map((x, j) => (j === i ? { ...x, label: e.target.value } : x)))
                  }}
                />
              </Field>
              <Button
                type="button"
                variant="ghost"
                size="icon"
                aria-label={t('grid.dialog.removeTier', { n: i + 1 })}
                disabled={tiers.length === 1}
                onClick={() => {
                  setTiers(tiers.filter((_, j) => j !== i))
                }}
              >
                <Trash2 aria-hidden="true" />
              </Button>
            </div>
          ))}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => {
              setTiers([...tiers, { when: '', label: '' }])
            }}
          >
            <Plus aria-hidden="true" /> {t('grid.dialog.addTier')}
          </Button>
          <Field id={`${id}-to`} label={t('grid.dialog.otherwise')} error={tiersError}>
            <Input
              id={`${id}-to`}
              value={otherwise}
              onChange={(e) => {
                setOtherwise(e.target.value)
              }}
            />
          </Field>
        </div>
      )}
      {method === 'edges' && (
        <Field
          id={`${id}-e`}
          label={t('grid.dialog.edges')}
          hint={t('grid.dialog.edgesHint')}
          error={edgesError}
        >
          <Input
            id={`${id}-e`}
            value={edges}
            onChange={(e) => {
              setEdges(e.target.value)
            }}
            aria-invalid={!!edgesError}
          />
        </Field>
      )}
      {method === 'width' && (
        <Field id={`${id}-w`} label={t('grid.dialog.width')} error={widthError}>
          <Input
            id={`${id}-w`}
            type="number"
            value={width}
            onChange={(e) => {
              setWidth(e.target.value)
            }}
            aria-invalid={!!widthError}
          />
        </Field>
      )}
      {method === 'quantile' && (
        <Field id={`${id}-q`} label={t('grid.dialog.quantiles')} error={qError}>
          <Input
            id={`${id}-q`}
            type="number"
            value={quantiles}
            onChange={(e) => {
              setQuantiles(e.target.value)
            }}
            aria-invalid={!!qError}
          />
        </Field>
      )}
      <Field
        id={`${id}-n`}
        label={t('grid.dialog.name')}
        error={taken ? t('grid.formula.nameTaken') : undefined}
      >
        <Input
          id={`${id}-n`}
          value={name}
          onChange={(e) => {
            setName(e.target.value)
          }}
          aria-invalid={taken}
        />
      </Field>
      {!request.editing && (
        <fieldset className="space-y-1">
          <legend className="text-sm font-medium">{t('grid.dialog.thenSum')}</legend>
          <div className="flex flex-wrap items-center gap-2">
            <NativeSelect
              aria-label={t('grid.dialog.thenSum')}
              className="w-44"
              value={thenFn}
              onChange={(e) => {
                setThenFn(e.target.value as Aggregate | '')
              }}
            >
              <option value="">{t('grid.dialog.thenNothing')}</option>
              {AGGS.map((a) => (
                <option key={a} value={a}>
                  {t(`grid.agg.${a}`)}
                </option>
              ))}
            </NativeSelect>
            {thenFn && (
              <>
                <span className="text-sm">{t('grid.dialog.thenOf')}</span>
                <NativeSelect
                  aria-label={t('grid.dialog.column')}
                  className="w-44"
                  value={thenColumn}
                  onChange={(e) => {
                    setThenColumn(e.target.value)
                  }}
                >
                  {result.columns.map((c) => (
                    <option key={c.name} value={c.name}>
                      {c.name}
                    </option>
                  ))}
                </NativeSelect>
              </>
            )}
          </div>
        </fieldset>
      )}
      <Footer onClose={onClose} editing={!!request.editing} disabled={!ok} />
    </form>
  )
}

const MAX_VALUES = 40

function GroupForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev =
    request.editing?.step.op === 'bucket' && request.editing.step.bucket?.method === 'values'
      ? request.editing.step.bucket
      : undefined
  const [column, setColumn] = useState(
    prev?.column ??
      request.column ??
      result.columns.find((c) => !isNumericType(c.type))?.name ??
      at(result.columns, 0).name,
  )
  const distinct = useMemo(() => {
    const i = result.columns.findIndex((c) => c.name === column)
    return [...new Set((result.data[i] ?? []).filter((v) => v !== null).map(String))]
      .sort()
      .slice(0, MAX_VALUES)
  }, [result, column])
  const [assign, setAssign] = useState<Record<string, string>>(() => {
    const m: Record<string, string> = {}
    for (const g of prev?.values?.groups ?? []) for (const v of g.values) m[String(v)] = g.label
    return m
  })
  const [other, setOther] = useState(prev?.values?.otherwise ?? '')
  const [name, setName] = useState(prev?.name ?? `${column} group`)
  const taken = !request.editing && result.columns.some((c) => c.name === name.trim())
  const ok = Object.values(assign).some((l) => l.trim()) && !!name.trim() && !taken
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        const byLabel = new Map<string, string[]>()
        for (const [v, l] of Object.entries(assign)) {
          if (!l.trim() || !distinct.includes(v)) continue
          byLabel.set(l.trim(), [...(byLabel.get(l.trim()) ?? []), v])
        }
        onSubmit(
          [
            {
              op: 'bucket',
              bucket: {
                name: name.trim(),
                column,
                method: 'values',
                values: {
                  groups: [...byLabel].map(([label, values]) => ({ label, values })),
                  ...(other.trim() ? { otherwise: other.trim() } : {}),
                },
              },
            },
          ],
          request.editing?.id,
        )
        onClose()
      }}
    >
      <Field id={`${id}-c`} label={t('grid.dialog.column')}>
        <ColumnSelect
          id={`${id}-c`}
          value={column}
          onChange={(v) => {
            setColumn(v)
            setName(`${v} group`)
            setAssign({})
          }}
          columns={result.columns}
        />
      </Field>
      <Field
        id={`${id}-n`}
        label={t('grid.dialog.name')}
        error={taken ? t('grid.formula.nameTaken') : undefined}
      >
        <Input
          id={`${id}-n`}
          value={name}
          onChange={(e) => {
            setName(e.target.value)
          }}
          aria-invalid={taken}
        />
      </Field>
      <div className="max-h-56 space-y-1 overflow-auto rounded-md border p-2">
        {distinct.map((v) => (
          <div key={v} className="flex items-center gap-2">
            <span className="w-1/3 truncate text-sm">{v}</span>
            <Input
              aria-label={t('grid.dialog.groupName', { value: v })}
              className="h-8"
              value={assign[v] ?? ''}
              onChange={(e) => {
                setAssign((a) => ({ ...a, [v]: e.target.value }))
              }}
            />
          </div>
        ))}
      </div>
      <Field id={`${id}-o`} label={t('grid.dialog.otherLabel')}>
        <Input
          id={`${id}-o`}
          value={other}
          onChange={(e) => {
            setOther(e.target.value)
          }}
        />
      </Field>
      <Footer onClose={onClose} editing={!!request.editing} disabled={!ok} />
    </form>
  )
}

function TopNForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev = request.editing?.step.op === 'topN' ? request.editing.step.topN : undefined
  const [column, setColumn] = useState(
    prev?.rankBy.replace(/^\[(.*)\]$/, '$1') ??
      request.column ??
      result.columns.find((c) => isNumericType(c.type))?.name ??
      at(result.columns, 0).name,
  )
  const [n, setN] = useState(String(prev?.n ?? 3))
  const [dir, setDir] = useState<'top' | 'bottom'>(prev?.ascending ? 'bottom' : 'top')
  const [by, setBy] = useState(prev?.by?.[0] ?? '')
  const [lump, setLump] = useState(false)
  const firstCat = result.columns.find((c) => !isNumericType(c.type))?.name ?? ''
  const [lumpBy, setLumpBy] = useState(firstCat)
  const lumping = lump && !request.editing
  const ok = Number(n) >= 1 && (!lumping || (!!lumpBy && lumpBy !== column))
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        if (lumping) {
          const count = Math.floor(Number(n))
          const rank = `${lumpBy} rank`
          const label = `${lumpBy} (${dir === 'top' ? 'top' : 'bottom'} ${String(count)})`
          const total = {
            name: column,
            expression: aggExpr('sum', column),
          }
          onSubmit(
            [
              { op: 'group', group: { by: [lumpBy], aggregates: [total], subtotals: false } },
              formulaStep(rank, `RANK(${dir === 'top' ? ref(column) : `-${ref(column)}`})`),
              formulaStep(
                label,
                `IF(${ref(rank)} <= ${String(count)}, ${ref(lumpBy)}, ${text(t('grid.other'))})`,
              ),
              { op: 'group', group: { by: [label], aggregates: [total], subtotals: false } },
            ],
            undefined,
          )
          onClose()
          return
        }
        onSubmit(
          [
            {
              op: 'topN',
              topN: {
                n: Math.floor(Number(n)),
                rankBy: ref(column),
                ascending: dir === 'bottom',
                by: by ? [by] : [],
                ties: 'rowNumber',
              },
            },
          ],
          request.editing?.id,
        )
        onClose()
      }}
    >
      <Field id={`${id}-d`} label={t('grid.dialog.direction')}>
        <NativeSelect
          id={`${id}-d`}
          value={dir}
          onChange={(e) => {
            setDir(e.target.value as 'top' | 'bottom')
          }}
        >
          <option value="top">{t('grid.dir.top')}</option>
          <option value="bottom">{t('grid.dir.bottom')}</option>
        </NativeSelect>
      </Field>
      <Field
        id={`${id}-n`}
        label={t('grid.dialog.count')}
        error={ok ? undefined : t('grid.dialog.invalidPositive')}
      >
        <Input
          id={`${id}-n`}
          type="number"
          min={1}
          value={n}
          onChange={(e) => {
            setN(e.target.value)
          }}
        />
      </Field>
      <Field id={`${id}-c`} label={t('grid.dialog.column')}>
        <ColumnSelect
          id={`${id}-c`}
          value={column}
          onChange={setColumn}
          columns={result.columns}
          numericOnly
        />
      </Field>
      {!lump && (
        <Field id={`${id}-b`} label={t('grid.dialog.within')}>
          <ColumnSelect
            id={`${id}-b`}
            value={by}
            onChange={setBy}
            columns={result.columns.filter((c) => c.name !== column)}
            none={t('grid.dialog.withinNone')}
          />
        </Field>
      )}
      {!request.editing && (
        <label className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={lump}
            onChange={(e) => {
              setLump(e.target.checked)
            }}
          />
          {t('grid.dialog.lumpOther')}
        </label>
      )}
      {lumping && (
        <Field id={`${id}-l`} label={t('grid.dialog.lumpBy')}>
          <ColumnSelect
            id={`${id}-l`}
            value={lumpBy}
            onChange={setLumpBy}
            columns={result.columns.filter((c) => c.name !== column)}
          />
        </Field>
      )}
      <Footer onClose={onClose} editing={!!request.editing} disabled={!ok} />
    </form>
  )
}

const SHOW_AS = {
  normal: 'normal',
  percentOfRow: 'percentOfRow',
  percentOfColumn: 'percentOfColumn',
  percentOfTotal: 'percentOfTotal',
} as const

function ServerPivotForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const spec = request.editing?.step.pivot
  // When editing, the result already holds the pivoted columns; offer the original fields too.
  const known = new Set(result.columns.map((c) => c.name))
  const fromSpec = spec
    ? [
        ...spec.rows,
        ...spec.columns,
        ...spec.values.map((v) => parseAgg(v.expression)?.column ?? ''),
      ]
    : []
  const fields = [
    ...result.columns,
    ...fromSpec.filter((n) => n && !known.has(n)).map((name) => ({ name, type: 'string' })),
  ] as typeof result.columns
  const firstNumeric = fields.find((c) => isNumericType(c.type))?.name ?? at(fields, 0).name
  const [layout, setLayout] = useState<PivotLayout>(() =>
    spec
      ? {
          rows: spec.rows,
          columns: spec.columns,
          values: spec.values.map((v) => ({
            column: parseAgg(v.expression)?.column ?? firstNumeric,
            fn: parseAgg(v.expression)?.fn ?? 'sum',
            showAs: v.showAs === 'differenceFromPrevious' ? 'normal' : v.showAs,
          })),
        }
      : {
          rows: [fields.find((c) => !isNumericType(c.type))?.name ?? at(fields, 0).name],
          columns: [],
          values: [{ column: firstNumeric, fn: 'sum', showAs: 'normal' }],
        },
  )
  const [totals, setTotals] = useState(spec ? !!spec.totals?.grand : true)
  const ok = layout.rows.length > 0 && layout.values.length > 0
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        onSubmit(
          [
            {
              op: 'pivot',
              pivot: {
                rows: layout.rows,
                columns: layout.columns,
                values: layout.values.map((v) => ({
                  name: `${t(`grid.agg.${v.fn}`)} ${v.column}`,
                  expression: aggExpr(v.fn, v.column),
                  showAs: SHOW_AS[v.showAs],
                })),
                totals: { rows: totals, columns: totals, grand: totals },
                maxColumns: 50,
                columnSort: 'key',
              },
            },
          ],
          request.editing?.id,
        )
        onClose()
      }}
    >
      <PivotBuilder fields={fields} layout={layout} onChange={setLayout} />
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={totals}
          onChange={(e) => {
            setTotals(e.target.checked)
          }}
        />
        {t('grid.dialog.totals')}
      </label>
      <Footer onClose={onClose} editing={!!request.editing} disabled={!ok} />
    </form>
  )
}

function PivotForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev = request.pivot
  const columns = result.columns
  const cats = columns.filter((c) => !isNumericType(c.type))
  const [row, setRow] = useState(prev?.rows[0] ?? cats[0]?.name ?? at(columns, 0).name)
  const [col, setCol] = useState(prev?.columns[0] ?? '')
  const [fn, setFn] = useState<Aggregate>(prev?.value.fn ?? 'sum')
  const [vcol, setVcol] = useState(
    prev?.value.column ?? columns.find((c) => isNumericType(c.type))?.name ?? at(columns, 0).name,
  )
  const [show, setShow] = useState<'value' | 'pct_row' | 'pct_col' | 'pct_total'>(
    prev?.show ?? 'value',
  )
  const [totals, setTotals] = useState(prev?.totals ?? true)
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        onSubmit([], undefined, {
          pivot: {
            rows: [row],
            columns: col ? [col] : [],
            value: { fn, column: vcol },
            show,
            totals,
          },
        })
        onClose()
      }}
    >
      <Field id={`${id}-r`} label={t('grid.dialog.pivotRows')}>
        <ColumnSelect id={`${id}-r`} value={row} onChange={setRow} columns={columns} />
      </Field>
      <Field id={`${id}-c`} label={t('grid.dialog.pivotColumns')}>
        <ColumnSelect
          id={`${id}-c`}
          value={col}
          onChange={setCol}
          columns={columns.filter((c) => c.name !== row)}
          none={t('grid.dialog.none')}
        />
      </Field>
      <div className="flex gap-2">
        <Field id={`${id}-f`} label={t('grid.dialog.pivotValue')}>
          <NativeSelect
            id={`${id}-f`}
            value={fn}
            onChange={(e) => {
              setFn(e.target.value as Aggregate)
            }}
          >
            {AGGS.map((a) => (
              <option key={a} value={a}>
                {t(`grid.agg.${a}`)}
              </option>
            ))}
          </NativeSelect>
        </Field>
        <Field id={`${id}-v`} label={t('grid.dialog.column')}>
          <ColumnSelect id={`${id}-v`} value={vcol} onChange={setVcol} columns={columns} />
        </Field>
      </div>
      <Field id={`${id}-s`} label={t('grid.dialog.show')}>
        <NativeSelect
          id={`${id}-s`}
          value={show}
          onChange={(e) => {
            setShow(e.target.value as typeof show)
          }}
        >
          <option value="value">{t('grid.dialog.showValue')}</option>
          <option value="pct_row">{t('grid.dialog.showRow')}</option>
          <option value="pct_col">{t('grid.dialog.showCol')}</option>
          <option value="pct_total">{t('grid.dialog.showTotal')}</option>
        </NativeSelect>
      </Field>
      <label className="flex items-center gap-2 text-sm">
        <input
          type="checkbox"
          checked={totals}
          onChange={(e) => {
            setTotals(e.target.checked)
          }}
        />
        {t('grid.dialog.totals')}
      </label>
      <Footer onClose={onClose} editing={!!request.editing} />
    </form>
  )
}

function QuickForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const calc = request.quick ?? 'running_sum'
  const column = request.column ?? at(result.columns, 0).name
  const ordered = ORDERED_QUICK.includes(calc)
  const orderDefault =
    result.columns.find((c) => c.type === 'date' || c.type === 'timestamp')?.name ??
    result.columns.find((c) => !isNumericType(c.type))?.name ??
    ''
  const [order, setOrder] = useState(orderDefault)
  const [by, setBy] = useState('')
  const [name, setName] = useState(`${t(`grid.quick.${calc}`)} ${column}`)
  const taken = result.columns.some((c) => c.name === name.trim())
  const ok = !!name.trim() && !taken && (!ordered || !!order)
  const others = result.columns.filter((c) => c.name !== column)
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        onSubmit([
          quickStep(calc, column, name.trim(), {
            ...(ordered ? { order } : {}),
            ...(by ? { by } : {}),
          }),
        ])
        onClose()
      }}
    >
      <p className="text-sm">
        {t(`grid.quick.${calc}`)}: <strong>{column}</strong>
      </p>
      {ordered && (
        <Field id={`${id}-o`} label={t('grid.dialog.orderBy')} hint={t('grid.dialog.orderByHint')}>
          <ColumnSelect id={`${id}-o`} value={order} onChange={setOrder} columns={others} />
        </Field>
      )}
      <Field id={`${id}-g`} label={t('grid.dialog.perGroup')}>
        <ColumnSelect
          id={`${id}-g`}
          value={by}
          onChange={setBy}
          columns={others.filter((c) => c.name !== order)}
          none={t('grid.dialog.withinNone')}
        />
      </Field>
      <Field
        id={`${id}-n`}
        label={t('grid.dialog.name')}
        error={taken ? t('grid.formula.nameTaken') : undefined}
      >
        <Input
          id={`${id}-n`}
          value={name}
          onChange={(e) => {
            setName(e.target.value)
          }}
          aria-invalid={taken}
        />
      </Field>
      <Footer onClose={onClose} editing={false} disabled={!ok} />
    </form>
  )
}
