// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { BarChart3, Database, Eye, MousePointerSquareDashed, Rows3, Table2 } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import type { TableSizes } from '@/components/ui/table-sizes'
import { cn } from '@/lib/utils'
import { createFormatter } from '@/viz/format'
import type { Cell } from '@/viz/types'

import { DrillBlock } from './drill-block'
import { showsData } from './block-viz'
import { isObjectDrag, type DragPayload, type Point } from './dnd'
import { findKey, mergedValues, parseItem } from './merge'
import { dropRing, useDragScroller, useDropTarget } from './dnd-context'
import { blockLabel } from './labels'
import {
  bandContent,
  DROP_STRIP,
  findQuery,
  moveBlock,
  pageLayout,
  resizeBlock,
  SECTION_HEADER,
  settleBlock,
  snap,
  takesData,
  type BlockSpec,
  type DocumentBlock,
  type DocumentDefinition,
  type DocumentReport,
  type DocumentSection,
  type PageLayout,
} from './model'
import { fitScale, sectionValues, type SortDir } from './shape'
import { useQueryResult, useQueryResults } from './use-results'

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
  /** A ribbon item was dropped on the page (or in a section band) at a point of it. */
  onDropSpec?: (spec: BlockSpec, at: Point, sectionId?: string) => void
  /** An object was dropped on empty page space (or in a section band). */
  onDropObject?: (payload: DragPayload, at: Point, sectionId?: string) => void
  /** A column header's sort menu was used. */
  onSortField?: (blockId: string, field: string, dir: SortDir | undefined) => void
  /** Columns or rows of a table block were resized. */
  onResizeTable?: (blockId: string, sizes: TableSizes) => void
  /** A dimension was dropped on the section strip: make a section of it. */
  onDropSection?: (payload: DragPayload) => void
  /** A dimension was dropped on a section's header: section by it instead. */
  onSetSectionDimension?: (sectionId: string, payload: DragPayload) => void
  selectedSectionId?: string
  onSelectSection?: (sectionId: string) => void
  /** Whether a dragged object is a dimension (the strip takes only those). */
  isDimension?: (payload: DragPayload) => boolean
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
  onSortField,
  onResizeTable,
  onDropSection,
  onSetSectionDimension,
  selectedSectionId,
  onSelectSection,
  isDimension,
  hasQueries = false,
  onOpenQueries,
}: CanvasProps) {
  const { t } = useTranslation()
  const scroller = useRef<HTMLDivElement | null>(null)
  const scrollRef = useDragScroller()
  const size = useSize(scroller)
  // Sections previewed with every value while designing, and the layout frozen during a drag.
  const [previewAll, setPreviewAll] = useState<ReadonlySet<string>>(new Set())
  const [counts, setCounts] = useState<Record<string, number>>({})
  const [frozen, setFrozen] = useState<PageLayout | undefined>()
  const sections = useMemo(() => report.sections ?? [], [report.sections])
  const repeats = useMemo(
    () =>
      Object.fromEntries(
        sections.filter((s) => previewAll.has(s.id)).map((s) => [s.id, counts[s.id] ?? 1]),
      ),
    [sections, previewAll, counts],
  )
  const layout = frozen ?? pageLayout(report, { strip: !readOnly, repeats })
  const free = report.blocks.filter(
    (b) => !b.sectionId || !sections.some((s) => s.id === b.sectionId),
  )
  const gestureStart = () => {
    setFrozen(pageLayout(report, { strip: !readOnly, repeats }))
    onGestureStart()
  }
  const gestureEnd = (blockId?: string) => {
    if (blockId && frozen) {
      const next = settleBlock(definition, report.id, blockId, frozen)
      if (next !== definition) onChange(next)
    }
    setFrozen(undefined)
    onGestureEnd()
  }
  // The page fills the available area and grows past it with its blocks.
  const need = Math.max(...report.blocks.map((b) => b.x + b.w + 64), 0)
  const width = Math.max(size.w, need)
  // Reading has no gestures, so a page wider than the screen is scaled to fit it instead of
  // scrolling sideways; designing keeps full size so touch targets stay usable.
  const scale = fitScale(readOnly, need, size.w)
  const pageRef = useRef<HTMLDivElement | null>(null)
  const pageHeight = usePageHeight(pageRef, scale !== 1)
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    accepts: (p) => p.type === 'spec' || isObjectDrag(p),
    onDrop: (p, at, el) => {
      const r = el.getBoundingClientRect()
      const point = { x: Math.max(0, at.x - r.left), y: Math.max(0, at.y - r.top) }
      if (p.type === 'spec') onDropSpec?.(p.spec, point)
      else onDropObject?.(p, point)
    },
  })
  const blockProps = {
    definition,
    reportId: report.id,
    onSelect,
    onGestureStart: gestureStart,
    onChange,
    onGestureEnd: gestureEnd,
    onDropField,
    onInsertField,
    onSortField,
    onResizeTable,
  }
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
        style={
          scale === 1
            ? undefined
            : {
                width: width * scale,
                height: pageHeight === undefined ? undefined : pageHeight * scale,
              }
        }
      >
        <div
          ref={(el) => {
            pageRef.current = el
            dropRef(el)
          }}
          role="group"
          aria-label={t('documents.editor.canvas')}
          data-testid="document-page"
          className={cn(
            'paper relative flex flex-col bg-white text-foreground shadow-sm ring-1 ring-border',
            dropRing(drop),
          )}
          style={{
            width,
            minHeight: size.h,
            ...(scale === 1 ? {} : { transform: `scale(${scale})`, transformOrigin: 'top left' }),
          }}
          onPointerDown={(e) => {
            if (e.target === e.currentTarget) onSelect(undefined)
          }}
        >
          {report.blocks.length === 0 && sections.length === 0 && (
            <EmptyPage hasQueries={hasQueries} readOnly={readOnly} onOpenQueries={onOpenQueries} />
          )}
          {/* The page header: blocks outside any section. */}
          <div
            data-testid="page-header"
            className="relative shrink-0"
            style={{ height: sections.length > 0 || !readOnly ? layout.headerHeight : 0 }}
            onPointerDown={(e) => {
              if (e.target === e.currentTarget) onSelect(undefined)
            }}
          >
            {free.map((b) => (
              <BlockView
                key={b.id}
                block={b}
                selected={b.id === selectedId}
                readOnly={readOnly}
                {...blockProps}
              />
            ))}
          </div>
          {!readOnly && (
            <SectionStrip
              hasQueries={hasQueries}
              isDimension={isDimension}
              onDrop={onDropSection}
            />
          )}
          {sections.map((section) => (
            <SectionBand
              key={section.id}
              section={section}
              definition={definition}
              report={report}
              selectedId={selectedId}
              selected={section.id === selectedSectionId}
              readOnly={readOnly}
              previewAll={previewAll.has(section.id)}
              onTogglePreview={() => {
                setPreviewAll((cur) => {
                  const next = new Set(cur)
                  if (!next.delete(section.id)) next.add(section.id)
                  return next
                })
              }}
              onCount={(n) => {
                setCounts((cur) => (cur[section.id] === n ? cur : { ...cur, [section.id]: n }))
              }}
              onSelectSection={onSelectSection}
              onDropSpec={onDropSpec}
              onDropObject={onDropObject}
              onSetDimension={onSetSectionDimension}
              isDimension={isDimension}
              blockProps={blockProps}
            />
          ))}
        </div>
      </div>
    </div>
  )
}

