// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Minus, Plus, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { reportQueryOptions, reportsQueryOptions, type ReportDefinition } from '@/api/reports'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import { DatasetPicker } from './dataset-picker'
import { ElementStyleFields } from './element-style'
import { tl } from './labels'
import { ReportPreviewPanel } from './preview'

import { ReportCanvas, type Selection } from './canvas'
import {
  addBand,
  addElement,
  addGroup,
  addableBands,
  bandHasElements,
  datasetFields,
  elementsOf,
  newElement,
  removeBand,
  removeElement,
  removeGroup,
  updateBand,
  updateElement,
  updateGroup,
  type ElementType,
  type ReportElement,
} from './model'

interface DesignerProps {
  definition: ReportDefinition
  onChange: (d: ReportDefinition) => void
}

interface ReportDesignerProps extends DesignerProps {
  /** Parameter values entered by the user, used by the preview. */
  params?: Record<string, string>
}

const ELEMENT_TYPES: ElementType[] = [
  'text',
  'field',
  'expression',
  'summary',
  'line',
  'box',
  'subreport',
]
const ZOOMS = [2, 2.5, 3, 4, 5]

/** Touch-sized (44 px) tool button. */
function Tool({ className, ...props }: React.ComponentProps<typeof Button>) {
  return <Button variant="outline" className={`min-h-11 min-w-11 ${className ?? ''}`} {...props} />
}

/**
 * The report designer: bands on a page canvas, an element toolbar, and a
 * panel for the selected band or element, the page, groups and the data.
 * Controls are at least 44 px high for touch; the canvas works with finger,
 * pen, mouse and keyboard.
 */
export function ReportDesigner({ definition, onChange, params = {} }: ReportDesignerProps) {
  const { t } = useTranslation()
  const [selection, setSelection] = useState<Selection | undefined>()
  const [zoom, setZoom] = useState(3)
  const fields = datasetFields(definition)

  const band = definition.bands.find((b) => b.id === selection?.band)
  const element =
    band && selection?.index !== undefined ? elementsOf(band)[selection.index] : undefined

  const insert = (type: ElementType, field?: string) => {
    const target = band ?? definition.bands.find((b) => b.type === 'detail') ?? definition.bands[0]
    if (!target) return
    const before = elementsOf(target).length
    const next = addElement(definition, target.id, newElement(type, field))
    onChange(next)
    if (elementsOf(next.bands.find((b) => b.id === target.id) ?? target).length > before) {
      setSelection({ band: target.id, index: before })
    }
  }

  return (
    <div className="grid gap-4 lg:grid-cols-[minmax(0,1fr)_20rem]">
      <div className="min-w-0 space-y-3">
        <div
          role="toolbar"
          aria-label={t('reports.designer.toolbar')}
          className="flex flex-wrap items-center gap-2"
        >
          {ELEMENT_TYPES.map((type) => (
            <Tool
              key={type}
              size="sm"
              onClick={() => {
                insert(type)
              }}
            >
              <Plus aria-hidden="true" />
              {tl(`reports.element.${type}`)}
            </Tool>
          ))}
          <span className="mx-1 hidden h-6 w-px bg-border sm:block" />
          <Tool
            size="icon"
            aria-label={t('reports.designer.zoomOut')}
            disabled={zoom === ZOOMS[0]}
            onClick={() => {
              setZoom(ZOOMS[Math.max(0, ZOOMS.indexOf(zoom) - 1)] ?? zoom)
            }}
          >
            <Minus aria-hidden="true" />
          </Tool>
          <Tool
            size="icon"
            aria-label={t('reports.designer.zoomIn')}
            disabled={zoom === ZOOMS[ZOOMS.length - 1]}
            onClick={() => {
              setZoom(ZOOMS[Math.min(ZOOMS.length - 1, ZOOMS.indexOf(zoom) + 1)] ?? zoom)
            }}
          >
            <Plus aria-hidden="true" />
          </Tool>
        </div>
        <ReportCanvas
          definition={definition}
          selection={selection}
          zoom={zoom}
          onSelect={setSelection}
          onChange={onChange}
        />
        <p className="text-xs text-muted-foreground">{t('reports.designer.hint')}</p>
        <ReportPreviewPanel definition={definition} params={params} />
      </div>
      <aside className="space-y-4" aria-label={t('reports.designer.panel')}>
        {element && band && selection?.index !== undefined ? (
          <ElementPanel
            element={element}
            fields={fields}
            onPatch={(p) => {
              onChange(updateElement(definition, band.id, selection.index ?? 0, p))
            }}
            onRemove={() => {
              onChange(removeElement(definition, band.id, selection.index ?? 0))
              setSelection({ band: band.id })
            }}
          />
        ) : band ? (
          <BandPanel
            band={band}
            onPatch={(p) => {
              onChange(updateBand(definition, band.id, p))
            }}
            onRemove={() => {
              if (
                bandHasElements(band) &&
                !globalThis.confirm(t('reports.designer.removeBandConfirm'))
              )
                return
              onChange(removeBand(definition, band.id))
              setSelection(undefined)
            }}
          />
        ) : (
          <p className="text-sm text-muted-foreground">{t('reports.designer.selectHint')}</p>
        )}
        <BandsPanel definition={definition} onChange={onChange} />
        <FieldsPanel
          fields={fields}
          onInsert={(f) => {
            insert('field', f)
          }}
        />
        <GroupsPanel definition={definition} fields={fields} onChange={onChange} />
        <DataPanel definition={definition} onChange={onChange} />
        <PagePanel definition={definition} onChange={onChange} />
      </aside>
    </div>
  )
}

