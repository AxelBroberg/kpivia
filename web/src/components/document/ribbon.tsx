// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  BringToFront,
  ChartArea,
  ChartBar,
  ChartCandlestick,
  ChartColumn,
  ChartLine,
  ChartNoAxesCombined,
  ChartPie,
  ChartScatter,
  ClipboardPaste,
  Copy,
  CopyPlus,
  Grid2x2,
  Grid3x3,
  ArrowDownWideNarrow,
  CircleHelp,
  FileText,
  Layers,
  Hash,
  Replace,
  Rows3,
  SendToBack,
  SeparatorHorizontal,
  Sigma,
  Table2,
  TextCursorInput,
  Trash2,
  Trophy,
  Type,
  type LucideIcon,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { useDraggable } from './dnd-context'
import { kindLabel, tl } from './labels'
import type { BlockSpec } from './model'

interface RibbonButtonProps {
  icon: LucideIcon
  label: string
  title?: string
  disabled?: boolean
  /** A block kind: the button can be dragged onto the page to create it there. */
  spec?: BlockSpec
  onClick: () => void
}

const NO_SPEC: BlockSpec = { type: 'cell', kind: 'blank' }

/** A real button with a 44 px target, a visible label and no hover-only behaviour; tap adds, drag places. */
function RibbonButton({ icon: Icon, label, title, disabled, spec, onClick }: RibbonButtonProps) {
  const drag = useDraggable(
    { type: 'spec', spec: spec ?? NO_SPEC },
    label,
    (disabled ?? false) || !spec,
  )
  return (
    <button
      type="button"
      aria-label={label}
      title={title ?? label}
      disabled={disabled}
      onClick={onClick}
      {...drag}
      className={cn(
        'flex min-h-11 min-w-11 touch-manipulation flex-col items-center justify-center gap-0.5 rounded-md px-1.5 py-1 text-[11px] leading-tight outline-none select-none [-webkit-touch-callout:none]',
        'hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-40',
      )}
    >
      <Icon aria-hidden="true" className="size-5 text-brand" />
      <span className="max-w-16 text-center break-words">{label}</span>
    </button>
  )
}

function Group({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div
      role="group"
      aria-label={label}
      className="flex shrink-0 snap-start flex-col border-r px-2 last:border-r-0"
    >
      <div className="flex flex-1 items-start gap-0.5">{children}</div>
      <div aria-hidden="true" className="text-center text-[10px] text-muted-foreground uppercase">
        {label}
      </div>
    </div>
  )
}

const TABLES: [string, LucideIcon][] = [
  ['vertical', Table2],
  ['horizontal', Rows3],
  ['cross', Grid3x3],
  ['form', TextCursorInput],
]
const CHARTS: [string, LucideIcon][] = [
  ['column', ChartColumn],
  ['line', ChartLine],
  ['bar', ChartBar],
  ['area', ChartArea],
  ['combined', ChartNoAxesCombined],
  ['scatter', ChartScatter],
  ['waterfall', ChartCandlestick],
  ['pie', ChartPie],
]

export interface RibbonActions {
  add: (spec: BlockSpec) => void
  addSection: () => void
  toggleBreak: () => void
  sort: () => void
  rank: () => void
  turnInto: () => void
  copy: () => void
  paste: () => void
  duplicate: () => void
  remove: () => void
  position: () => void
  front: () => void
  back: () => void
  /** Opens the prompts of the document. */
  prompts?: () => void
  /** Opens the drill hierarchies of the document. */
  hierarchies?: () => void
  /** Opens the page setup (size, orientation, margins, header and footer) of the report. */
  pageSetup?: () => void
}

interface RibbonProps {
  actions: RibbonActions
  hasSelection: boolean
  /** The selected block is a table or chart, which can be sorted and ranked. */
  canAnalyse: boolean
  canPaste: boolean
  hasSections: boolean
  disabled: boolean
}

/** Short names for the chart and table kinds on the ribbon ("Vertical", not "Vertical table"). */
const shortName = (kind: string) => tl(`documents.short.${kind}`)

