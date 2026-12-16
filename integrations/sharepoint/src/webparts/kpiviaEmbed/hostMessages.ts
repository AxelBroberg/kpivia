// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// The messages between the web part and the embedded Kpivia page. Everything
// that arrives is validated; see docs/operations/microsoft-365.md.

export type PageMessage =
  | { type: 'ready' }
  | { type: 'token-request'; nonce: string }
  | { type: 'resize'; height: number }
  | { type: 'error'; code: string }

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

/** The page message in data, or undefined if it is not a valid one. */
export function parsePageMessage(data: unknown): PageMessage | undefined {
  if (!isRecord(data) || data.source !== 'kpivia-embed') return undefined
  switch (data.type) {
    case 'ready':
      return data.version === 1 ? { type: 'ready' } : undefined
    case 'token-request':
      return typeof data.nonce === 'string' && /^[0-9a-f]{16,64}$/.test(data.nonce)
        ? { type: 'token-request', nonce: data.nonce }
        : undefined
    case 'resize':
      return typeof data.height === 'number' && Number.isFinite(data.height) ? { type: 'resize', height: data.height } : undefined
    case 'error':
      return typeof data.code === 'string' && data.code.length <= 64 ? { type: 'error', code: data.code } : undefined
    default:
      return undefined
  }
}

export type HostTheme = 'light' | 'dark'

export function tokenMessage(nonce: string, accessToken: string) {
  return { source: 'kpivia-host', type: 'token', nonce, accessToken }
}

export function themeMessage(theme: HostTheme) {
  return { source: 'kpivia-host', type: 'theme', theme }
}

export function localeMessage(locale: string) {
  return { source: 'kpivia-host', type: 'locale', locale }
}
