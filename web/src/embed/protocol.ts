// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * The messages between an embedded Kpivia page and a host that is not Teams
 * (the SharePoint web part). Teams uses its own SDK instead. Everything is
 * validated on receipt: messages from other windows or origins are ignored.
 */
export const PROTOCOL_VERSION = 1

/** Sent by the page. */
export type PageMessage =
  | { source: 'kpivia-embed'; type: 'ready'; version: number; nonce: string }
  | { source: 'kpivia-embed'; type: 'token-request'; nonce: string }
  | { source: 'kpivia-embed'; type: 'resize'; height: number }
  | { source: 'kpivia-embed'; type: 'error'; code: EmbedErrorCode }

/** Sent by the host. */
export type HostMessage =
  | { source: 'kpivia-host'; type: 'token'; nonce: string; accessToken: string }
  | { source: 'kpivia-host'; type: 'theme'; theme: HostTheme }
  | { source: 'kpivia-host'; type: 'locale'; locale: string }

export type HostTheme = 'light' | 'dark' | 'contrast'

export type EmbedErrorCode =
  | 'not-configured'
  | 'host-not-allowed'
  | 'no-host'
  | 'token-timeout'
  | 'token-rejected'
  | 'unavailable'

const MAX_TOKEN_LENGTH = 16384

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

/** Returns the host message in data, or undefined if it is not a valid one. */
export function parseHostMessage(data: unknown): HostMessage | undefined {
  if (!isRecord(data) || data.source !== 'kpivia-host') return undefined
  switch (data.type) {
    case 'token':
      if (
        typeof data.nonce === 'string' &&
        typeof data.accessToken === 'string' &&
        data.accessToken.length > 0 &&
        data.accessToken.length <= MAX_TOKEN_LENGTH
      ) {
        return {
          source: 'kpivia-host',
          type: 'token',
          nonce: data.nonce,
          accessToken: data.accessToken,
        }
      }
      return undefined
    case 'theme':
      if (data.theme === 'light' || data.theme === 'dark' || data.theme === 'contrast') {
        return { source: 'kpivia-host', type: 'theme', theme: data.theme }
      }
      return undefined
    case 'locale':
      if (typeof data.locale === 'string' && data.locale.length <= 35) {
        return { source: 'kpivia-host', type: 'locale', locale: data.locale }
      }
      return undefined
    default:
      return undefined
  }
}

/** A random value the host must echo, so that only answers to our request count. */
export function newNonce(): string {
  const bytes = new Uint8Array(16)
  crypto.getRandomValues(bytes)
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
}