/** The page header's drop zone: a dimension dropped here makes a section. */
function SectionStrip({
  hasQueries,
  isDimension,
  onDrop,
}: {
  hasQueries: boolean
  isDimension?: (p: DragPayload) => boolean
  onDrop?: (p: DragPayload) => void
}) {
  const { t } = useTranslation()
  const [ref, drop] = useDropTarget<HTMLDivElement>({
    priority: 1,
    accepts: (p) => isObjectDrag(p) && (isDimension?.(p) ?? true),
    onDrop: (p) => {
      onDrop?.(p)
    },
  })
  return (
    <div
      ref={ref}
      data-testid="section-strip"
      style={{ height: DROP_STRIP }}
      className={cn(
        'mx-2 flex shrink-0 items-center justify-center gap-2 rounded-md border border-dashed text-xs text-muted-foreground',
        dropRing(drop),
      )}
    >
      <Rows3 aria-hidden="true" className="size-4 text-brand" />
      <span className="truncate">
        {t('documents.sections.dropStrip')}
        {hasQueries ? '' : ` (${t('documents.onboarding.startTitle')})`}
      </span>
    </div>
  )
}

interface BandProps {
  section: DocumentSection
  definition: DocumentDefinition
  report: DocumentReport
  selectedId: string | undefined
  selected: boolean
  readOnly: boolean
  previewAll: boolean
  onTogglePreview: () => void
  onCount: (n: number) => void
  onSelectSection?: (id: string) => void
  onDropSpec?: CanvasProps['onDropSpec']
  onDropObject?: CanvasProps['onDropObject']
  onSetDimension?: CanvasProps['onSetSectionDimension']
  isDimension?: CanvasProps['isDimension']
  blockProps: Omit<BlockViewProps, 'block' | 'selected' | 'readOnly'>
}

