// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ChartStylePanel } from '@/components/format/chart-style-panel'
import { FormatPanel } from '@/components/format/format-panel'
import { RulesEditor } from '@/components/format/rules-editor'
import { TableStylePanel } from '@/components/format/table-style-panel'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import type { DateGranularity, FormatOptions } from '@/viz/format'
import { getVizPalette } from '@/viz/palette'
import { isMeasure, isTemporalType } from '@/viz/result'
import type { Cell, ResultColumn } from '@/viz/types'

import { formatOf, type BlockFormat } from './block-format'
import { CrossStylePanel } from './cross-style-panel'
import { kindLabel } from './labels'
import { compatibleChartKinds, STACKING_KINDS } from './chart-kinds'
import type { BlockSpec, DocumentBlock } from './model'

/** What the Format section knows about the data of the selected block. */
export interface FormatTarget {
  /** The result columns the block shows, in the order of its assignment. */
  columns: readonly ResultColumn[]
  /** A few values of a column by name, for the live preview. */
  sample: (name: string) => readonly Cell[]
  locale: string
}

const GRAINS: readonly DateGranularity[] = [
  'year',
  'quarter',
  'month',
  'week',
  'day',
  'hour',
  'minute',
  'second',
]

function ColumnPicker({
  columns,
  value,
  onChange,
}: {
  columns: readonly ResultColumn[]
  value: string
  onChange: (name: string) => void
}) {
  const { t } = useTranslation()
  if (columns.length < 2) return null
  return (
    <div className="grid gap-1">
      <Label htmlFor="format-column">{t('documents.format.column')}</Label>
      <NativeSelect
        id="format-column"
        value={value}
        onChange={(e) => {
          onChange(e.target.value)
        }}
      >
        {columns.map((c) => (
          <option key={c.name} value={c.name}>
            {c.label ?? c.name}
          </option>
        ))}
      </NativeSelect>
    </div>
  )
}

function DateFormat({
  column,
  value,
  onChange,
}: {
  column: ResultColumn
  value: FormatOptions | undefined
  onChange: (next: FormatOptions | undefined) => void
}) {
  const { t } = useTranslation()
  const id = `fmt-${column.name}-date`
  return (
    <div className="grid gap-1">
      <Label htmlFor={id}>{t('documents.format.date')}</Label>
      <NativeSelect
        id={id}
        value={value?.dateGranularity ?? ''}
        onChange={(e) => {
          const g = GRAINS.find((x) => x === e.target.value)
          onChange(g ? { ...value, dateGranularity: g } : undefined)
        }}
      >
        <option value="">{t('documents.format.dateAuto')}</option>
        {GRAINS.map((g) => (
          <option key={g} value={g}>
            {t(`documents.format.grain.${g}`)}
          </option>
        ))}
      </NativeSelect>
    </div>
  )
}

/**
 * The Format section of the right panel for the selected block: the shared
 * format panels (number format, table style, conditional rules, chart style)
 * edit the block's `format`. Loaded on demand, so it is not in the entry chunk.
 */
