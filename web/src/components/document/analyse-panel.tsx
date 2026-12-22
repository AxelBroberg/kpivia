// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ArrowDown, ArrowUp, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'

import { assignedFields, MAX_NAME, type DocumentBlock, type DocumentSection } from './model'
import {
  MAX_RANK,
  MAX_SORTS,
  moveSort,
  rankGroups,
  type Ranking,
  type SortDir,
  type SortSpec,
} from './shape'
import type { DataObject } from './objects'
import { readSlots, type Classify } from './slots'

export const SORT_PANEL_ID = 'document-sort-panel'
export const RANK_PANEL_ID = 'document-rank-panel'

interface SortRankProps {
  block: DocumentBlock | undefined
  readOnly: boolean
  objectLabel: (field: string) => string
  classify: Classify
  onSorts: (sorts: SortSpec[]) => void
  onRanking: (ranking: Ranking | undefined) => void
}

/** Per-block sort order (several keys, in order) and Top N / Bottom N ranking by a measure. */
export function SortRankPanel({
  block,
  readOnly,
  objectLabel,
  classify,
  onSorts,
  onRanking,
}: SortRankProps) {
  const { t } = useTranslation()
  if (!block || block.type === 'cell') {
    return (
      <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
        {block ? t('documents.sort.cell') : t('documents.sort.needBlock')}
      </p>
    )
  }
  const sorts = block.sorts ?? []
  const fields = assignedFields(block)
  const measures = fields.filter((f) => block.queryId && classify(block.queryId, f) === 'measure')
  const rank = block.ranking
  const groups = rankGroups(block, readSlots(block, classify), (f) => measures.includes(f))
  const bySum = rank?.by !== 'rows' && groups.length > 0
  const addable = fields.filter((f) => !sorts.some((s) => s.field === f))
  const setDir = (field: string, dir: SortDir) => {
    onSorts(sorts.map((s) => (s.field === field ? { ...s, dir } : s)))
  }
  return (
    <div className="grid gap-3">
      <div id={SORT_PANEL_ID} tabIndex={-1} className="grid gap-2 outline-none">
        <p className="text-xs font-semibold">{t('documents.sort.sortedBy')}</p>
        {sorts.length === 0 ? (
          <p className="text-xs text-muted-foreground">{t('documents.sort.none')}</p>
        ) : (
          <ol aria-label={t('documents.sort.sortedBy')} className="grid gap-1">
            {sorts.map((s, i) => {
              const label = objectLabel(s.field)
              return (
                <li
                  key={s.field}
                  className="flex flex-wrap items-center gap-1 rounded-md border bg-card pl-2"
                >
                  <span className="w-4 text-xs text-muted-foreground tabular-nums">{i + 1}</span>
                  <span className="min-w-0 flex-1 basis-16 truncate text-sm" title={label}>
                    {label}
                  </span>
                  {/* The controls wrap together when the panel is narrow. */}
                  <div className="ml-auto flex items-center">
                    <NativeSelect
                      className="h-11 w-32 shrink-0 pr-0 pl-2"
                      aria-label={t('documents.sort.direction', { name: label })}
                      value={s.dir}
                      disabled={readOnly}
                      onChange={(e) => {
                        setDir(s.field, e.target.value === 'desc' ? 'desc' : 'asc')
                      }}
                    >
                      <option value="asc">{t('documents.sort.asc')}</option>
                      <option value="desc">{t('documents.sort.desc')}</option>
                    </NativeSelect>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-11 shrink-0"
                      disabled={readOnly || i === 0}
                      aria-label={t('documents.sort.up', { name: label })}
                      onClick={() => {
                        onSorts(moveSort(sorts, i, i - 1))
                      }}
                    >
                      <ArrowUp aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-11 shrink-0"
                      disabled={readOnly || i === sorts.length - 1}
                      aria-label={t('documents.sort.down', { name: label })}
                      onClick={() => {
                        onSorts(moveSort(sorts, i, i + 1))
                      }}
                    >
                      <ArrowDown aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className="size-11 shrink-0"
                      disabled={readOnly}
                      aria-label={t('documents.sort.remove', { name: label })}
                      onClick={() => {
                        onSorts(sorts.filter((x) => x.field !== s.field))
                      }}
                    >
                      <Trash2 aria-hidden="true" />
                    </Button>
                  </div>
                </li>
              )
            })}
          </ol>
        )}
        {!readOnly && (
          <NativeSelect
            className="h-11"
            aria-label={t('documents.sort.add')}
            value=""
            disabled={addable.length === 0 || sorts.length >= MAX_SORTS}
            onChange={(e) => {
              if (e.target.value) onSorts([...sorts, { field: e.target.value, dir: 'asc' }])
            }}
          >
            <option value="">{t('documents.sort.add')}</option>
            {addable.map((f) => (
              <option key={f} value={f}>
                {objectLabel(f)}
              </option>
            ))}
          </NativeSelect>
        )}
        {block.type === 'chart' && (
          <p className="text-xs text-muted-foreground">{t('documents.sort.chartHint')}</p>
        )}
      </div>
      <div id={RANK_PANEL_ID} tabIndex={-1} className="grid gap-2 outline-none">
        <p className="text-xs font-semibold">{t('documents.sort.rank')}</p>
        <NativeSelect
          className="h-11"
          aria-label={t('documents.sort.rank')}
          value={rank ? rank.order : ''}
          disabled={readOnly || (measures.length === 0 && !rank)}
          onChange={(e) => {
            const v = e.target.value
            const measure = rank?.measure ?? measures[0]
            if ((v === 'top' || v === 'bottom' || v === 'atLeast') && measure) {
              // A threshold starts by gathering what is under it.
              const others = v === 'atLeast' && rank?.order !== 'atLeast' ? true : rank?.others
              onRanking({ ...rank, measure, n: rank?.n ?? 10, order: v, others: others ?? false })
            } else onRanking(undefined)
          }}
        >
          <option value="">{t('documents.sort.rankOff')}</option>
          <option value="top">{t('documents.sort.rankTop')}</option>
          <option value="bottom">{t('documents.sort.rankBottom')}</option>
          <option value="atLeast">{t('documents.sort.rankAtLeast')}</option>
        </NativeSelect>
        {measures.length === 0 && !rank && (
          <p className="text-xs text-muted-foreground">{t('documents.sort.rankNeedMeasure')}</p>
        )}
        {rank && groups.length > 0 && (
          <NativeSelect
            className="h-11"
            aria-label={t('documents.sort.rankBy')}
            value={rank.by ?? 'sum'}
            disabled={readOnly}
            onChange={(e) => {
              const next = { ...rank }
              delete next.by
              onRanking(e.target.value === 'rows' ? { ...next, by: 'rows' } : next)
            }}
          >
            <option value="sum">
              {t('documents.sort.rankBySum', { name: groups.map(objectLabel).join(' / ') })}
            </option>
            <option value="rows">{t('documents.sort.rankByRows')}</option>
          </NativeSelect>
        )}
        {rank && groups.length > 0 && !bySum && !rank.others && (
          <p className="text-xs text-muted-foreground">{t('documents.sort.rankRowsHint')}</p>
        )}
        {rank && (
          <div className="grid grid-cols-[5rem_minmax(0,1fr)] items-end gap-2">
            {rank.order === 'atLeast' ? (
              <RankMin
                value={rank.min ?? 0}
                disabled={readOnly}
                onChange={(min) => {
                  onRanking({ ...rank, min })
                }}
              />
            ) : (
              <RankCount
                value={rank.n}
                label={t(bySum ? 'documents.sort.rankNGroups' : 'documents.sort.rankN')}
                disabled={readOnly}
                onChange={(n) => {
                  onRanking({ ...rank, n })
                }}
              />
            )}
            <NativeSelect
              className="h-11"
              aria-label={t('documents.sort.rankMeasure')}
              value={rank.measure}
              disabled={readOnly}
              onChange={(e) => {
                onRanking({ ...rank, measure: e.target.value })
              }}
            >
              {(measures.includes(rank.measure) ? measures : [rank.measure, ...measures]).map(
                (m) => (
                  <option key={m} value={m}>
                    {objectLabel(m)}
                  </option>
                ),
              )}
            </NativeSelect>
          </div>
        )}
        {rank && groups.length > 0 && (
          <label className="flex min-h-11 items-center gap-3 text-sm">
            <input
              type="checkbox"
              className="size-5"
              checked={rank.others ?? false}
              disabled={readOnly}
              onChange={(e) => {
                onRanking({ ...rank, others: e.target.checked })
              }}
            />
            {t('documents.sort.rankOthers')}
          </label>
        )}
        {rank?.others && groups.length > 0 && (
          <p className="text-xs text-muted-foreground">{t('documents.sort.rankOthersHint')}</p>
        )}
      </div>
    </div>
  )
}

