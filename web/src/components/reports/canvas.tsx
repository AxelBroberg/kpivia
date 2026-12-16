// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { ReportDefinition } from '@/api/reports'
import { cn } from '@/lib/utils'

import { elementLabel, tl } from './labels'

import {
  contentSize,
  elementsOf,
  orderedBands,
  placeElement,
  removeElement,
  resizeElement,
  type Band,
  type ReportElement,
} from './model'

export interface Selection {
  band: string
  index?: number
}

interface CanvasProps {
  definition: ReportDefinition
  selection: Selection | undefined
  /** Pixels per millimetre. */
  zoom: number
  onSelect: (s: Selection | undefined) => void
  onChange: (d: ReportDefinition) => void
}

/**
 * The page as bands stacked in print order. Elements move and resize with
 * pointer events (mouse, touch and pen alike) and with the keyboard: arrow
 * keys move by 1 mm (5 mm with Shift), Alt+arrows resize, Delete removes.
 */
export function ReportCanvas({ definition, selection, zoom, onSelect, onChange }: CanvasProps) {
  const { t } = useTranslation()
  const { width } = contentSize(definition)
  const bands = orderedBands(definition)
  return (
    <div
      className="overflow-auto rounded-lg border bg-muted/40 p-4"
      data-testid="report-canvas"
      onPointerDown={(e) => {
        if (e.target === e.currentTarget) onSelect(undefined)
      }}
    >
      <div
        className="mx-auto bg-white shadow-sm ring-1 ring-border"
        style={{ width: width * zoom + 56 }}
      >
        {bands.length === 0 && (
          <p className="p-6 text-sm text-muted-foreground">{t('reports.designer.noBands')}</p>
        )}
        {bands.map((band) => (
          <BandRow
            key={band.id}
            band={band}
            definition={definition}
            width={width}
            zoom={zoom}
            selection={selection}
            onSelect={onSelect}
            onChange={onChange}
          />
        ))}
      </div>
    </div>
  )
}

function bandTitle(band: Band) {
  const name = tl(`reports.band.${band.type}`)
  return band.group ? `${name}: ${band.group}` : name
}

interface BandRowProps extends Omit<CanvasProps, 'selection'> {
  band: Band
  width: number
  selection: Selection | undefined
}

function BandRow({ band, definition, width, zoom, selection, onSelect, onChange }: BandRowProps) {
  useTranslation()
  const selected = selection?.band === band.id && selection.index === undefined
  return (
    <div className="flex border-b border-dashed border-border/80">
      <button
        type="button"
        onClick={() => {
          onSelect({ band: band.id })
        }}
        aria-pressed={selected}
        aria-label={bandTitle(band)}
        className={cn(
          'flex min-h-11 w-14 shrink-0 items-center justify-center border-r px-1 text-[10px] leading-tight break-words text-muted-foreground',
          selected ? 'bg-primary text-primary-foreground' : 'bg-muted/60 hover:bg-muted',
        )}
      >
        <span className="rotate-180 truncate [writing-mode:vertical-rl]">{bandTitle(band)}</span>
      </button>
      <div
        data-testid={`band-${band.id}`}
        className="relative bg-white"
        style={{ width: width * zoom, height: Math.max(band.height * zoom, 44) }}
        onPointerDown={(e) => {
          if (e.target === e.currentTarget) onSelect({ band: band.id })
        }}
      >
        <div
          className="pointer-events-none absolute top-0 left-0 border-b border-primary/30"
          style={{ width: width * zoom, height: band.height * zoom }}
          aria-hidden="true"
        />
        {elementsOf(band).map((el, i) => (
          <ElementView
            // Elements have no id; their position in the band is their identity.
            key={i}
            el={el}
            index={i}
            band={band}
            definition={definition}
            zoom={zoom}
            selected={selection?.band === band.id && selection.index === i}
            onSelect={onSelect}
            onChange={onChange}
          />
        ))}
      </div>
    </div>
  )
}

