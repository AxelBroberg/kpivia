// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Reading mode (ADR-0029): the document as a viewer sees it, without the
 * ribbon, panels or selection. It is reachable by address (`?mode=read`) so a
 * document can be linked or embedded in Reading mode, and it is the only mode
 * for people who cannot edit.
 */

import { useQuery } from '@tanstack/react-query'
import { useEffect, useState, type RefObject } from 'react'

import { myPermissionsQueryOptions } from '@/api/access'

import type { Answers, DocumentPrompt, PromptValue } from './prompts'

export type Mode = 'design' | 'reading'

/** The mode a query string asks for; undefined when it asks for none. */
export function modeFromSearch(search: string): Mode | undefined {
  const value = new URLSearchParams(search).get('mode')
  if (value === 'read' || value === 'reading') return 'reading'
  if (value === 'design' || value === 'edit') return 'design'
  return undefined
}

/** The query string with `mode` set (Reading is `?mode=read`, Design leaves no mode). Other parameters stay. */
export function searchWithMode(search: string, mode: Mode): string {
  const params = new URLSearchParams(search)
  if (mode === 'reading') params.set('mode', 'read')
  else params.delete('mode')
  const text = params.toString()
  return text ? `?${text}` : ''
}

/**
 * Whether the caller may edit documents: false until known, so a viewer never
 * sees editing controls flash. The server still decides every save (the
 * document's own grant is checked there).
 */
export function useCanEdit(): boolean {
  const perms = useQuery(myPermissionsQueryOptions)
  return perms.data?.includes('content.create') === true
}

/** Whether the person may share content; the server still checks the document itself. */
export function useCanSchedule(): boolean {
  const perms = useQuery(myPermissionsQueryOptions)
  return perms.data?.includes('schedules.manage') === true
}

export function useCanShare(): boolean {
  const perms = useQuery(myPermissionsQueryOptions)
  return perms.data?.includes('content.share') === true
}

const text = (v: PromptValue) => (typeof v === 'boolean' ? (v ? 'true' : 'false') : String(v))

/** What a prompt is currently answered with, for a chip; undefined when skipped. */
export function answerSummary(
  prompt: DocumentPrompt,
  answers: Answers,
  labelOf?: (value: PromptValue) => string,
): string | undefined {
  const values = answers[prompt.id]
  if (!values || values.length === 0) return undefined
  const labels = values.map((v) => labelOf?.(v) ?? text(v))
  return labels.length > 3
    ? `${labels.slice(0, 3).join(', ')} +${String(labels.length - 3)}`
    : labels.join(', ')
}

/** Browser full screen for one element (the Fullscreen API; absent or refused means it stays as it is). */
export function useFullscreen(ref: RefObject<HTMLElement | null>) {
  const [full, setFull] = useState(false)
  useEffect(() => {
    const onChange = () => {
      setFull(globalThis.document.fullscreenElement === ref.current && ref.current !== null)
    }
    globalThis.document.addEventListener('fullscreenchange', onChange)
    return () => {
      globalThis.document.removeEventListener('fullscreenchange', onChange)
    }
  }, [ref])
  const toggle = () => {
    if (globalThis.document.fullscreenElement) void globalThis.document.exitFullscreen()
    else void ref.current?.requestFullscreen().catch(() => undefined)
  }
  const supported = typeof globalThis.document.documentElement.requestFullscreen === 'function'
  return { full, toggle, supported }
}
