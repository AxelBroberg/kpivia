// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { answerFits, type Answers, type DocumentPrompt, type PromptValue } from './prompts'

/** The prompt answers to send with an export: every prompt that has a fitting answer. */
export function exportPrompts(
  prompts: readonly DocumentPrompt[],
  answers: Answers,
): { id: string; values: PromptValue[] }[] {
  return prompts.flatMap((p) => {
    const values = answers[p.id]
    return values && answerFits(p, values) ? [{ id: p.id, values }] : []
  })
}

export type ExportFormat = 'pdf' | 'xlsx' | 'csv'

/** A safe file name for the export of a document tab: "Document - Tab.pdf". */
export function exportFileName(document: string, report: string, format: ExportFormat): string {
  const clean = (s: string) => s.replace(/[^\p{L}\p{N}._ -]+/gu, '-').trim()
  const parts = [clean(document), clean(report)].filter((p) => p !== '' && p !== '-')
  return `${[...new Set(parts)].join(' - ') || 'document'}.${format}`
}

/** Saves a blob through a temporary link. */
export function downloadBlob(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = globalThis.document.createElement('a')
  a.href = url
  a.download = filename
  a.click()
  setTimeout(() => {
    URL.revokeObjectURL(url)
  }, 10_000)
}
