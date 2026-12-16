// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import {
  canRedo,
  canUndo,
  checkpoint,
  commit,
  createHistory,
  dropIdleCheckpoint,
  redo,
  replace,
  undo,
} from './history'

describe('history', () => {
  it('commits, undoes and redoes', () => {
    let h = createHistory(1)
    expect(canUndo(h)).toBe(false)
    h = commit(commit(h, 2), 3)
    expect(h.present).toBe(3)
    h = undo(h)
    expect(h.present).toBe(2)
    expect(canRedo(h)).toBe(true)
    h = redo(h)
    expect(h.present).toBe(3)
    expect(redo(h)).toBe(h)
    expect(undo(createHistory(1)).present).toBe(1)
  })

  it('clears redo on a new commit and ignores identical values', () => {
    let h = commit(commit(createHistory('a'), 'b'), 'c')
    h = commit(undo(h), 'd')
    expect(canRedo(h)).toBe(false)
    expect(commit(h, 'd')).toBe(h)
  })

  it('undoes a whole drag as one step', () => {
    let h = checkpoint(createHistory(0))
    for (const v of [1, 2, 3]) h = replace(h, v)
    expect(h.past).toEqual([0])
    expect(undo(h).present).toBe(0)
  })

  it('drops a checkpoint when nothing changed', () => {
    const h = dropIdleCheckpoint(checkpoint(createHistory(0)))
    expect(canUndo(h)).toBe(false)
    const moved = dropIdleCheckpoint(replace(checkpoint(createHistory(0)), 1))
    expect(canUndo(moved)).toBe(true)
  })

  it('keeps at most 100 steps', () => {
    let h = createHistory(0)
    for (let i = 1; i <= 150; i++) h = commit(h, i)
    expect(h.past).toHaveLength(100)
  })
})