interface ElementViewProps {
  el: ReportElement
  index: number
  band: Band
  definition: ReportDefinition
  zoom: number
  selected: boolean
  onSelect: (s: Selection | undefined) => void
  onChange: (d: ReportDefinition) => void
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

function ElementView({
  el,
  index,
  band,
  definition,
  zoom,
  selected,
  onSelect,
  onChange,
}: ElementViewProps) {
  useTranslation()
  const [drag, setDrag] = useState<Drag | null>(null)
  const label = elementLabel(el)
  const kind = tl(`reports.element.${el.type}`)

  const start = (kind: Drag['kind']) => (e: React.PointerEvent) => {
    e.stopPropagation()
    e.currentTarget.setPointerCapture(e.pointerId)
    setDrag({ kind, sx: e.clientX, sy: e.clientY, x: el.x, y: el.y, w: el.w, h: el.h })
    onSelect({ band: band.id, index })
  }
  const move = (e: React.PointerEvent) => {
    const d = drag
    if (!d) return
    const dx = (e.clientX - d.sx) / zoom
    const dy = (e.clientY - d.sy) / zoom
    onChange(
      d.kind === 'move'
        ? placeElement(definition, band.id, index, d.x + dx, d.y + dy)
        : resizeElement(definition, band.id, index, d.w + dx, d.h + dy),
    )
  }
  const end = () => {
    setDrag(null)
  }
  const key = (e: React.KeyboardEvent) => {
    const step = e.shiftKey ? 5 : 1
    const dx = e.key === 'ArrowRight' ? step : e.key === 'ArrowLeft' ? -step : 0
    const dy = e.key === 'ArrowDown' ? step : e.key === 'ArrowUp' ? -step : 0
    if (dx || dy) {
      e.preventDefault()
      onChange(
        e.altKey
          ? resizeElement(definition, band.id, index, el.w + dx, el.h + dy)
          : placeElement(definition, band.id, index, el.x + dx, el.y + dy),
      )
    } else if (e.key === 'Delete' || e.key === 'Backspace') {
      e.preventDefault()
      onSelect({ band: band.id })
      onChange(removeElement(definition, band.id, index))
    }
  }

  const isLine = el.type === 'line'
  return (
    <div
      role="button"
      tabIndex={0}
      aria-label={`${kind}${label ? `: ${label}` : ''}`}
      aria-pressed={selected}
      data-testid={`element-${band.id}-${String(index)}`}
      onPointerDown={start('move')}
      onPointerMove={move}
      onPointerUp={end}
      onPointerCancel={end}
      onKeyDown={key}
      onFocus={() => {
        onSelect({ band: band.id, index })
      }}
      className={cn(
        'absolute cursor-move touch-none overflow-hidden text-[11px] leading-tight outline-none select-none',
        isLine ? 'border-t border-foreground' : 'border border-dashed border-muted-foreground/60',
        el.type === 'box' && 'border-solid border-foreground',
        selected && 'z-10 ring-2 ring-primary',
        el.bold && 'font-semibold',
        el.italic && 'italic',
        el.font === 'serif' && 'font-serif',
        el.font === 'mono' && 'font-mono',
      )}
      style={{
        left: el.x * zoom,
        top: el.y * zoom,
        width: el.w * zoom,
        height: isLine ? Math.max(el.h * zoom, 8) : el.h * zoom,
        textAlign: el.align,
        color: el.colour,
        backgroundColor: el.fill,
        ...sideBorders(el),
        fontSize: el.size ? Math.max(9, el.size * 0.3528 * zoom * 0.9) : undefined,
      }}
    >
      {label}
      {selected && (
        <span
          aria-hidden="true"
          data-testid="resize-handle"
          onPointerDown={start('resize')}
          onPointerMove={move}
          onPointerUp={end}
          onPointerCancel={end}
          className="absolute right-0 bottom-0 size-6 cursor-nwse-resize touch-none rounded-tl bg-primary"
        />
      )}
    </div>
  )
}

/** Solid borders for the sides an element asks for (`l`, `t`, `r`, `b`). */
function sideBorders(el: ReportElement): React.CSSProperties {
  const b = el.border ?? ''
  if (!b) return {}
  const line = `1px solid ${el.borderColour ?? '#000000'}`
  return {
    borderLeft: b.includes('l') ? line : undefined,
    borderTop: b.includes('t') ? line : undefined,
    borderRight: b.includes('r') ? line : undefined,
    borderBottom: b.includes('b') ? line : undefined,
    borderStyle: 'solid',
  }
}
