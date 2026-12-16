// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import i18n from '@/i18n'

import type { BlockSpec, DocumentBlock } from './model'

/** Translates a key built at run time; callers also use `useTranslation` to re-render. */
export function tl(key: string, options?: Record<string, unknown>): string {
  return i18n.t(key as never, options as never) as unknown as string
}

export const kindLabel = (kind: string) => tl(`documents.kind.${kind}`)

export const blockLabel = (b: Pick<DocumentBlock, 'kind'>) => kindLabel(b.kind)

export const specValue = (s: BlockSpec) => `${s.type}:${s.kind}`

export function parseSpec(value: string): BlockSpec | undefined {
  const [type, kind] = value.split(':')
  if ((type === 'table' || type === 'chart' || type === 'cell') && kind) return { type, kind }
  return undefined
}
