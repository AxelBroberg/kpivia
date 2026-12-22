// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { exportPrompts, exportFileName } from './export-pdf'
import type { DocumentPrompt } from './prompts'

const prompt = (id: string, type: DocumentPrompt['type'], optional = false): DocumentPrompt => ({
  id,
  label: id,
  type,
  optional,
})

describe('export helpers', () => {
  it('sends only answers that fit their prompt', () => {
    const prompts = [prompt('a', 'number'), prompt('b', 'text', true), prompt('c', 'boolean')]
    expect(exportPrompts(prompts, { a: [5], b: [], c: ['x'] })).toEqual([{ id: 'a', values: [5] }])
    expect(exportPrompts([], { a: [1] })).toEqual([])
  })

  it('names the file after the document and the tab without unsafe characters', () => {
    expect(exportFileName('Sales: Q1/Q2', 'Overview', 'pdf')).toBe('Sales- Q1-Q2 - Overview.pdf')
    expect(exportFileName('Same', 'Same', 'pdf')).toBe('Same.pdf')
    expect(exportFileName('', '', 'pdf')).toBe('document.pdf')
    expect(exportFileName('Försäljning', 'Rapport', 'pdf')).toBe('Försäljning - Rapport.pdf')
  })
})