/**
 * A section band. While designing it shows the blocks once, for the first
 * value, and says how many values repeat it; reading mode (and the preview
 * button) shows one copy per value, each starting a page when the section
 * breaks.
 */
function SectionBand({
  section,
  definition,
  report,
  selectedId,
  selected,
  readOnly,
  previewAll,
  onTogglePreview,
  onCount,
  onSelectSection,
  onDropSpec,
  onDropObject,
  onSetDimension,
  isDimension,
  blockProps,
}: BandProps) {
  const { t, i18n } = useTranslation()
  const stored = section.queryId ? findQuery(definition, section.queryId) : undefined
  const own = useQueryResult(stored, undefined, undefined, undefined, section.id)
  // A section over a merged dimension takes its values from every query it merges.
  const ref = parseItem(section.dimension, section.queryId)
  const key = ref.kind === 'merged' ? findKey(definition.mergeKeys, ref.name) : undefined
  const merged = useQueryResults(
    key?.fields.map((f) => findQuery(definition, f.queryId)) ?? [],
    undefined,
    section.id,
  )
  const result = useMemo(() => {
    if (!key) return own.data
    const byQuery = new Map(key.fields.map((f, i) => [f.queryId, merged.data[i]]))
    const m = mergedValues(key, byQuery)
    if (!m.column) return undefined
    return {
      columns: [{ ...m.column, name: section.dimension }],
      data: [m.values],
      rowCount: m.values.length,
      truncated: false,
    }
  }, [key, own.data, merged.data, section.dimension])
  const values = useMemo(
    () => sectionValues(result, section.dimension, section.sort),
    [result, section.dimension, section.sort],
  )
  useEffect(() => {
    onCount(values.length)
  }, [values.length, onCount])
  const column = result?.columns.find((c) => c.name === section.dimension)
  const format = (v: Cell | undefined) => {
    if (v === undefined) return t('documents.sections.noValues')
    if (v === null) return '\u2014'
    return column ? createFormatter(column, i18n.language)(v) : String(v)
  }
  // Without data the band still shows its blocks once, unfiltered.
  const copies: (Cell | undefined)[] = values.length > 0 ? values : [undefined]
  const all = readOnly || previewAll
  const shown = all ? copies : copies.slice(0, 1)
  const blocks = report.blocks.filter((b) => b.sectionId === section.id)
  const content = bandContent(report, section.id)
  const contentRef = useRef<HTMLDivElement | null>(null)
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    priority: 1,
    accepts: (p) => p.type === 'spec' || isObjectDrag(p),
    onDrop: (p, at) => {
      const r = contentRef.current?.getBoundingClientRect()
      const point = { x: Math.max(0, at.x - (r?.left ?? 0)), y: Math.max(0, at.y - (r?.top ?? 0)) }
      if (p.type === 'spec') onDropSpec?.(p.spec, point, section.id)
      else onDropObject?.(p, point, section.id)
    },
  })
  const [headRef, head] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    priority: 2,
    accepts: (p) => isObjectDrag(p) && (isDimension?.(p) ?? true),
    onDrop: (p) => {
      onSetDimension?.(section.id, p)
    },
  })
  return (
    <section
      aria-label={t('documents.sections.band', { dimension: section.dimension })}
      data-testid={`section-${section.id}`}
      className={cn('relative shrink-0 border-y border-dashed', selected && 'bg-primary/5')}
    >
      {shown.map((value, i) => {
        const editable = !readOnly && i === 0
        return (
          <div
            key={i === 0 ? 'first' : String(value)}
            data-testid={i === 0 ? `section-${section.id}-first` : `section-${section.id}-repeat`}
            className={cn(section.break && 'break-before-page')}
          >
            <div
              ref={i === 0 ? headRef : undefined}
              style={{ height: SECTION_HEADER }}
              className={cn(
                'flex items-center gap-2 bg-muted/60 px-2 text-xs',
                i === 0 && dropRing(head),
              )}
            >
              <button
                type="button"
                aria-current={selected ? 'true' : undefined}
                disabled={readOnly || !onSelectSection}
                onClick={() => {
                  onSelectSection?.(section.id)
                }}
                className="flex min-h-11 min-w-0 touch-manipulation items-center gap-2 rounded-md px-1 text-left font-semibold outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-default"
              >
                <Rows3 aria-hidden="true" className="size-4 shrink-0 text-brand" />
                <span className="truncate">
                  {t('documents.sections.header', {
                    dimension: column ? (column.label ?? column.name) : section.dimension,
                    value: format(value),
                  })}
                </span>
              </button>
              {i === 0 && values.length > 0 && (
                <span
                  data-testid={`section-${section.id}-count`}
                  className="shrink-0 rounded-full bg-brand/15 px-2 py-0.5 font-medium text-brand"
                >
                  {t('documents.sections.values', { n: values.length })}
                </span>
              )}
              {i === 0 && !readOnly && values.length > 1 && (
                <Button
                  variant="ghost"
                  className="ml-auto min-h-11 shrink-0 text-xs"
                  aria-pressed={previewAll}
                  onClick={onTogglePreview}
                >
                  <Eye aria-hidden="true" />
                  {previewAll
                    ? t('documents.sections.previewFirst')
                    : t('documents.sections.previewAll')}
                </Button>
              )}
            </div>
            <div
              ref={(el) => {
                if (i === 0) {
                  contentRef.current = el
                  dropRef(el)
                }
              }}
              className={cn('relative', editable && dropRing(drop))}
              style={{ height: content }}
            >
              {blocks.length === 0 && i === 0 && !readOnly && (
                <p className="absolute top-3 left-3 text-xs text-muted-foreground">
                  {t('documents.sections.empty')}
                </p>
              )}
              {blocks.map((b) => (
                <BlockView
                  key={b.id}
                  block={b}
                  selected={editable && b.id === selectedId}
                  readOnly={!editable}
                  sectionValue={
                    value === undefined
                      ? undefined
                      : { field: section.dimension, value, queryId: section.queryId }
                  }
                  {...blockProps}
                />
              ))}
            </div>
          </div>
        )
      })}
    </section>
  )
}

