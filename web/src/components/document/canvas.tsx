// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { BarChart3, Table2 } from 'lucide-react'
import { useRef } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { BlockData } from './block-data'
import { showsData } from './block-viz'
import { FIELD_MIME, readDroppedField, type DroppedField } from './drag'
import { blockLabel } from './labels'
import {
  moveBlock,
  resizeBlock,
  snap,
  type DocumentBlock,
  type DocumentDefinition,
  type DocumentReport,
} from './model'

interface CanvasProps {
  definition: DocumentDefinition
  report: DocumentReport
  selectedId: string | undefined
  readOnly: boolean
  onSelect: (blockId: string | undefined) => void
  /** Called once when a drag or a keyboard burst starts: record an undo step. */
  onGestureStart: () => void
  /** Called with the changed document while the gesture runs. */
  onChange: (d: DocumentDefinition) => void
  onGestureEnd: () => void
  /** An object dragged from the data panel was dropped on a block. */
  onDropField?: (blockId: string, field: DroppedField) => void
}

interface Drag {
  kind: 'move' | 'resize'
  sx: number
  sy: number
  x: number
  y: number
  w: number
  h: number
}

/**
 * The free-form page. Blocks move and resize with pointer events (mouse,
 * touch and pen alike) and snap to the grid; arrow keys nudge the selected
 * block by one grid step (Shift: ten) and Alt+arrows resize it.
 */
export function DocumentCanvas({
  definition,
  report,
  selectedId,
  readOnly,
  onSelect,
  onGestureStart,
  onChange,
  onGestureEnd,
  onDropField,
}: CanvasProps) {
  const { t } = useTranslation()
  const width = Math.max(960, ...report.blocks.map((b) => b.x + b.w + 64))
  const height = Math.max(520, ...report.blocks.map((b) => b.y + b.h + 64))
  return (
    <div
      className="min-h-0 flex-1 overflow-auto rounded-lg border bg-muted/40 p-3"
      data-testid="document-canvas"
      onPointerDown={(e) => {
        if (e.target === e.currentTarget) onSelect(undefined)
      }}
    >
      <div
        role="group"
        aria-label={t('documents.editor.canvas')}
        className="relative bg-white shadow-sm ring-1 ring-border"
        style={{ width, height }}
        onPointerDown={(e) => {
          if (e.target === e.currentTarget) onSelect(undefined)
        }}
      >
        {report.blocks.length === 0 && (
          <p className="absolute top-6 left-6 text-sm text-muted-foreground">
            {t('documents.editor.canvasEmpty')}
          </p>
        )}
        {report.blocks.map((b) => (
          <BlockView
            key={b.id}
            block={b}
            definition={definition}
            reportId={report.id}
            selected={b.id === selectedId}
            readOnly={readOnly}
            onSelect={onSelect}
            onGestureStart={onGestureStart}
            onChange={onChange}
            onGestureEnd={onGestureEnd}
            onDropField={onDropField}
          />
        ))}
      </div>
    </div>
  )
}

interface BlockViewProps extends Omit<CanvasProps, 'report' | 'selectedId'> {
  block: DocumentBlock
  reportId: string
  selected: boolean
}