function Panel({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="space-y-3 rounded-lg border bg-card p-3">
      <h2 className="text-sm font-semibold">{title}</h2>
      {children}
    </section>
  )
}

function NumberField({
  label,
  value,
  onChange,
  min = 0,
  max = 1000,
  step = 1,
}: {
  label: string
  value: number | undefined
  onChange: (n: number) => void
  min?: number
  max?: number
  step?: number
}) {
  const id = useId()
  return (
    <div className="grid gap-1">
      <Label htmlFor={id} className="text-xs">
        {label}
      </Label>
      <Input
        id={id}
        type="number"
        inputMode="decimal"
        className="h-11"
        min={min}
        max={max}
        step={step}
        value={value ?? ''}
        onChange={(e) => {
          const n = e.target.valueAsNumber
          if (!Number.isNaN(n)) onChange(Math.min(max, Math.max(min, n)))
        }}
      />
    </div>
  )
}

function TextField({
  label,
  value,
  onChange,
  list,
}: {
  label: string
  value: string | undefined
  onChange: (s: string) => void
  list?: string
}) {
  const id = useId()
  return (
    <div className="grid gap-1">
      <Label htmlFor={id} className="text-xs">
        {label}
      </Label>
      <Input
        id={id}
        className="h-11"
        list={list}
        value={value ?? ''}
        onChange={(e) => {
          onChange(e.target.value)
        }}
      />
    </div>
  )
}

function SelectField<T extends string>({
  label,
  value,
  options,
  onChange,
}: {
  label: string
  value: T | undefined
  options: { value: T; label: string }[]
  onChange: (v: T) => void
}) {
  const id = useId()
  return (
    <div className="grid gap-1">
      <Label htmlFor={id} className="text-xs">
        {label}
      </Label>
      <NativeSelect
        id={id}
        className="h-11"
        value={value ?? options[0]?.value}
        onChange={(e) => {
          onChange(e.target.value as T)
        }}
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </NativeSelect>
    </div>
  )
}

function CheckField({
  label,
  checked,
  onChange,
}: {
  label: string
  checked: boolean
  onChange: (b: boolean) => void
}) {
  const id = useId()
  return (
    <div className="flex min-h-11 items-center gap-2">
      <input
        id={id}
        type="checkbox"
        className="size-5"
        checked={checked}
        onChange={(e) => {
          onChange(e.target.checked)
        }}
      />
      <Label htmlFor={id}>{label}</Label>
    </div>
  )
}

