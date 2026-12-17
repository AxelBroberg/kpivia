// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * The print settings of a report (ADR-0029): the `print` object holds the page
 * setup of ADR-0028 (`page`: size, orientation, margins in mm) and one line of
 * header and footer text, in which {page} and {pages} stand for the page number
 * and count. Pure and immutable; the shapes mirror `validatePrint` in
 * internal/content/document_print.go.
 */

import type { DocumentDefinition } from './model'

export const PAGE_SIZES = ['A3', 'A4', 'A5', 'Letter', 'Legal'] as const
export type PageSize = (typeof PAGE_SIZES)[number]
export type Orientation = 'portrait' | 'landscape'
export const MAX_MARGIN = 100
export const MAX_PRINT_TEXT = 500
export const DEFAULT_MARGIN = 15
export const DEFAULT_FOOTER = '{page} / {pages}'

export interface Margins {
  top: number
  right: number
  bottom: number
  left: number
}

export interface PrintSettings {
  size: PageSize
  orientation: Orientation
  margins: Margins
  header: string
  footer: string
}

export const DEFAULT_PRINT: PrintSettings = {
  size: 'A4',
  orientation: 'portrait',
  margins: {
    top: DEFAULT_MARGIN,
    right: DEFAULT_MARGIN,
    bottom: DEFAULT_MARGIN,
    left: DEFAULT_MARGIN,
  },
  header: '',
  footer: DEFAULT_FOOTER,
}

const obj = (v: unknown): Record<string, unknown> =>
  typeof v === 'object' && v !== null && !Array.isArray(v) ? (v as Record<string, unknown>) : {}

const margin = (v: unknown) =>
  typeof v === 'number' && Number.isFinite(v)
    ? Math.min(Math.max(v, 0), MAX_MARGIN)
    : DEFAULT_MARGIN

/** The settings a report prints with: its print object over the defaults. */
export function readPrint(print: Record<string, unknown> | undefined): PrintSettings {
  const page = obj(print?.page)
  const m = obj(page.margins)
  const text = (key: string, fallback: string) => {
    const t = obj(print?.[key]).text
    return typeof t === 'string' ? t : fallback
  }
  return {
    size: PAGE_SIZES.find((s) => s === page.size) ?? DEFAULT_PRINT.size,
    orientation: page.orientation === 'landscape' ? 'landscape' : 'portrait',
    margins: {
      top: margin(m.top),
      right: margin(m.right),
      bottom: margin(m.bottom),
      left: margin(m.left),
    },
    header: text('header', DEFAULT_PRINT.header),
    footer: text('footer', DEFAULT_PRINT.footer),
  }
}

/** The print object for the settings; keys the editor does not know are kept from `base`. */
export function writePrint(
  settings: PrintSettings,
  base?: Record<string, unknown>,
): Record<string, unknown> {
  return {
    ...base,
    page: {
      size: settings.size,
      orientation: settings.orientation,
      margins: { ...settings.margins },
    },
    header: { text: settings.header.slice(0, MAX_PRINT_TEXT) },
    footer: { text: settings.footer.slice(0, MAX_PRINT_TEXT) },
  }
}

/** Sets the print settings of a report; the same definition when nothing changes. */
export function setReportPrint(
  d: DocumentDefinition,
  reportId: string,
  settings: PrintSettings,
): DocumentDefinition {
  const report = d.reports.find((r) => r.id === reportId)
  if (!report) return d
  const print = writePrint(settings, report.print)
  if (JSON.stringify(print) === JSON.stringify(report.print)) return d
  return { ...d, reports: d.reports.map((r) => (r.id === reportId ? { ...r, print } : r)) }
}

/** Whether every field is within what the server accepts. */
export const printValid = (s: PrintSettings) =>
  Object.values(s.margins).every((v) => Number.isFinite(v) && v >= 0 && v <= MAX_MARGIN) &&
  s.header.length <= MAX_PRINT_TEXT &&
  s.footer.length <= MAX_PRINT_TEXT
