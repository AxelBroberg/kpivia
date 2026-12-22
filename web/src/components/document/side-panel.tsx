// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

const STEP = 16
const MAX_WIDTH = 720

/** No panel takes more than this share of the window, so the page stays usable. */
const maxWidth = () => Math.min(MAX_WIDTH, Math.round(window.innerWidth * 0.4))

function readWidth(key: string): number | undefined {
  try {
    const n = Number(localStorage.getItem(key))
    return Number.isFinite(n) && n > 0 ? n : undefined
  } catch {
    return undefined
  }
}

function storeWidth(key: string, width: number | undefined) {
  try {
    if (width === undefined) localStorage.removeItem(key)
    else localStorage.setItem(key, String(width))
  } catch {
    // Not persisted.
  }
}

interface SidePanelProps {
  label: string
  /** Where this browser remembers the chosen width. */
  storageKey: string
  defaultWidth: number
  minWidth: number
  children: React.ReactNode
}

/**
 * A panel on the right of the editor, resized by dragging its left edge or with
 * the arrow keys. A double tap on the edge goes back to the default width.
 */
export function SidePanel({ label, storageKey, defaultWidth, minWidth, children }: SidePanelProps) {
  const { t } = useTranslation()
  const [chosen, setChosen] = useState(() => readWidth(storageKey))
  const drag = useRef<{ x: number; width: number; last?: number } | null>(null)
  const clamp = (w: number) => Math.round(Math.min(Math.max(w, minWidth), maxWidth()))
  const width = clamp(chosen ?? defaultWidth)

  const set = (w: number | undefined) => {
    setChosen(w)
    storeWidth(storageKey, w)
  }
  const end = () => {
    const last = drag.current?.last
    drag.current = null
    if (last !== undefined) storeWidth(storageKey, last)
  }

  return (
    <div className="relative flex shrink-0" style={{ width }}>
      {/* A focusable separator is the ARIA pattern for a window splitter. */}
      {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions */}
      <div
        role="separator"
        aria-orientation="vertical"
        aria-label={t('documents.editor.resizePanel', { name: label })}
        aria-valuenow={width}
        aria-valuemin={minWidth}
        aria-valuemax={maxWidth()}
        // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
        tabIndex={0}
        className="group absolute inset-y-0 -left-1.5 z-20 flex w-3 cursor-col-resize touch-none items-center justify-center outline-none pointer-coarse:-left-3 pointer-coarse:w-6"
        onPointerDown={(e) => {
          e.preventDefault()
          e.currentTarget.setPointerCapture(e.pointerId)
          drag.current = { x: e.clientX, width }
        }}
        onPointerMove={(e) => {
          const d = drag.current
          if (!d) return
          d.last = clamp(d.width + d.x - e.clientX)
          setChosen(d.last)
        }}
        onPointerUp={end}
        onPointerCancel={end}
        onDoubleClick={() => {
          set(undefined)
        }}
        onKeyDown={(e) => {
          const next = {
            ArrowLeft: width + STEP,
            ArrowRight: width - STEP,
            Home: minWidth,
            End: maxWidth(),
          }[e.key]
          if (next === undefined) return
          e.preventDefault()
          set(clamp(next))
        }}
      >
        <span
          aria-hidden="true"
          className="h-10 w-1 rounded-full bg-border group-hover:bg-primary group-focus-visible:bg-primary group-active:bg-primary"
        />
      </div>
      <aside aria-label={label} className="flex min-w-0 flex-1 flex-col overflow-y-auto border-l">
        {children}
      </aside>
    </div>
  )
}
