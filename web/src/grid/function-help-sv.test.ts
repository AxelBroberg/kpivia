// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { FUNCTION_DOCS } from './formula'
import { must } from './util'
import { localizeDocs } from './function-help-sv'

describe('localizeDocs', () => {
  it('keeps English for other languages', () => {
    expect(localizeDocs(FUNCTION_DOCS, 'en')).toBe(FUNCTION_DOCS)
  })

  it('translates every built-in function into Swedish', () => {
    const sv = localizeDocs(FUNCTION_DOCS, 'sv-SE')
    sv.forEach((d, i) => {
      expect(d.description, d.name).not.toBe(FUNCTION_DOCS[i]?.description)
    })
  })

  it('leaves unknown functions in English', () => {
    const doc = { ...must(FUNCTION_DOCS[0]), name: 'ZEBRA', description: 'Stripes things.' }
    expect(localizeDocs([doc], 'sv')[0]?.description).toBe('Stripes things.')
  })
})