function BlockView({
  block,
  definition,
  reportId,
  selected,
  readOnly,
  onSelect,
  onGestureStart,
  onChange,
  onGestureEnd,
  onDropField,
}: BlockViewProps) {
  useTranslation()
  const drag = useRef<Drag | null>(null)
  const label = blockLabel(block)
  const withData = showsData(definition, block)

  const start = (kind: Drag['kind'], e: React.PointerEvent) => {
    e.stopPropagation()
    onSelect(block.id)
    if (readOnly) return
    e.currentTarget.setPointerCapture(e.pointerId)
    drag.current = {
      kind,
      sx: e.clientX,
      sy: e.clientY,
      x: block.x,
      y: block.y,
      w: block.w,
      h: block.h,
    }
    onGestureStart()
  }
  const move = (e: React.PointerEvent) => {
    const d = drag.current
    if (!d) return
    const dx = e.clientX - d.sx
    const dy = e.clientY - d.sy
    onChange(
      d.kind === 'move'
        ? moveBlock(definition, reportId, block.id, snap(d.x + dx), snap(d.y + dy))
        : resizeBlock(definition, reportId, block.id, snap(d.w + dx), snap(d.h + dy)),
    )
  }
  const end = () => {
    if (!drag.current) return
    drag.current = null
    onGestureEnd()
  }
  const key = (e: React.KeyboardEvent) => {
    if (readOnly) return
    const step = e.shiftKey ? 80 : 8
    const dx = e.key === 'ArrowRight' ? step : e.key === 'ArrowLeft' ? -step : 0
    const dy = e.key === 'ArrowDown' ? step : e.key === 'ArrowUp' ? -step : 0
    if (!dx && !dy) return
    e.preventDefault()
    onGestureStart()
    onChange(
      e.altKey
        ? resizeBlock(definition, reportId, block.id, block.w + dx, block.h + dy)
        : moveBlock(definition, reportId, block.id, block.x + dx, block.y + dy),
    )
    onGestureEnd()
  }

  return (
    // The role is a button or, with data inside, a group; both take focus and keys.
    // eslint-disable-next-line jsx-a11y/no-static-element-interactions
    <div
      // A block with data holds a table or chart, so it cannot be a button (nested controls).
      role={withData ? 'group' : 'button'}
      // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
      tabIndex={0}
      aria-label={`${label}: ${block.id}`}
      aria-pressed={withData ? undefined : selected}
      aria-current={withData && selected ? 'true' : undefined}
      data-testid={`block-${block.id}`}
      data-block-id={block.id}
      onPointerDown={(e) => {
        start('move', e)
      }}
      onPointerMove={move}
      onPointerUp={end}
      onPointerCancel={end}
      onKeyDown={key}
      onDragOver={(e) => {
        if (readOnly || !onDropField || !e.dataTransfer.types.includes(FIELD_MIME)) return
        e.preventDefault()
        e.dataTransfer.dropEffect = 'copy'
      }}
      onDrop={(e) => {
        if (readOnly || !onDropField) return
        const field = readDroppedField(e.dataTransfer)
        if (!field) return
        e.preventDefault()
        onSelect(block.id)
        onDropField(block.id, field)
      }}
      onFocus={() => {
        onSelect(block.id)
      }}
      className={cn(
        'absolute touch-none overflow-hidden rounded-md border bg-card text-xs outline-none select-none',
        readOnly ? 'cursor-default' : 'cursor-move',
        selected ? 'border-primary ring-2 ring-primary' : 'border-border',
      )}
      style={{ left: block.x, top: block.y, width: block.w, height: block.h, zIndex: block.z ?? 0 }}
    >
      {withData ? (
        <BlockData definition={definition} block={block} />
      ) : (
        <BlockPlaceholder block={block} label={label} />
      )}
      {selected && !readOnly && (
        <span
          aria-hidden="true"
          data-testid="resize-handle"
          onPointerDown={(e) => {
            start('resize', e)
          }}
          onPointerMove={move}
          onPointerUp={end}
          onPointerCancel={end}
          className="absolute right-0 bottom-0 flex size-11 cursor-nwse-resize touch-none items-end justify-end"
        >
          <span className="size-4 rounded-tl bg-primary" />
        </span>
      )}
    </div>
  )
}

function BlockPlaceholder({ block, label }: { block: DocumentBlock; label: string }) {
  if (block.type === 'cell') {
    const raw = block.formula ?? block.text ?? ''
    const content = raw === '' ? (block.kind === 'number' ? '0' : '\u00a0') : raw
    return (
      <div className="flex h-full flex-col justify-center px-3">
        <span className="text-[10px] font-medium text-muted-foreground uppercase">{label}</span>
        <span className="truncate text-base font-semibold">{content}</span>
      </div>
    )
  }
  const Icon = block.type === 'table' ? Table2 : BarChart3
  return (
    <div className="flex h-full flex-col gap-2 p-3">
      <div className="flex items-center gap-1.5 font-medium">
        <Icon aria-hidden="true" className="size-3.5 text-muted-foreground" />
        <span className="truncate">{label}</span>
      </div>
      {block.type === 'table' ? (
        <div className="grid flex-1 content-start gap-1.5" aria-hidden="true">
          <div className="h-3 rounded-sm bg-brand/80" />
          {[0, 1, 2, 3].map((i) => (
            <div key={i} className="h-2.5 rounded-sm bg-muted" />
          ))}
        </div>
      ) : (
        <div className="flex flex-1 items-end gap-2" aria-hidden="true">
          {['h-2/5', 'h-3/5', 'h-1/3', 'h-4/5'].map((h) => (
            <div key={h} className={cn('flex-1 rounded-t-sm bg-brand/70', h)} />
          ))}
        </div>
      )}
    </div>
  )
}