function SubreportFields({
  element,
  fields,
  onPatch,
}: {
  element: ReportElement
  fields: string[]
  onPatch: (p: Partial<ReportElement>) => void
}) {
  const { t } = useTranslation()
  const reports = useQuery(reportsQueryOptions)
  const child = useQuery({
    ...reportQueryOptions(element.reportId ?? ''),
    enabled: !!element.reportId,
  })
  const params = child.data?.definition.parameters ?? []
  return (
    <>
      <SelectField
        label={t('reports.props.subreport')}
        value={element.reportId ?? ''}
        options={[
          { value: '', label: t('reports.props.subreportNone') },
          ...(reports.data ?? []).map((r) => ({ value: r.id, label: r.name })),
        ]}
        onChange={(reportId) => {
          onPatch({ reportId, linkField: undefined, linkParam: undefined })
        }}
      />
      <SelectField
        label={t('reports.props.linkParam')}
        value={element.linkParam ?? ''}
        options={[
          { value: '', label: t('reports.props.linkNone') },
          ...params.map((p) => ({ value: p.name, label: `@${p.name}` })),
        ]}
        onChange={(linkParam) => {
          onPatch(
            linkParam === ''
              ? { linkParam: undefined, linkField: undefined }
              : { linkParam, linkField: element.linkField ?? fields[0] },
          )
        }}
      />
      {element.linkParam && (
        <SelectField
          label={t('reports.props.linkField')}
          value={element.linkField ?? ''}
          options={fields.map((f) => ({ value: f, label: f }))}
          onChange={(linkField) => {
            onPatch({ linkField })
          }}
        />
      )}
      <p className="text-xs text-muted-foreground">{t('reports.props.subreportHint')}</p>
    </>
  )
}

