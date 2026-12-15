const SAFE_URL = /^(https?:|mailto:|\/(?!\/)|#)/i

/** Returns the URL if it is safe to link to, else undefined. */
export function safeUrl(url: string): string | undefined {
  const trimmed = url.trim()
  return SAFE_URL.test(trimmed) ? trimmed : undefined
}