export default function BlockFormatSection({
  block,
  target,
  readOnly,
  onFormat,
  onTurnInto,
}: {
  block: DocumentBlock
  target: FormatTarget | undefined
  readOnly: boolean
  onFormat: (next: BlockFormat | undefined) => void
  onTurnInto: (spec: BlockSpec) => void
}) {
  const { t } = useTranslation()
  const f = formatOf(block)
  const [picked, setPicked] = useState<string | undefined>()
  const patch = (p: Partial<BlockFormat>) => {
    onFormat({ ...f, ...p })
  }
  const columns = target?.columns ?? []
  const current = columns.find((c) => c.name === picked) ?? columns[0]
  const setColumnFormat = (name: string, next: FormatOptions | undefined) => {
    const rest = Object.fromEntries(Object.entries(f.format ?? {}).filter(([k]) => k !== name))
    patch({ format: next ? { ...rest, [name]: next } : rest })
  }
  const numberFormat = (c: ResultColumn) =>
    target &&
    (isTemporalType(c.type) ? (
      <DateFormat
        column={c}
        value={f.format?.[c.name]}
        onChange={(next) => {
          setColumnFormat(c.name, next)
        }}
      />
    ) : (
      <FormatPanel
        column={c}
        sample={target.sample(c.name)}
        value={f.format?.[c.name]}
        locale={target.locale}
        onChange={(next) => {
          setColumnFormat(c.name, next)
        }}
      />
    ))

  let body: React.ReactNode
  if (block.type === 'cell' && block.kind !== 'number') {
    body = <p className="text-sm text-muted-foreground">{t('documents.format.cell')}</p>
  } else if (!current) {
    body = (
      <>
        {block.type === 'chart' && <ChartTypeSwitch block={block} onTurnInto={onTurnInto} />}
        <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
          {t('documents.format.noData')}
        </p>
      </>
    )
  } else if (block.type === 'table') {
    const fields = block.kind !== 'cross'
    const crossValue =
      block.kind === 'cross'
        ? columns.find((c) => {
            const v = block.assignment?.values
            return Array.isArray(v) && v[0] === c.name
          })
        : undefined
    body = (
      <>
        <ColumnPicker columns={columns} value={current.name} onChange={setPicked} />
        {numberFormat(current)}
        {block.kind === 'cross' && (
          <CrossStylePanel
            value={f.crossStyle}
            onChange={(next) => {
              patch({ crossStyle: next })
            }}
          />
        )}
        {fields && block.kind === 'vertical' && (
          <TableStylePanel
            columns={[current]}
            // A document table is striped unless the format says otherwise.
            style={{
              columnStyle: f.columnStyle,
              striped: f.striped !== false,
              density: f.density,
              totalsRow: f.totalsRow,
            }}
            onChange={(next) => {
              patch({
                columnStyle: next.columnStyle,
                density: next.density,
                totalsRow: next.totalsRow,
                striped: next.striped ? undefined : false,
              })
            }}
          />
        )}
        {fields && (
          <RulesEditor
            // The column being formatted comes first: a new rule starts on it.
            columns={[current, ...columns.filter((c) => c !== current)]}
            rules={f.conditional ?? []}
            onChange={(rules) => {
              patch({ conditional: rules })
            }}
          />
        )}
        {crossValue && (
          <>
            <p className="text-sm text-muted-foreground">{t('documents.format.crossRules')}</p>
            <RulesEditor
              columns={[crossValue]}
              rules={f.conditional ?? []}
              wholeRow={false}
              onChange={(rules) => {
                patch({ conditional: rules })
              }}
            />
          </>
        )}
      </>
    )
  } else if (block.type === 'chart') {
    const measures = columns.filter((c) => isMeasure(c))
    const target1 = measures.find((c) => c.name === picked) ?? measures[0]
    body = (
      <>
        <ChartTypeSwitch block={block} onTurnInto={onTurnInto} />
        {STACKING_KINDS.has(block.kind) && (
          <div className="grid gap-1">
            <Label htmlFor="format-stack">{t('documents.format.stack')}</Label>
            <NativeSelect
              id="format-stack"
              value={f.stack ?? ''}
              onChange={(e) => {
                const v = e.target.value
                patch({ stack: v === 'none' || v === 'normal' || v === 'percent' ? v : undefined })
              }}
            >
              <option value="">{t('documents.format.dateAuto')}</option>
              <option value="none">{t('documents.format.stackNone')}</option>
              <option value="normal">{t('documents.format.stackNormal')}</option>
              <option value="percent">{t('documents.format.stackPercent')}</option>
            </NativeSelect>
          </div>
        )}
        <ChartStylePanel
          columns={measures}
          palette={getVizPalette()}
          style={f}
          onChange={(next) => {
            patch({
              seriesColors: next.seriesColors,
              valueAxis: next.valueAxis,
              categoryAxis: next.categoryAxis,
              legendPosition: next.legendPosition,
              showLegend: next.showLegend,
              showValues: next.showValues,
            })
          }}
        />
        {target1 && (
          <>
            <ColumnPicker columns={measures} value={target1.name} onChange={setPicked} />
            {numberFormat(target1)}
            <RulesEditor
              // Threshold rules on the measure being formatted colour the marks of the chart.
              columns={[target1]}
              thresholdOnly
              emptyText={t('documents.format.chartRulesEmpty')}
              rules={(f.conditional ?? []).filter((r) => r.column === target1.name)}
              onChange={(rules) => {
                patch({
                  conditional: [
                    ...(f.conditional ?? []).filter((r) => r.column !== target1.name),
                    ...rules,
                  ],
                })
              }}
            />
          </>
        )}
      </>
    )
  } else {
    // A number cell.
    const style = f.columnStyle?.[current.name] ?? {}
    const setStyle = (next: Partial<NonNullable<BlockFormat['columnStyle']>[string]>) => {
      const merged = Object.fromEntries(
        Object.entries({ ...style, ...next }).filter(([, v]: [string, unknown]) => v !== undefined),
      )
      patch({ columnStyle: Object.keys(merged).length ? { [current.name]: merged } : undefined })
    }
    body = (
      <>
        {numberFormat(current)}
        <RulesEditor
          columns={[current]}
          rules={f.conditional ?? []}
          onChange={(rules) => {
            patch({ conditional: rules })
          }}
        />
        <div className="grid gap-3 rounded-lg border p-3">
          <div className="grid gap-1">
            <Label htmlFor="format-cell-align">{t('documents.format.cellAlign')}</Label>
            <NativeSelect
              id="format-cell-align"
              value={style.align ?? ''}
              onChange={(e) => {
                const a = (['left', 'center', 'right'] as const).find((x) => x === e.target.value)
                setStyle({ align: a })
              }}
            >
              <option value="">{t('format.table.alignAuto')}</option>
              <option value="left">{t('format.table.left')}</option>
              <option value="center">{t('format.table.center')}</option>
              <option value="right">{t('format.table.right')}</option>
            </NativeSelect>
          </div>
          <label className="flex min-h-11 items-center gap-2 text-sm">
            <input
              type="checkbox"
              className="size-5"
              // A number is bold unless the format says otherwise.
              checked={style.bold !== false}
              onChange={(e) => {
                setStyle({ bold: e.target.checked ? undefined : false })
              }}
            />
            {t('documents.format.cellBold')}
          </label>
        </div>
      </>
    )
  }
  return (
    <fieldset disabled={readOnly} className="grid min-w-0 gap-3 border-0 p-0">
      {body}
      {block.format && (
        <Button
          type="button"
          variant="outline"
          className="min-h-11"
          onClick={() => {
            onFormat(undefined)
          }}
        >
          {t('documents.format.reset')}
        </Button>
      )}
    </fieldset>
  )
}

function ChartTypeSwitch({
  block,
  onTurnInto,
}: {
  block: DocumentBlock
  onTurnInto: (spec: BlockSpec) => void
}) {
  const { t } = useTranslation()
  const kinds = compatibleChartKinds(block)
  return (
    <div className="grid gap-1">
      <Label htmlFor="format-chart-type">{t('documents.format.chartType')}</Label>
      <NativeSelect
        id="format-chart-type"
        value={block.kind}
        onChange={(e) => {
          const kind = kinds.find((k) => k === e.target.value)
          if (kind) onTurnInto({ type: 'chart', kind })
        }}
      >
        {kinds.map((k) => (
          <option key={k} value={k}>
            {kindLabel(k)}
          </option>
        ))}
      </NativeSelect>
    </div>
  )
}
