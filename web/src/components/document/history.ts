// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Undo/redo over immutable values. All functions are pure. */
export interface History<T> {
  present: T
  past: T[]
  future: T[]
}

const LIMIT = 100

export const createHistory = <T>(present: T): History<T> => ({ present, past: [], future: [] })

/** Makes `next` the present and records the old present for undo. */
export function commit<T>(h: History<T>, next: T): History<T> {
  if (Object.is(next, h.present)) return h
  return { present: next, past: [...h.past, h.present].slice(-LIMIT), future: [] }
}

/** Changes the present without an undo step (during a drag, after a checkpoint). */
export function replace<T>(h: History<T>, next: T): History<T> {
  return Object.is(next, h.present) ? h : { ...h, present: next }
}

/** Records the present as an undo step, so later `replace` calls undo as one. */
export function checkpoint<T>(h: History<T>): History<T> {
  return { present: h.present, past: [...h.past, h.present].slice(-LIMIT), future: [] }
}

/** Drops a checkpoint that turned out to change nothing. */
export function dropIdleCheckpoint<T>(h: History<T>): History<T> {
  const last = h.past[h.past.length - 1]
  return last !== undefined && Object.is(last, h.present) ? { ...h, past: h.past.slice(0, -1) } : h
}

export const canUndo = <T>(h: History<T>) => h.past.length > 0
export const canRedo = <T>(h: History<T>) => h.future.length > 0

export function undo<T>(h: History<T>): History<T> {
  const previous = h.past[h.past.length - 1]
  if (previous === undefined) return h
  return { present: previous, past: h.past.slice(0, -1), future: [h.present, ...h.future] }
}

export function redo<T>(h: History<T>): History<T> {
  const next = h.future[0]
  if (next === undefined) return h
  return { present: next, past: [...h.past, h.present], future: h.future.slice(1) }
}
