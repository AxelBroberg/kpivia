// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import i18n from '@/i18n'

import type { ReportElement } from './model'

/**
 * Translates a key built at run time (band, element and option names). The
 * calling component also uses `useTranslation`, so it re-renders when the
 * language changes.
 */
export function tl(key: string, options?: Record<string, unknown>): string {
  return i18n.t(key as never, options as never) as unknown as string
}

/** A short label of what an element shows, for the design view. */
export function elementLabel(el: ReportElement): string {
  switch (el.type) {
    case 'text':
      return el.text ?? ''
    case 'field':
      return `[${el.field ?? ''}]`
    case 'expression':
      return `= ${el.expr ?? ''}`
    case 'summary':
      return `${el.fn ?? 'sum'}(${el.field ?? ''})`
    case 'subreport':
      return el.linkParam ? `⧉ ${el.linkParam}=[${el.linkField ?? ''}]` : '⧉'
    default:
      return ''
  }
}
