// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { afterEach, beforeAll, describe, expect, it } from 'vitest'

import i18n, { changeLanguage, i18nReady, LANGUAGE_STORAGE_KEY } from '.'
import { applyInstanceDefault } from './instance-default'

const respond = (body: unknown) => () =>
  Promise.resolve(new Response(JSON.stringify(body), { status: 200 }))

beforeAll(() => i18nReady)

afterEach(async () => {
  localStorage.clear()
  await changeLanguage('en', false)
})

describe('applyInstanceDefault', () => {
  it('applies the server default without storing it', async () => {
    await applyInstanceDefault(respond({ defaultLanguage: 'nl' }))
    expect(i18n.language).toBe('nl')
    expect(localStorage.getItem(LANGUAGE_STORAGE_KEY)).toBeNull()
  })

  it('never overrides a language the person chose', async () => {
    await changeLanguage('de')
    await applyInstanceDefault(respond({ defaultLanguage: 'sv' }))
    expect(i18n.language).toBe('de')
  })

  it('ignores unknown languages and failures', async () => {
    await applyInstanceDefault(respond({ defaultLanguage: 'tlh' }))
    expect(i18n.language).toBe('en')
    await applyInstanceDefault(() => Promise.reject(new Error('offline')))
    expect(i18n.language).toBe('en')
  })
})
