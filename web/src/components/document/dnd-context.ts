// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Context and hooks of the pointer-event drag and drop (the provider is in dnd-react.tsx). */

import { createContext, useCallback, useContext, useEffect, useId, useRef, useState } from 'react'

import type { DragPayload, Point } from './dnd'

export interface Entry {
  el: () => HTMLElement | null
  accepts: (p: DragPayload) => boolean
  onDrop: (p: DragPayload, at: Point, el: HTMLElement) => void
  priority: () => number
}

export interface Active {
  payload: DragPayload
  label: string
}

export interface Api {
  active: Active | null
  overId: string | undefined
  register: (id: string, entry: Entry) => () => void
  registerScroller: (el: HTMLElement) => () => void
  start: (e: React.PointerEvent, payload: DragPayload, label: string) => void
}

const noop = () => undefined
export const DndContext = createContext<Api>({
  active: null,
  overId: undefined,
  register: () => noop,
  registerScroller: () => noop,
  start: noop,
})

/** The payload being dragged, if a drag is on. */
export const useDragging = () => useContext(DndContext).active?.payload

/** Props that make an element a drag source; spread them on a button or row. */
export function useDraggable(payload: DragPayload, label: string, disabled = false) {
  const { start } = useContext(DndContext)
  return {
    draggable: false as const,
    'data-draggable': disabled ? undefined : 'true',
    onPointerDown: (e: React.PointerEvent) => {
      if (disabled) return
      start(e, payload, label)
    },
    onContextMenu: (e: React.MouseEvent) => {
      // A long press on touch opens the context menu; it would cancel the drag.
      if (!disabled && (e.nativeEvent as PointerEvent).pointerType === 'touch') e.preventDefault()
    },
  }
}

interface DropOptions<T extends HTMLElement> {
  accepts: (p: DragPayload) => boolean
  onDrop: (p: DragPayload, at: Point, el: T) => void
  /** Wins over a target below it that contains the same point. */
  priority?: number
  disabled?: boolean
}

/** Makes an element a drop target. `over` is true while a drag it accepts is above it. */
export function useDropTarget<T extends HTMLElement>(options: DropOptions<T>) {
  const id = useId()
  const { register, active, overId } = useContext(DndContext)
  const el = useRef<T | null>(null)
  const latest = useRef(options)
  useEffect(() => {
    latest.current = options
  })
  useEffect(
    () =>
      register(id, {
        el: () => (latest.current.disabled ? null : el.current),
        accepts: (p) => latest.current.accepts(p),
        onDrop: (p, at, node) => {
          latest.current.onDrop(p, at, node as T)
        },
        priority: () => latest.current.priority ?? 0,
      }),
    [id, register],
  )
  const canDrop = Boolean(active && !options.disabled && options.accepts(active.payload))
  const attach = useCallback((node: T | null) => {
    el.current = node
  }, [])
  return [attach, { canDrop, over: canDrop && overId === id }] as const
}

/** Registers a scroll container that scrolls itself while a drag is held near its edge. */
export function useDragScroller() {
  const { registerScroller } = useContext(DndContext)
  const [mounted, setMounted] = useState<HTMLElement | null>(null)
  useEffect(() => (mounted ? registerScroller(mounted) : undefined), [mounted, registerScroller])
  return useCallback((el: HTMLElement | null) => {
    setMounted(el)
  }, [])
}

/** Ring classes for a drop target: dashed while a drag it accepts is on, solid while over it. */
export const dropRing = (t: { canDrop: boolean; over: boolean }) =>
  t.over
    ? 'ring-2 ring-primary bg-primary/10'
    : t.canDrop
      ? 'outline-2 -outline-offset-2 outline-primary/60 outline-dashed'
      : ''
