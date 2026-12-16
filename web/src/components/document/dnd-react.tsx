// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Pointer-event drag and drop for the document editor. It works with a mouse,
 * a pen and a finger (a finger starts a drag with a short press so that
 * scrolling still works), shows a drag ghost, highlights the drop targets,
 * scrolls registered containers near their edges and cancels with Escape.
 * The decisions are pure functions in dnd.ts; the hooks are in dnd-context.ts.
 */

import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  autoScrollStep,
  distance,
  DRAG_THRESHOLD,
  LONG_PRESS_MS,
  LONG_PRESS_SLOP,
  pickTarget,
  type Box,
  type DragPayload,
  type Point,
} from './dnd'
import { DndContext, type Active, type Api, type Entry } from './dnd-context'

const toBox = (r: DOMRect): Box => ({
  left: r.left,
  top: r.top,
  right: r.right,
  bottom: r.bottom,
})

interface Session {
  payload: DragPayload
  label: string
  start: Point
  last: Point
  touch: boolean
  active: boolean
  timer?: ReturnType<typeof setTimeout>
}

export function DragProvider({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const [active, setActive] = useState<Active | null>(null)
  const [overId, setOverId] = useState<string | undefined>()
  const targets = useRef(new Map<string, Entry>())
  const scrollers = useRef(new Set<HTMLElement>())
  const session = useRef<Session | null>(null)
  const ghost = useRef<HTMLDivElement | null>(null)
  const over = useRef<string | undefined>(undefined)
  const teardown = useRef<(() => void) | null>(null)

  const hit = useCallback((p: Point, payload: DragPayload) => {
    const list = [...targets.current].flatMap(([id, e]) => {
      const el = e.el()
      return el
        ? [
            {
              id,
              box: toBox(el.getBoundingClientRect()),
              priority: e.priority(),
              accepts: e.accepts(payload),
            },
          ]
        : []
    })
    return pickTarget(list, p)
  }, [])

  const setOver = useCallback((id: string | undefined) => {
    if (over.current === id) return
    over.current = id
    setOverId(id)
  }, [])

  const place = useCallback((p: Point) => {
    if (ghost.current) {
      ghost.current.style.transform = `translate(${String(p.x + 14)}px, ${String(p.y + 14)}px)`
    }
  }, [])

  const finish = useCallback(() => {
    const s = session.current
    if (s?.timer) clearTimeout(s.timer)
    session.current = null
    teardown.current?.()
    teardown.current = null
    setActive(null)
    setOver(undefined)
  }, [setOver])

  const start = useCallback(
    (e: React.PointerEvent, payload: DragPayload, label: string) => {
      if (session.current || (e.pointerType === 'mouse' && e.button !== 0)) return
      const s: Session = {
        payload,
        label,
        start: { x: e.clientX, y: e.clientY },
        last: { x: e.clientX, y: e.clientY },
        touch: e.pointerType === 'touch',
        active: false,
      }
      session.current = s

      const activate = () => {
        if (session.current !== s || s.active) return
        s.active = true
        globalThis.getSelection()?.removeAllRanges()
        document.body.classList.add('select-none')
        setActive({ payload, label })
        setOver(hit(s.last, payload))
        requestAnimationFrame(() => {
          place(s.last)
        })
      }
      if (s.touch) s.timer = setTimeout(activate, LONG_PRESS_MS)

      const scroll = setInterval(() => {
        if (!s.active) return
        let moved = false
        for (const el of scrollers.current) {
          const { dx, dy } = autoScrollStep(toBox(el.getBoundingClientRect()), s.last)
          if (dx || dy) {
            el.scrollLeft += dx
            el.scrollTop += dy
            moved = true
          }
        }
        if (moved) setOver(hit(s.last, payload))
      }, 16)

      const onMove = (ev: PointerEvent) => {
        s.last = { x: ev.clientX, y: ev.clientY }
        if (!s.active) {
          const far = distance(s.start, s.last)
          if (s.touch) {
            if (far > LONG_PRESS_SLOP) finish()
          } else if (far >= DRAG_THRESHOLD) {
            activate()
          }
          return
        }
        place(s.last)
        setOver(hit(s.last, payload))
      }
      const onUp = (ev: PointerEvent) => {
        s.last = { x: ev.clientX, y: ev.clientY }
        const wasActive = s.active
        const targetId = wasActive ? hit(s.last, payload) : undefined
        const entry = targetId ? targets.current.get(targetId) : undefined
        const el = entry?.el()
        const at = s.last
        finish()
        if (!wasActive) return
        // The release that ends a drag is not a click on whatever is below.
        const swallow = (c: Event) => {
          c.stopPropagation()
          c.preventDefault()
        }
        globalThis.addEventListener('click', swallow, true)
        setTimeout(() => {
          globalThis.removeEventListener('click', swallow, true)
        }, 0)
        if (entry && el) entry.onDrop(payload, at, el)
      }
      const onKey = (ev: KeyboardEvent) => {
        if (ev.key === 'Escape') {
          ev.stopPropagation()
          finish()
        }
      }
      // Once a drag is on, a finger must not scroll the page.
      const onTouchMove = (ev: TouchEvent) => {
        if (s.active && ev.cancelable) ev.preventDefault()
      }
      globalThis.addEventListener('pointermove', onMove)
      globalThis.addEventListener('pointerup', onUp)
      globalThis.addEventListener('pointercancel', finish)
      globalThis.addEventListener('keydown', onKey, true)
      globalThis.addEventListener('touchmove', onTouchMove, { passive: false })
      teardown.current = () => {
        clearInterval(scroll)
        document.body.classList.remove('select-none')
        globalThis.removeEventListener('pointermove', onMove)
        globalThis.removeEventListener('pointerup', onUp)
        globalThis.removeEventListener('pointercancel', finish)
        globalThis.removeEventListener('keydown', onKey, true)
        globalThis.removeEventListener('touchmove', onTouchMove)
      }
    },
    [finish, hit, place, setOver],
  )

  useEffect(
    () => () => {
      finish()
    },
    [finish],
  )

  const register = useCallback((id: string, entry: Entry) => {
    targets.current.set(id, entry)
    return () => {
      targets.current.delete(id)
    }
  }, [])
  const registerScroller = useCallback((el: HTMLElement) => {
    scrollers.current.add(el)
    return () => {
      scrollers.current.delete(el)
    }
  }, [])

  const api = useMemo<Api>(
    () => ({ active, overId, register, registerScroller, start }),
    [active, overId, register, registerScroller, start],
  )

  return (
    <DndContext.Provider value={api}>
      {children}
      {active && (
        <div
          ref={ghost}
          aria-hidden="true"
          data-testid="drag-ghost"
          className="pointer-events-none fixed top-0 left-0 z-[200] max-w-56 truncate rounded-md border border-primary bg-card px-3 py-2 text-sm font-medium shadow-lg"
        >
          {active.label}
        </div>
      )}
      <div role="status" className="sr-only">
        {active ? t('documents.dnd.dragging', { name: active.label }) : ''}
      </div>
    </DndContext.Provider>
  )
}