function ElementPanel({
  element,
  fields,
  onPatch,
  onRemove,
}: {
  element: ReportElement
  fields: string[]
  onPatch: (p: Partial<ReportElement>) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const listId = useId()
  const hasText = element.type !== 'line' && element.type !== 'box' && element.type !== 'subreport'
  return (
    <Panel title={tl(`reports.element.${element.type}`)}>
      <datalist id={listId}>
        {fields.map((f) => (
          <option key={f} value={f} />
        ))}
      </datalist>
      {element.type === 'text' && (
        <TextField
          label={t('reports.props.text')}
          value={element.text}
          onChange={(text) => {
            onPatch({ text })
          }}
        />
      )}
      {(element.type === 'field' || element.type === 'summary') && (
        <TextField
          label={t('reports.props.field')}
          value={element.field}
          list={listId}
          onChange={(field) => {
            onPatch({ field })
          }}
        />
      )}
      {element.type === 'subreport' && (
        <SubreportFields element={element} fields={fields} onPatch={onPatch} />
      )}
      {element.type === 'expression' && (
        <TextField
          label={t('reports.props.expr')}
          value={element.expr}
          onChange={(expr) => {
            onPatch({ expr })
          }}
        />
      )}
      {element.type === 'summary' && (
        <>
          <SelectField
            label={t('reports.props.fn')}
            value={element.fn}
            options={(['sum', 'count', 'avg', 'min', 'max'] as const).map((v) => ({
              value: v,
              label: tl(`reports.fn.${v}`),
            }))}
            onChange={(fn) => {
              onPatch({ fn })
            }}
          />
          <SelectField
            label={t('reports.props.scope')}
            value={element.scope}
            options={[
              { value: 'group', label: t('reports.scope.group') },
              { value: 'report', label: t('reports.scope.report') },
            ]}
            onChange={(scope) => {
              onPatch({ scope })
            }}
          />
        </>
      )}
      <div className="grid grid-cols-2 gap-2">
        <NumberField
          label={t('reports.props.x')}
          value={element.x}
          step={0.5}
          onChange={(x) => {
            onPatch({ x })
          }}
        />
        <NumberField
          label={t('reports.props.y')}
          value={element.y}
          step={0.5}
          onChange={(y) => {
            onPatch({ y })
          }}
        />
        <NumberField
          label={t('reports.props.w')}
          value={element.w}
          min={1}
          step={0.5}
          onChange={(w) => {
            onPatch({ w })
          }}
        />
        <NumberField
          label={t('reports.props.h')}
          value={element.h}
          min={element.type === 'line' ? 0 : 1}
          step={0.5}
          onChange={(h) => {
            onPatch({ h })
          }}
        />
      </div>
      {hasText && (
        <>
          <SelectField
            label={t('reports.props.align')}
            value={element.align}
            options={[
              { value: 'left', label: t('reports.align.left') },
              { value: 'center', label: t('reports.align.center') },
              { value: 'right', label: t('reports.align.right') },
            ]}
            onChange={(align) => {
              onPatch({ align })
            }}
          />
          <div className="grid grid-cols-2 gap-2">
            <NumberField
              label={t('reports.props.size')}
              value={element.size ?? 10}
              min={5}
              max={72}
              onChange={(size) => {
                onPatch({ size })
              }}
            />
            <NumberField
              label={t('reports.props.decimals')}
              value={element.decimals}
              max={10}
              onChange={(decimals) => {
                onPatch({ decimals })
              }}
            />
          </div>
          <CheckField
            label={t('reports.props.bold')}
            checked={element.bold ?? false}
            onChange={(bold) => {
              onPatch({ bold })
            }}
          />
          <ElementStyleFields
            element={element}
            numeric={
              element.type === 'field' ||
              element.type === 'summary' ||
              element.type === 'expression'
            }
            onPatch={onPatch}
          />
        </>
      )}
      {!hasText && element.type !== 'subreport' && (
        <ElementStyleFields element={element} numeric={false} onPatch={onPatch} />
      )}
      <TextField
        label={t('reports.props.visibleIf')}
        value={element.visibleIf}
        onChange={(visibleIf) => {
          onPatch({ visibleIf })
        }}
      />
      <Tool className="w-full" onClick={onRemove}>
        <Trash2 aria-hidden="true" />
        {t('reports.designer.removeElement')}
      </Tool>
    </Panel>
  )
}

function BandPanel({
  band,
  onPatch,
  onRemove,
}: {
  band: ReportDefinition['bands'][number]
  onPatch: (p: Partial<ReportDefinition['bands'][number]>) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  return (
    <Panel title={tl(`reports.band.${band.type}`)}>
      <NumberField
        label={t('reports.props.height')}
        value={band.height}
        step={0.5}
        onChange={(height) => {
          onPatch({ height })
        }}
      />
      <TextField
        label={t('reports.props.visibleIf')}
        value={band.visibleIf}
        onChange={(visibleIf) => {
          onPatch({ visibleIf })
        }}
      />
      <Tool className="w-full" onClick={onRemove}>
        <Trash2 aria-hidden="true" />
        {t('reports.designer.removeBand')}
      </Tool>
    </Panel>
  )
}

function BandsPanel({ definition, onChange }: DesignerProps) {
  const { t } = useTranslation()
  const addable = addableBands(definition)
  if (addable.length === 0) return null
  return (
    <Panel title={t('reports.designer.addBand')}>
      <div className="flex flex-wrap gap-2">
        {addable.map((a) => (
          <Tool
            key={`${a.type}:${a.group ?? ''}`}
            size="sm"
            onClick={() => {
              onChange(addBand(definition, a.type, a.group))
            }}
          >
            <Plus aria-hidden="true" />
            {tl(`reports.band.${a.type}`)}
            {a.group ? `: ${a.group}` : ''}
          </Tool>
        ))}
      </div>
    </Panel>
  )
}

function FieldsPanel({ fields, onInsert }: { fields: string[]; onInsert: (f: string) => void }) {
  const { t } = useTranslation()
  return (
    <Panel title={t('reports.designer.fields')}>
      {fields.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('reports.designer.noFields')}</p>
      ) : (
        <ul className="flex flex-wrap gap-2">
          {fields.map((f) => (
            <li key={f}>
              <Tool
                size="sm"
                onClick={() => {
                  onInsert(f)
                }}
              >
                {f}
              </Tool>
            </li>
          ))}
        </ul>
      )}
    </Panel>
  )
}

