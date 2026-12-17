// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { CATALOGUE_LANGUAGES, loadLocale } from './locales/registry'
import { loadSection, SECTION_NAMES } from './sections'

type Catalogue = Record<string, unknown>

/** Flattens nested catalogues to dot-separated keys. */
function flatten(node: Catalogue, prefix = ''): Map<string, string> {
  const out = new Map<string, string>()
  for (const [key, value] of Object.entries(node)) {
    const path = prefix ? `${prefix}.${key}` : key
    if (typeof value === 'string') out.set(path, value)
    else flatten(value as Catalogue, path).forEach((v, k) => out.set(k, v))
  }
  return out
}

const PLURAL_SUFFIXES = ['zero', 'one', 'two', 'few', 'many', 'other']

/** `{{name}}` placeholders (including `{{name, format}}` and `$t(...)` nesting). */
function placeholders(text: string): string[] {
  return [...text.matchAll(/\{\{\s*([^,}\s]+)/g)].flatMap((m) => (m[1] ? [m[1]] : [])).sort()
}

/**
 * A language's whole catalogue: the main file plus its lazily loaded sections
 * (sections.ts), which is what users see once those routes have loaded.
 */
async function fullCatalogue(language: Parameters<typeof loadLocale>[0]): Promise<Catalogue> {
  const out: Catalogue = { ...(await loadLocale(language)) }
  for (const name of SECTION_NAMES) {
    const section = await loadSection(name, language)
    if (section) {
      expect(out, `section ${name} must not also be in the main catalogue`).not.toHaveProperty(name)
      out[name] = section
    }
  }
  return out
}

const source = flatten(await fullCatalogue('en'))

// A plural group is a base with an `_other` form in English (so keys such as
// `many_to_one` are not mistaken for plurals).
const pluralBases = new Set(
  [...source.keys()].filter((k) => k.endsWith('_other')).map((k) => k.slice(0, -'_other'.length)),
)

/** Splits `summary_one` into base `summary` and plural category `one`. */
function pluralParts(key: string): { base: string; category: string } | null {
  const i = key.lastIndexOf('_')
  if (i < 0) return null
  const category = key.slice(i + 1)
  const base = key.slice(0, i)
  return PLURAL_SUFFIXES.includes(category) && pluralBases.has(base) ? { base, category } : null
}

/** Locales allowed to lag behind English (none: all catalogues are complete; new keys need every language). */
const LAGGING = new Set<string>()

describe.each(CATALOGUE_LANGUAGES.filter((l) => l !== 'en'))('locale %s', (language) => {
  it('has exactly the keys of English (plural forms excepted) with matching placeholders', async () => {
    const target = flatten(await fullCatalogue(language))
    const rules = new Intl.PluralRules(language)
    // French `many` only applies to round millions ("1 million de lignes");
    // i18next falls back to `other`, and the type of Resources has no `_many`.
    const wanted = new Set(
      rules.resolvedOptions().pluralCategories.filter((c) => !(language === 'fr' && c === 'many')),
    )

    const isPlural = (k: string) => pluralParts(k) !== null
    const sourceSingles = [...source.keys()].filter((k) => !isPlural(k)).sort()
    const targetSingles = [...target.keys()].filter((k) => !isPlural(k)).sort()
    // Strict for English-complete locales (sv); machine-translated locales may
    // lag (missing keys fall back to English) but may never have unused keys.
    const sourceSet = new Set(sourceSingles)
    const unused = targetSingles.filter((k) => !sourceSet.has(k))
    expect(unused, 'unused keys (not in en.ts)').toEqual([])
    const missing = sourceSingles.filter((k) => !targetSingles.includes(k))
    if (LAGGING.has(language)) {
      if (missing.length > 0)
        console.info(`${language}: ${missing.length} keys fall back to English`)
    } else {
      expect(missing, 'missing keys').toEqual([])
    }

    // Plural groups: every base in English exists, with every category the
    // target language needs (CLDR via Intl.PluralRules) and no others.
    const groups = (m: Map<string, string>) => {
      const g = new Map<string, Set<string>>()
      for (const k of m.keys()) {
        const p = pluralParts(k)
        if (p) g.set(p.base, (g.get(p.base) ?? new Set()).add(p.category))
      }
      return g
    }
    const sg = groups(source)
    const tg = groups(target)
    const unusedBases = [...tg.keys()].filter((b) => !sg.has(b))
    expect(unusedBases, 'unused plural bases').toEqual([])
    if (!LAGGING.has(language)) expect(tg.size, 'missing plural bases').toBe(sg.size)
    for (const [base, cats] of tg) {
      for (const need of wanted) expect(cats, `${base}_${need}`).toContain(need)
      for (const c of cats)
        expect(wanted, `${base}_${c} is not a ${language} plural form`).toContain(c)
    }

    for (const [key, text] of target) {
      expect(text.trim(), `${key} is empty`).not.toBe('')
      const p = pluralParts(key)
      const srcKey = p ? [...source.keys()].find((k) => pluralParts(k)?.base === p.base) : key
      if (!srcKey) continue
      // Count is implicit in plural forms (a "one" form may spell it out).
      const strip = (a: string[]) => a.filter((x) => !(p && x === 'count'))
      const got = strip(placeholders(text))
      const want = strip(placeholders(source.get(srcKey) ?? ''))
      expect([...new Set(got)], `placeholders of ${key}`).toEqual([...new Set(want)])
    }
  })
})