/** The threshold: typed freely, applied whenever it reads as a number. */
function RankMin({
  value,
  disabled,
  onChange,
}: {
  value: number
  disabled: boolean
  onChange: (min: number) => void
}) {
  const { t } = useTranslation()
  const id = useId()
  const [draft, setDraft] = useState(String(value))
  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="text-xs">
        {t('documents.sort.rankMin')}
      </label>
      <Input
        id={id}
        type="number"
        inputMode="decimal"
        step="any"
        className="h-11"
        value={draft}
        disabled={disabled}
        onChange={(e) => {
          setDraft(e.target.value)
          const n = Number(e.target.value)
          if (e.target.value !== '' && Number.isFinite(n)) onChange(n)
        }}
        onBlur={() => {
          setDraft(String(value))
        }}
      />
    </div>
  )
}

/** The N of Top N: typed freely, applied once it is a whole number from 1 up. */
function RankCount({
  value,
  label,
  disabled,
  onChange,
}: {
  value: number
  label: string
  disabled: boolean
  onChange: (n: number) => void
}) {
  const id = useId()
  const [draft, setDraft] = useState(String(value))
  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="text-xs">
        {label}
      </label>
      <Input
        id={id}
        type="number"
        inputMode="numeric"
        min={1}
        max={MAX_RANK}
        className="h-11"
        value={draft}
        disabled={disabled}
        onChange={(e) => {
          setDraft(e.target.value)
          const n = Math.floor(Number(e.target.value))
          if (e.target.value !== '' && Number.isFinite(n) && n >= 1) onChange(Math.min(n, MAX_RANK))
        }}
        onBlur={() => {
          setDraft(String(value))
        }}
      />
    </div>
  )
}