function GroupsPanel({ definition, fields, onChange }: DesignerProps & { fields: string[] }) {
  const { t } = useTranslation()
  const [field, setField] = useState('')
  const listId = useId()
  const groups = definition.groups ?? []
  return (
    <Panel title={t('reports.designer.groups')}>
      <datalist id={listId}>
        {fields.map((f) => (
          <option key={f} value={f} />
        ))}
      </datalist>
      {groups.map((g) => (
        <div key={g.name} className="space-y-1 rounded-md border p-2">
          <div className="flex items-center justify-between gap-2">
            <span className="truncate text-sm font-medium">{g.field}</span>
            <Tool
              size="icon"
              aria-label={t('reports.designer.removeGroup', { name: g.field })}
              onClick={() => {
                onChange(removeGroup(definition, g.name))
              }}
            >
              <Trash2 aria-hidden="true" />
            </Tool>
          </div>
          <SelectField
            label={t('reports.props.sort')}
            value={g.sort}
            options={[
              { value: 'asc', label: t('reports.sort.asc') },
              { value: 'desc', label: t('reports.sort.desc') },
            ]}
            onChange={(sort) => {
              onChange(updateGroup(definition, g.name, { sort }))
            }}
          />
          <CheckField
            label={t('reports.props.pageBreakBefore')}
            checked={g.pageBreakBefore ?? false}
            onChange={(v) => {
              onChange(updateGroup(definition, g.name, { pageBreakBefore: v }))
            }}
          />
          <CheckField
            label={t('reports.props.pageBreakAfter')}
            checked={g.pageBreakAfter ?? false}
            onChange={(v) => {
              onChange(updateGroup(definition, g.name, { pageBreakAfter: v }))
            }}
          />
          <CheckField
            label={t('reports.props.repeatHeader')}
            checked={g.repeatHeader ?? false}
            onChange={(v) => {
              onChange(updateGroup(definition, g.name, { repeatHeader: v }))
            }}
          />
        </div>
      ))}
      <form
        className="flex gap-2"
        onSubmit={(e) => {
          e.preventDefault()
          onChange(addGroup(definition, field))
          setField('')
        }}
      >
        <Input
          className="h-11"
          list={listId}
          value={field}
          aria-label={t('reports.designer.groupField')}
          placeholder={t('reports.designer.groupField')}
          onChange={(e) => {
            setField(e.target.value)
          }}
        />
        <Tool type="submit" disabled={field.trim() === ''}>
          <Plus aria-hidden="true" />
          {t('reports.designer.addGroup')}
        </Tool>
      </form>
    </Panel>
  )
}

function PagePanel({ definition, onChange }: DesignerProps) {
  const { t } = useTranslation()
  const page = definition.page
  const margins = page.margins ?? {}
  const setMargin = (side: 'top' | 'right' | 'bottom' | 'left', v: number) => {
    onChange({ ...definition, page: { ...page, margins: { ...margins, [side]: v } } })
  }
  return (
    <Panel title={t('reports.designer.page')}>
      <SelectField
        label={t('reports.props.pageSize')}
        value={page.size}
        options={(['A4', 'A3', 'A5', 'Letter', 'Legal'] as const).map((v) => ({
          value: v,
          label: v,
        }))}
        onChange={(size) => {
          onChange({ ...definition, page: { ...page, size } })
        }}
      />
      <SelectField
        label={t('reports.props.orientation')}
        value={page.orientation}
        options={[
          { value: 'portrait', label: t('reports.orientation.portrait') },
          { value: 'landscape', label: t('reports.orientation.landscape') },
        ]}
        onChange={(orientation) => {
          onChange({ ...definition, page: { ...page, orientation } })
        }}
      />
      <div className="grid grid-cols-2 gap-2">
        {(['top', 'right', 'bottom', 'left'] as const).map((side) => (
          <NumberField
            key={side}
            label={tl(`reports.margin.${side}`)}
            value={margins[side] ?? 15}
            max={100}
            onChange={(v) => {
              setMargin(side, v)
            }}
          />
        ))}
      </div>
    </Panel>
  )
}

