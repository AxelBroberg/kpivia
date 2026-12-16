import { Plus, Trash2 } from 'lucide-react'
import { useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Aggregate, CompareOp, GridStepBody } from '@/grid/contract'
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

export type DialogKind = 'filter' | 'summarize' | 'bucket' | 'group' | 'topn' | 'pivot'

export interface DialogRequest {
  kind: DialogKind
  /** Column the dialog was opened from, if any. */
  column?: string
  /** Existing step when editing. */
  editing?: { id: string; step: GridStepBody }
}

interface Props {
  request: DialogRequest | null
  result: QueryResult
  onClose: () => void
  onSubmit: (steps: GridStepBody[], editingId?: string) => void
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

export function StepDialog({ request, result, onClose, onSubmit }: Props) {
  const { t } = useTranslation()
  if (!request) return null
  const titles: Record<DialogKind, [string, string]> = {
    filter: ['grid.dialog.filterTitle', 'grid.dialog.filterDesc'],
    summarize: ['grid.dialog.summarizeTitle', 'grid.dialog.summarizeDesc'],
    bucket: ['grid.dialog.bucketTitle', 'grid.dialog.bucketDesc'],
    group: ['grid.dialog.groupsTitle', 'grid.dialog.groupsDesc'],
    topn: ['grid.dialog.topnTitle', 'grid.dialog.topnDesc'],
    pivot: ['grid.dialog.pivotTitle', 'grid.dialog.pivotDesc'],
  } as const
  const [title, desc] = titles[request.kind]
  const form = { request, result, onClose, onSubmit }
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-h-[85vh] overflow-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t(title as 'grid.dialog.filterTitle')}</DialogTitle>
          <DialogDescription>{t(desc as 'grid.dialog.filterDesc')}</DialogDescription>
        </DialogHeader>
        {request.kind === 'filter' && <FilterForm {...form} />}
        {request.kind === 'summarize' && <SummarizeForm {...form} />}
        {request.kind === 'bucket' && <BucketForm {...form} />}
        {request.kind === 'group' && <GroupForm {...form} />}
        {request.kind === 'topn' && <TopNForm {...form} />}
        {request.kind === 'pivot' && <PivotForm {...form} />}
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

function FilterForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev = request.editing?.step.kind === 'filter' ? request.editing.step : undefined
  const [column, setColumn] = useState(prev?.column ?? request.column ?? at(result.columns, 0).name)
  const [op, setOp] = useState<CompareOp>(prev?.op ?? '=')
  const [value, setValue] = useState(
    prev?.value === undefined || prev.value === null ? '' : String(prev.value),
  )
  const noValue = op === 'blank' || op === 'notblank'
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        const num = value.trim() !== '' && Number.isFinite(Number(value)) ? Number(value) : value
        onSubmit(
          [{ kind: 'filter', column, op, ...(noValue ? {} : { value: num }) }],
          request.editing?.id,
        )
        onClose()
      }}
    >
      <Field id={`${id}-c`} label={t('grid.dialog.column')}>
        <ColumnSelect id={`${id}-c`} value={column} onChange={setColumn} columns={result.columns} />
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
  const prev = request.editing?.step.kind === 'summarize' ? request.editing.step : undefined
  const numeric =
    result.columns.find((c) => isNumericType(c.type))?.name ?? at(result.columns, 0).name
  const [by, setBy] = useState<string[]>(prev?.by ?? (request.column ? [request.column] : []))
  const [measures, setMeasures] = useState<Measure[]>(
    prev?.aggregates.map((a) => ({ fn: a.fn, column: a.column })) ?? [
      { fn: 'sum', column: numeric },
    ],
  )
  const [grand, setGrand] = useState(prev?.grandTotal ?? false)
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
        const body: GridStepBody[] = [
          {
            kind: 'summarize',
            by,
            aggregates: measures.map((m, i) => ({ fn: m.fn, column: m.column, as: at(names, i) })),
            grandTotal: grand,
          },
        ]
        if (havingOp && !request.editing) {
          body.push({
            kind: 'filter',
            column: at(names, havingMeasure),
            op: havingOp,
            value: Number(havingValue),
          })
        }
        onSubmit(body, request.editing?.id)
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
  const prev = request.editing?.step.kind === 'bucket' ? request.editing.step : undefined
  const numericCols = result.columns.filter((c) => isNumericType(c.type))
  const [column, setColumn] = useState(
    prev?.column ?? request.column ?? numericCols[0]?.name ?? at(result.columns, 0).name,
  )
  const [method, setMethod] = useState<'edges' | 'width' | 'quantile'>(prev?.method ?? 'edges')
  const [edges, setEdges] = useState(prev?.edges?.join(', ') ?? '100, 500')
  const [width, setWidth] = useState(String(prev?.width ?? 100))
  const [quantiles, setQuantiles] = useState(String(prev?.quantiles ?? 4))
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
  const taken = !request.editing && result.columns.some((c) => c.name === name.trim())
  const ok = !edgesError && !widthError && !qError && !!name.trim() && !taken

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        const bucket: GridStepBody = {
          kind: 'bucket',
          column,
          name: name.trim(),
          method,
          ...(method === 'edges'
            ? { edges: parsedEdges }
            : method === 'width'
              ? { width: Number(width) }
              : { quantiles: Number(quantiles) }),
        }
        const steps: GridStepBody[] = [bucket]
        if (thenFn && !request.editing) {
          steps.push({
            kind: 'summarize',
            by: [name.trim()],
            aggregates: [
              { fn: thenFn, column: thenColumn, as: `${t(`grid.agg.${thenFn}`)} ${thenColumn}` },
            ],
          })
        }
        onSubmit(steps, request.editing?.id)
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
          }}
          columns={result.columns}
          numericOnly
        />
      </Field>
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
        </NativeSelect>
      </Field>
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
  const prev = request.editing?.step.kind === 'group' ? request.editing.step : undefined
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
    for (const g of prev?.groups ?? []) for (const v of g.values) m[v] = g.label
    return m
  })
  const [other, setOther] = useState(prev?.other ?? '')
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
              kind: 'group',
              column,
              name: name.trim(),
              groups: [...byLabel].map(([label, values]) => ({ label, values })),
              ...(other.trim() ? { other: other.trim() } : {}),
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
  const prev = request.editing?.step.kind === 'topn' ? request.editing.step : undefined
  const [column, setColumn] = useState(
    prev?.column ??
      request.column ??
      result.columns.find((c) => isNumericType(c.type))?.name ??
      at(result.columns, 0).name,
  )
  const [n, setN] = useState(String(prev?.n ?? 3))
  const [dir, setDir] = useState<'top' | 'bottom'>(prev?.dir ?? 'top')
  const [by, setBy] = useState(prev?.by ?? '')
  const ok = Number(n) >= 1
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        if (!ok) return
        onSubmit(
          [{ kind: 'topn', column, n: Math.floor(Number(n)), dir, ...(by ? { by } : {}) }],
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
      <Field id={`${id}-b`} label={t('grid.dialog.within')}>
        <ColumnSelect
          id={`${id}-b`}
          value={by}
          onChange={setBy}
          columns={result.columns.filter((c) => c.name !== column)}
          none={t('grid.dialog.withinNone')}
        />
      </Field>
      <Footer onClose={onClose} editing={!!request.editing} disabled={!ok} />
    </form>
  )
}