interface SectionPanelProps {
  section: DocumentSection
  /** The dimensions of the selected query, to point the section at another one. */
  dimensions: readonly DataObject[]
  objectLabel: (field: string) => string
  readOnly: boolean
  onDimension: (field: string) => void
  onSort: (sort: SortDir | undefined) => void
  onBreak: () => void
  onRemove: () => void
}

/** What a selected section repeats over, in which order, and whether each value starts a page. */
export function SectionPanel({
  section,
  dimensions,
  objectLabel,
  readOnly,
  onDimension,
  onSort,
  onBreak,
  onRemove,
}: SectionPanelProps) {
  const { t } = useTranslation()
  const breakId = useId()
  const names = dimensions.map((d) => d.name)
  return (
    <div className="grid gap-2" data-testid="section-panel">
      <NativeSelect
        className="h-11"
        aria-label={t('documents.panel.sectionDimension')}
        value={section.dimension}
        disabled={readOnly}
        onChange={(e) => {
          onDimension(e.target.value)
        }}
      >
        {(names.includes(section.dimension) ? names : [section.dimension, ...names]).map((n) => (
          <option key={n} value={n}>
            {objectLabel(n).slice(0, MAX_NAME)}
          </option>
        ))}
      </NativeSelect>
      <NativeSelect
        className="h-11"
        aria-label={t('documents.panel.sectionSort')}
        value={section.sort ?? ''}
        disabled={readOnly}
        onChange={(e) => {
          onSort(e.target.value === 'asc' ? 'asc' : e.target.value === 'desc' ? 'desc' : undefined)
        }}
      >
        <option value="">{t('documents.sections.unsorted')}</option>
        <option value="asc">{t('documents.sort.asc')}</option>
        <option value="desc">{t('documents.sort.desc')}</option>
      </NativeSelect>
      <label htmlFor={breakId} className="flex min-h-11 items-center gap-3 text-sm">
        <input
          id={breakId}
          type="checkbox"
          className="size-5 accent-primary"
          checked={Boolean(section.break)}
          disabled={readOnly}
          onChange={onBreak}
        />
        {t('documents.panel.sectionBreak')}
      </label>
      <Button
        variant="outline"
        className="min-h-11 justify-start"
        disabled={readOnly}
        onClick={onRemove}
      >
        <Trash2 aria-hidden="true" />
        {t('documents.panel.sectionRemove')}
      </Button>
    </div>
  )
}