function DataPanel({ definition, onChange }: DesignerProps) {
  const { t } = useTranslation()
  const queryId = useId()
  const [text, setText] = useState(() =>
    JSON.stringify(definition.datasets[0]?.query ?? {}, null, 2),
  )
  const [invalid, setInvalid] = useState(false)
  const params = definition.parameters ?? []
  const setParams = (parameters: NonNullable<ReportDefinition['parameters']>) => {
    onChange({ ...definition, parameters })
  }
  return (
    <Panel title={t('reports.designer.data')}>
      <DatasetPicker
        query={definition.datasets[0]?.query}
        onChange={(query) => {
          setText(JSON.stringify(query, null, 2))
          onChange({
            ...definition,
            datasets: [{ name: definition.datasets[0]?.name ?? 'main', query }],
          })
        }}
      />
      <details className="grid gap-1">
        <summary className="min-h-11 cursor-pointer py-3 text-xs">
          {t('reports.designer.advancedQuery')}
        </summary>
        <div className="grid gap-1">
          <Label htmlFor={queryId} className="text-xs">
            {t('reports.designer.query')}
          </Label>
          <textarea
            id={queryId}
            rows={8}
            spellCheck={false}
            aria-invalid={invalid}
            className="w-full rounded-md border border-input bg-transparent p-2 font-mono text-xs"
            value={text}
            onChange={(e) => {
              setText(e.target.value)
              try {
                const q = JSON.parse(e.target.value) as unknown
                if (typeof q !== 'object' || q === null || Array.isArray(q))
                  throw new Error('object')
                setInvalid(false)
                onChange({
                  ...definition,
                  datasets: [
                    {
                      name: definition.datasets[0]?.name ?? 'main',
                      query: q as Record<string, unknown>,
                    },
                  ],
                })
              } catch {
                setInvalid(true)
              }
            }}
          />
          {invalid && (
            <p role="alert" className="text-xs text-destructive">
              {t('reports.designer.queryInvalid')}
            </p>
          )}
          <p className="text-xs text-muted-foreground">{t('reports.designer.queryHint')}</p>
        </div>
      </details>
      <h3 className="text-xs font-semibold">{t('reports.designer.parameters')}</h3>
      {params.map((p, i) => (
        <div key={p.name} className="space-y-1 rounded-md border p-2">
          <div className="flex items-center justify-between gap-2">
            <span className="truncate text-sm font-medium">@{p.name}</span>
            <Tool
              size="icon"
              aria-label={t('reports.designer.removeParameter', { name: p.name })}
              onClick={() => {
                setParams(params.filter((_, j) => j !== i))
              }}
            >
              <Trash2 aria-hidden="true" />
            </Tool>
          </div>
          <SelectField
            label={t('reports.props.paramType')}
            value={p.type}
            options={(['string', 'number', 'date', 'boolean'] as const).map((v) => ({
              value: v,
              label: tl(`reports.paramType.${v}`),
            }))}
            onChange={(type) => {
              setParams(params.map((x, j) => (j === i ? { ...x, type } : x)))
            }}
          />
          <TextField
            label={t('reports.props.paramDefault')}
            value={
              typeof p.default === 'string' || typeof p.default === 'number'
                ? String(p.default)
                : ''
            }
            onChange={(v) => {
              setParams(
                params.map((x, j) =>
                  j === i
                    ? { ...x, default: v === '' ? undefined : p.type === 'number' ? Number(v) : v }
                    : x,
                ),
              )
            }}
          />
        </div>
      ))}
      <ParameterAdder
        taken={params.map((p) => p.name)}
        onAdd={(name) => {
          setParams([...params, { name, type: 'string' }])
        }}
      />
    </Panel>
  )
}

function ParameterAdder({ taken, onAdd }: { taken: string[]; onAdd: (name: string) => void }) {
  const { t } = useTranslation()
  const [name, setName] = useState('')
  const valid = /^[a-z][a-z0-9_]{0,62}$/.test(name) && !taken.includes(name)
  return (
    <form
      className="flex gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (valid) {
          onAdd(name)
          setName('')
        }
      }}
    >
      <Input
        className="h-11"
        value={name}
        aria-label={t('reports.designer.parameterName')}
        placeholder={t('reports.designer.parameterName')}
        onChange={(e) => {
          setName(e.target.value)
        }}
      />
      <Tool type="submit" disabled={!valid}>
        <Plus aria-hidden="true" />
        {t('reports.designer.addParameter')}
      </Tool>
    </form>
  )
}
