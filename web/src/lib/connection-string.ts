// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Reads a pasted database URL, such as postgres://user:secret@host:5432/db. */

import type { TLSMode } from '@/api/datasources'

export interface ConnectionParts {
  host: string
  port?: string
  database?: string
  username?: string
  password?: string
  tlsMode?: TLSMode
}

const TLS: Record<string, TLSMode> = {
  disable: 'disable',
  disabled: 'disable',
  require: 'require',
  required: 'require',
  prefer: 'require',
  'verify-ca': 'verify-ca',
  verify_ca: 'verify-ca',
  'verify-full': 'verify-full',
  verify_identity: 'verify-full',
}

function decode(s: string): string {
  try {
    return decodeURIComponent(s)
  } catch {
    return s // a literal % in a password
  }
}

/** The parts of a connection string, or undefined if the text is not one. */
export function parseConnectionString(text: string): ConnectionParts | undefined {
  const match = /^(?:jdbc:)?[a-z][a-z0-9+.-]*:(\/\/\S+)$/i.exec(text.trim())
  if (!match?.[1]) return undefined
  let url: URL
  try {
    // Parsed as ftp: browsers read hosts and ports of unknown schemes differently.
    url = new URL(`ftp:${match[1]}`)
  } catch {
    return undefined
  }
  if (!url.hostname) return undefined
  const param = (name: string) => url.searchParams.get(name) ?? undefined
  const sslmode = (param('sslmode') ?? param('ssl-mode'))?.toLowerCase()
  return {
    host: url.hostname.replace(/^\[|\]$/g, ''),
    port: url.port || undefined,
    database: decode(url.pathname.slice(1)) || undefined,
    username: decode(url.username) || param('user'),
    password: decode(url.password) || param('password'),
    tlsMode: sslmode ? TLS[sslmode] : undefined,
  }
}