/** The unscaled height of the page; undefined until measured. */
function usePageHeight(ref: React.RefObject<HTMLElement | null>, active: boolean) {
  const [h, setH] = useState<number | undefined>()
  useEffect(() => {
    const el = ref.current
    if (!el || !active) return
    const measure = () => {
      setH(el.offsetHeight)
    }
    measure()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => {
      ro.disconnect()
    }
  }, [ref, active])
  return h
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

interface BlockViewProps extends Pick<
  CanvasProps,
  'definition' | 'onSelect' | 'onChange' | 'onDropField' | 'onInsertField' | 'readOnly'
> {
  block: DocumentBlock
  reportId: string
  selected: boolean
  onGestureStart: () => void
  onGestureEnd: (blockId?: string) => void
  onSortField?: CanvasProps['onSortField']
  onResizeTable?: CanvasProps['onResizeTable']
  /** The block repeats in a section: it shows the rows of this value only. */
  sectionValue?: { field: string; value: Cell; queryId?: string | undefined }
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
  onSortField,
  onResizeTable,
  sectionValue,
}: BlockViewProps) {
  useTranslation()
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    priority: 1,
    accepts: (p) => isObjectDrag(p) && takesData(block),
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
    const kind = drag.current.kind
    drag.current = null
    // Only a move can carry a block over a section band.
    onGestureEnd(kind === 'move' ? block.id : undefined)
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
        readOnly
          ? 'cursor-default'
          : // A touch that starts in a scrolling table or chart would pan it and cancel the
            // block drag (touch-action stops at the nearest scroll container).
            'cursor-move [&_.overflow-auto]:touch-none',
        selected ? 'border-primary ring-2 ring-primary' : 'border-border',
        drop.over
          ? 'bg-primary/10 outline-2 outline-primary'
          : drop.canDrop && 'outline-2 -outline-offset-2 outline-primary/60 outline-dashed',
      )}
      style={{ left: block.x, top: block.y, width: block.w, height: block.h, zIndex: block.z ?? 0 }}
    >
      {withData ? (
        <DrillBlock
          definition={definition}
          block={block}
          readOnly={readOnly}
          selected={selected}
          sectionValue={sectionValue}
          onSort={(field, dir) => {
            onSortField?.(block.id, field, dir)
          }}
          onResize={(sizes) => {
            onResizeTable?.(block.id, sizes)
          }}
          onInsert={(p, index) => {
            onSelect(block.id)
            onInsertField?.(block.id, p, index)
          }}
        />
      ) : (
        <BlockPlaceholder block={block} label={label} readOnly={readOnly} />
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

/** A block with nothing to show yet: it says what is missing instead of standing blank. */
function BlockPlaceholder({
  block,
  label,
  readOnly,
}: {
  block: DocumentBlock
  label: string
  readOnly: boolean
}) {
  const { t } = useTranslation()
  if (block.type === 'cell') {
    const raw = block.formula ?? block.text ?? ''
    const missing = block.kind === 'number' && raw === ''
    return (
      <div className="flex h-full flex-col justify-center px-3">
        <span className="text-[10px] font-medium text-muted-foreground uppercase">{label}</span>
        {missing ? (
          <span className="text-[11px] text-muted-foreground">
            {t(readOnly ? 'documents.canvas.noData' : 'documents.canvas.dropMeasure')}
          </span>
        ) : (
          <span className="truncate text-base font-semibold">{raw || '\u00a0'}</span>
        )}
      </div>
    )
  }
  const Icon = block.type === 'table' ? Table2 : BarChart3
  const hint =
    block.type === 'chart'
      ? 'documents.canvas.dropChart'
      : block.kind === 'cross'
        ? 'documents.canvas.dropCross'
        : 'documents.canvas.dropHere'
  return (
    <div className="flex h-full flex-col gap-2 p-3">
      <div className="flex items-center gap-1.5 font-medium">
        <Icon aria-hidden="true" className="size-3.5 text-muted-foreground" />
        <span className="truncate">{label}</span>
      </div>
      <div className="flex min-h-0 flex-1 items-center justify-center rounded-md border border-dashed p-2 text-center">
        <p className="text-[11px] text-muted-foreground">
          {t(readOnly ? 'documents.canvas.noData' : hint)}
        </p>
      </div>
    </div>
  )
}
