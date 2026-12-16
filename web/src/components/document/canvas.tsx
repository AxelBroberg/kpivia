// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { BarChart3, Database, MousePointerSquareDashed, Table2 } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { BlockData } from './block-data'
import { showsData } from './block-viz'
import type { DragPayload, Point } from './dnd'
import { dropRing, useDragScroller, useDropTarget } from './dnd-context'
import { blockLabel } from './labels'
import {
  moveBlock,
  resizeBlock,
  snap,
  takesData,
  type BlockSpec,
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
  onDropField?: (blockId: string, payload: DragPayload) => void
  /** An object or column was dropped on a block's header: insert it at this index. */
  onInsertField?: (blockId: string, payload: DragPayload, index: number) => void
  /** A ribbon item was dropped on the page at a point of the page. */
  onDropSpec?: (spec: BlockSpec, at: Point) => void
  /** An object was dropped on empty page space. */
  onDropObject?: (payload: DragPayload, at: Point) => void
  /** The document has queries; the empty page then asks for objects instead of a query. */
  hasQueries?: boolean
  onOpenQueries?: () => void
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
  onInsertField,
  onDropSpec,
  onDropObject,
  hasQueries = false,
  onOpenQueries,
}: CanvasProps) {
  const { t } = useTranslation()
  const scroller = useRef<HTMLDivElement | null>(null)
  const scrollRef = useDragScroller()
  const size = useSize(scroller)
  // The page fills the available area and grows past it with its blocks.
  const width = Math.max(size.w, ...report.blocks.map((b) => b.x + b.w + 64))
  const height = Math.max(size.h, ...report.blocks.map((b) => b.y + b.h + 64))
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    accepts: (p) => p.type === 'spec' || p.type === 'object',
    onDrop: (p, at, el) => {
      const r = el.getBoundingClientRect()
      const point = { x: Math.max(0, at.x - r.left), y: Math.max(0, at.y - r.top) }
      if (p.type === 'spec') onDropSpec?.(p.spec, point)
      else onDropObject?.(p, point)
    },
  })
  return (
    <div
      ref={(el) => {
        scroller.current = el
        scrollRef(el)
      }}
      className="min-h-0 flex-1 overflow-auto rounded-lg border bg-muted/40 p-3"
      data-testid="document-canvas"
      onPointerDown={(e) => {
        if (e.target === e.currentTarget) onSelect(undefined)
      }}
    >
      <div
        ref={dropRef}
        role="group"
        aria-label={t('documents.editor.canvas')}
        data-testid="document-page"
        className={cn('relative bg-white shadow-sm ring-1 ring-border', dropRing(drop))}
        style={{ width, height }}
        onPointerDown={(e) => {
          if (e.target === e.currentTarget) onSelect(undefined)
        }}
      >
        {report.blocks.length === 0 && (
          <EmptyPage hasQueries={hasQueries} readOnly={readOnly} onOpenQueries={onOpenQueries} />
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
            onInsertField={onInsertField}
          />
        ))}
      </div>
    </div>
  )
}

/** The size of an element's content box, kept up to date. */
function useSize(ref: React.RefObject<HTMLElement | null>) {
  const [size, setSize] = useState({ w: 960, h: 520 })
  useEffect(() => {
    const el = ref.current
    if (!el) return
    // The scroll container has 12 px of padding on each side.
    const measure = () => {
      setSize({ w: Math.max(320, el.clientWidth - 24), h: Math.max(320, el.clientHeight - 24) })
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => {
      ro.disconnect()
    }
  }, [ref])
  return size
}

function EmptyPage({
  hasQueries,
  readOnly,
  onOpenQueries,
}: {
  hasQueries: boolean
  readOnly: boolean
  onOpenQueries?: () => void
}) {
  const { t } = useTranslation()
  if (readOnly) {
    return (
      <p className="absolute top-6 left-6 text-sm text-muted-foreground">
        {t('documents.editor.canvasEmpty')}
      </p>
    )
  }
  return (
    <div
      data-testid="canvas-empty"
      className="pointer-events-none absolute inset-0 flex items-center justify-center p-6"
    >
      <div className="pointer-events-auto grid max-w-md justify-items-center gap-3 rounded-xl border-2 border-dashed p-8 text-center">
        {hasQueries ? (
          <MousePointerSquareDashed aria-hidden="true" className="size-10 text-brand" />
        ) : (
          <Database aria-hidden="true" className="size-10 text-brand" />
        )}
        <h2 className="text-lg font-semibold">
          {hasQueries ? t('documents.onboarding.dropTitle') : t('documents.onboarding.startTitle')}
        </h2>
        <p className="text-sm text-muted-foreground">
          {hasQueries ? t('documents.onboarding.dropBody') : t('documents.onboarding.startBody')}
        </p>
        {!hasQueries && onOpenQueries && (
          <Button className="min-h-11" onClick={onOpenQueries}>
            <Database aria-hidden="true" />
            {t('documents.onboarding.chooseData')}
          </Button>
        )}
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
  onInsertField,
}: BlockViewProps) {
  useTranslation()
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    priority: 1,
    accepts: (p) => p.type === 'object' && takesData(block),
    onDrop: (p) => {
      onSelect(block.id)
      onDropField?.(block.id, p)
    },
  })
  const drag = useRef<Drag | null>(null)
  const label = blockLabel(block)
  const withData = showsData(definition, block)

  const start = (kind: Drag['kind'], e: React.PointerEvent) => {
    e.stopPropagation()
    onSelect(block.id)
    // A header inside the block has its own drag (reorder); it does not move the block.
    if (readOnly || (e.target as HTMLElement).closest('[data-draggable]')) return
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
      ref={dropRef}
      onPointerDown={(e) => {
        start('move', e)
      }}
      onPointerMove={move}
      onPointerUp={end}
      onPointerCancel={end}
      onKeyDown={key}
      onFocus={() => {
        onSelect(block.id)
      }}
      className={cn(
        'absolute touch-none overflow-hidden rounded-md border bg-card text-xs outline-none select-none',
        readOnly ? 'cursor-default' : 'cursor-move',
        selected ? 'border-primary ring-2 ring-primary' : 'border-border',
        drop.over
          ? 'bg-primary/10 outline-2 outline-primary'
          : drop.canDrop && 'outline-2 -outline-offset-2 outline-primary/60 outline-dashed',
      )}
      style={{ left: block.x, top: block.y, width: block.w, height: block.h, zIndex: block.z ?? 0 }}
    >
      {withData ? (
        <BlockData
          definition={definition}
          block={block}
          readOnly={readOnly}
          onInsert={(p, index) => {
            onSelect(block.id)
            onInsertField?.(block.id, p, index)
          }}
        />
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
  const { t } = useTranslation()
  if (block.type === 'cell') {
    const raw = block.formula ?? block.text ?? ''
    const content = raw === '' ? (block.kind === 'number' ? '0' : '\u00a0') : raw
    return (
      <div className="flex h-full flex-col justify-center px-3">
        <span className="text-[10px] font-medium text-muted-foreground uppercase">{label}</span>
        <span className="truncate text-base font-semibold">{content}</span>
        {block.kind === 'number' && raw === '' && (
          <span className="truncate text-[10px] text-muted-foreground">
            {t('documents.canvas.dropMeasure')}
          </span>
        )}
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
      <p className="text-[11px] text-muted-foreground">{t('documents.canvas.dropHere')}</p>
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