function PivotForm({ request, result, onClose, onSubmit }: FormProps) {
  const { t } = useTranslation()
  const id = useId()
  const prev = request.editing?.step.kind === 'pivot' ? request.editing.step : undefined
  const cats = result.columns.filter((c) => !isNumericType(c.type))
  const [row, setRow] = useState(prev?.rows[0] ?? cats[0]?.name ?? at(result.columns, 0).name)
  const [col, setCol] = useState(prev?.columns[0] ?? '')
  const [fn, setFn] = useState<Aggregate>(prev?.value.fn ?? 'sum')
  const [vcol, setVcol] = useState(
    prev?.value.column ??
      result.columns.find((c) => isNumericType(c.type))?.name ??
      at(result.columns, 0).name,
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
        onSubmit(
          [
            {
              kind: 'pivot',
              rows: [row],
              columns: col ? [col] : [],
              value: { fn, column: vcol },
              show,
              totals,
            },
          ],
          request.editing?.id,
        )
        onClose()
      }}
    >
      <Field id={`${id}-r`} label={t('grid.dialog.pivotRows')}>
        <ColumnSelect id={`${id}-r`} value={row} onChange={setRow} columns={result.columns} />
      </Field>
      <Field id={`${id}-c`} label={t('grid.dialog.pivotColumns')}>
        <ColumnSelect
          id={`${id}-c`}
          value={col}
          onChange={setCol}
          columns={result.columns.filter((c) => c.name !== row)}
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
          <ColumnSelect id={`${id}-v`} value={vcol} onChange={setVcol} columns={result.columns} />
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
