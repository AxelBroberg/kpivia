// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** A short, readable browser and OS description from a user agent string. */
export function describeUserAgent(ua: string | undefined): string | undefined {
  if (!ua) return undefined
  const browser = ua.includes('Edg/')
    ? 'Edge'
    : ua.includes('Firefox/')
      ? 'Firefox'
      : ua.includes('Chrome/')
        ? 'Chrome'
        : ua.includes('Safari/')
          ? 'Safari'
          : undefined
  const os = ua.includes('Windows')
    ? 'Windows'
    : ua.includes('Android')
      ? 'Android'
      : ua.includes('iPhone') || ua.includes('iPad')
        ? 'iOS'
        : ua.includes('Mac OS X')
          ? 'macOS'
          : ua.includes('Linux')
            ? 'Linux'
            : undefined
  if (browser && os) return `${browser} · ${os}`
  return browser ?? os ?? ua.slice(0, 60)
}
