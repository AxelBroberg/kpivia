// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Pure helpers of the web part: addresses and settings. No SharePoint imports,
// so they run under `node --test`.

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const UUID_IN_TEXT = /[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/i

export type ContentType = 'dashboard' | 'question'

/** The https origin of a Kpivia server, or undefined if the text is not one. */
export function parseBaseUrl(input: string | undefined): string | undefined {
  const text = (input ?? '').trim()
  if (!text) return undefined
  try {
    const url = new URL(text)
    if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash) return undefined
    if (url.pathname !== '/' && url.pathname !== '') return undefined
    return url.origin
  } catch {
    return undefined
  }
}

/**
 * The ID of the dashboard or question: a pasted address from the browser
 * (https://bi.example.com/dashboards/<id>) or the ID itself.
 */
export function parseContentRef(input: string | undefined): string | undefined {
  const text = (input ?? '').trim()
  if (UUID.test(text)) return text.toLowerCase()
  if (text.length > 2048) return undefined
  try {
    const url = new URL(text)
    if (url.protocol !== 'https:') return undefined
    const match = UUID_IN_TEXT.exec(url.pathname)
    return match ? match[0].toLowerCase() : undefined
  } catch {
    return undefined
  }
}

/** An Entra resource: the application ID URI (api://host/<client id>) or a client ID. */
export function isValidResource(input: string | undefined): boolean {
  const text = (input ?? '').trim()
  if (UUID.test(text)) return true
  const match = /^api:\/\/([a-z0-9.-]+(?::\d{1,5})?)\/([0-9a-f-]{36})$/i.exec(text)
  return !!match && UUID.test(match[2] ?? '')
}

/** Why the filter JSON is not acceptable, or undefined when it is (or empty). */
export function filtersError(input: string | undefined): string | undefined {
  const text = (input ?? '').trim()
  if (!text) return undefined
  if (text.length > 1500) return 'too long'
  let parsed: unknown
  try {
    parsed = JSON.parse(text)
  } catch {
    return 'not valid JSON'
  }
  if (typeof parsed !== 'object' || parsed === null || Array.isArray(parsed)) return 'must be an object'
  for (const value of Object.values(parsed)) {
    if (typeof value !== 'string') return 'values must be text'
  }
  return undefined
}

export interface EmbedSettings {
  kpiviaUrl?: string
  contentType?: string
  content?: string
  filters?: string
  showTitle?: boolean
}

/**
 * The address of the embed page, or undefined while the settings are
 * incomplete. The host's own origin is passed so that Kpivia can check it
 * against its allow-list; no secret is ever put in the address.
 */
export function buildEmbedUrl(settings: EmbedSettings, hostOrigin: string): string | undefined {
  const base = parseBaseUrl(settings.kpiviaUrl)
  const id = parseContentRef(settings.content)
  if (!base || !id) return undefined
  const kind = settings.contentType === 'question' ? 'questions' : 'dashboards'
  const url = new URL(`${base}/embed/${kind}/${id}`)
  url.searchParams.set('hostOrigin', hostOrigin)
  if (settings.showTitle === false) url.searchParams.set('title', 'false')
  const filters = (settings.filters ?? '').trim()
  if (filters && !filtersError(filters)) url.searchParams.set('filters', filters)
  return url.toString()
}

/** Keeps a height within what a page can sensibly give a web part. */
export function clampHeight(value: unknown, fallback: number): number {
  const n = typeof value === 'number' && Number.isFinite(value) ? Math.round(value) : fallback
  return Math.min(4000, Math.max(120, n))
}