export function Ribbon({
  actions,
  hasSelection,
  canAnalyse,
  canPaste,
  hasSections,
  disabled,
}: RibbonProps) {
  const { t } = useTranslation()
  return (
    <div
      role="toolbar"
      aria-label={t('documents.editor.ribbon')}
      className="flex w-full max-w-full min-w-0 snap-x snap-proximity overflow-x-auto overscroll-x-contain border-b bg-card py-1"
    >
      <Group label={t('documents.ribbon.table')}>
        {TABLES.map(([kind, icon]) => (
          <RibbonButton
            key={kind}
            icon={icon}
            label={shortName(kind)}
            title={kindLabel(kind)}
            disabled={disabled}
            spec={{ type: 'table', kind }}
            onClick={() => {
              actions.add({ type: 'table', kind })
            }}
          />
        ))}
      </Group>
      <Group label={t('documents.ribbon.chart')}>
        {CHARTS.map(([kind, icon]) => (
          <RibbonButton
            key={kind}
            icon={icon}
            label={shortName(kind)}
            title={kindLabel(kind)}
            disabled={disabled}
            spec={{ type: 'chart', kind }}
            onClick={() => {
              actions.add({ type: 'chart', kind })
            }}
          />
        ))}
      </Group>
      <Group label={t('documents.ribbon.cell')}>
        <RibbonButton
          icon={Type}
          label={t('documents.ribbon.text')}
          disabled={disabled}
          spec={{ type: 'cell', kind: 'blank' }}
          onClick={() => {
            actions.add({ type: 'cell', kind: 'blank' })
          }}
        />
        <RibbonButton
          icon={Hash}
          label={t('documents.ribbon.number')}
          disabled={disabled}
          spec={{ type: 'cell', kind: 'number' }}
          onClick={() => {
            actions.add({ type: 'cell', kind: 'number' })
          }}
        />
        <RibbonButton
          icon={Sigma}
          label={t('documents.ribbon.formula')}
          disabled={disabled}
          spec={{ type: 'cell', kind: 'formula' }}
          onClick={() => {
            actions.add({ type: 'cell', kind: 'formula' })
          }}
        />
      </Group>
      <Group label={t('documents.ribbon.section')}>
        <RibbonButton
          icon={Rows3}
          label={t('documents.ribbon.section_add')}
          disabled={disabled}
          onClick={actions.addSection}
        />
        <RibbonButton
          icon={SeparatorHorizontal}
          label={t('documents.ribbon.break')}
          disabled={disabled || !hasSections}
          onClick={actions.toggleBreak}
        />
      </Group>
      <Group label={t('documents.ribbon.analyse')}>
        <RibbonButton
          icon={ArrowDownWideNarrow}
          label={t('documents.ribbon.sort')}
          title={t('documents.ribbon.sortHint')}
          disabled={disabled || !canAnalyse}
          onClick={actions.sort}
        />
        <RibbonButton
          icon={Trophy}
          label={t('documents.ribbon.rank')}
          title={t('documents.ribbon.sortHint')}
          disabled={disabled || !canAnalyse}
          onClick={actions.rank}
        />
      </Group>
      <Group label={t('documents.ribbon.tools')}>
        <RibbonButton
          icon={Replace}
          label={t('documents.ribbon.turnInto')}
          disabled={disabled || !hasSelection}
          onClick={actions.turnInto}
        />
        <RibbonButton
          icon={Copy}
          label={t('documents.ribbon.copy')}
          disabled={disabled || !hasSelection}
          onClick={actions.copy}
        />
        <RibbonButton
          icon={ClipboardPaste}
          label={t('documents.ribbon.paste')}
          disabled={disabled || !canPaste}
          onClick={actions.paste}
        />
        <RibbonButton
          icon={CopyPlus}
          label={t('documents.ribbon.duplicate')}
          disabled={disabled || !hasSelection}
          onClick={actions.duplicate}
        />
        <RibbonButton
          icon={Trash2}
          label={t('documents.ribbon.delete')}
          disabled={disabled || !hasSelection}
          onClick={actions.remove}
        />
      </Group>
      {actions.prompts && (
        <Group label={t('documents.prompts.ribbon')}>
          <RibbonButton
            icon={CircleHelp}
            label={t('documents.prompts.open')}
            title={t('documents.prompts.manageBody')}
            disabled={disabled}
            onClick={actions.prompts}
          />
        </Group>
      )}
      {actions.hierarchies && (
        <Group label={t('documents.hierarchies.ribbon')}>
          <RibbonButton
            icon={Layers}
            label={t('documents.hierarchies.open')}
            title={t('documents.hierarchies.intro')}
            disabled={disabled}
            onClick={actions.hierarchies}
          />
        </Group>
      )}
      {actions.pageSetup && (
        <Group label={t('documents.print.ribbon')}>
          <RibbonButton
            icon={FileText}
            label={t('documents.print.setup')}
            title={t('documents.print.intro')}
            disabled={disabled}
            onClick={actions.pageSetup}
          />
        </Group>
      )}
      <Group label={t('documents.ribbon.layout')}>
        <RibbonButton
          icon={Grid2x2}
          label={t('documents.ribbon.position')}
          title={t('documents.ribbon.positionHint')}
          disabled={disabled || !hasSelection}
          onClick={actions.position}
        />
        <RibbonButton
          icon={BringToFront}
          label={t('documents.ribbon.front')}
          disabled={disabled || !hasSelection}
          onClick={actions.front}
        />
        <RibbonButton
          icon={SendToBack}
          label={t('documents.ribbon.back')}
          disabled={disabled || !hasSelection}
          onClick={actions.back}
        />
      </Group>
    </div>
  )
}
