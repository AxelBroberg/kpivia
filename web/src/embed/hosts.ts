// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { originAllowed } from './origin'
import {
  type EmbedErrorCode,
  type HostTheme,
  newNonce,
  PROTOCOL_VERSION,
  type PageMessage,
  parseHostMessage,
} from './protocol'

/** What an embedded page needs from whatever frames it. */
export interface EmbedHost {
  /** Gets a fresh Microsoft Entra ID access token for Kpivia's API. */
  getToken(): Promise<string>
  /** Called with the host's theme now and whenever it changes. */
  onTheme(callback: (theme: HostTheme) => void): void
  /** Called with the host's locale now and whenever it changes. */
  onLocale(callback: (locale: string) => void): void
  /** Tells the host how tall the page is (hosts that size the frame). */
  resize?(height: number): void
  /** Tells the host the page failed (hosts that show their own error). */
  fail?(code: EmbedErrorCode): void
  /** Tells the host the page has loaded (Teams shows its spinner until then). */
  loaded?(): void
  dispose(): void
}

/** An error with a code the page turns into a message. */
export class HostError extends Error {
  readonly code: EmbedErrorCode
  constructor(code: EmbedErrorCode) {
    super(code)
    this.name = 'HostError'
    this.code = code
  }
}

const TOKEN_TIMEOUT_MS = 15_000

/**
 * A host that talks postMessage (the SharePoint web part). The host passes
 * its own origin in the URL; it must be on the server's allow-list, and the
 * page only ever sends to that origin and listens to window.parent at it.
 */
export class PostMessageHost implements EmbedHost {
  private readonly hostOrigin: string
  private readonly themeListeners: ((t: HostTheme) => void)[] = []
  private readonly localeListeners: ((l: string) => void)[] = []
  private theme: HostTheme | undefined
  private locale: string | undefined
  private pending: { nonce: string; resolve: (t: string) => void } | undefined
  private readonly listener: (event: MessageEvent) => void

  constructor(hostOrigin: string, allowedOrigins: readonly string[]) {
    if (window.parent === window) throw new HostError('no-host')
    if (!originAllowed(hostOrigin, allowedOrigins)) throw new HostError('host-not-allowed')
    this.hostOrigin = hostOrigin
    this.listener = (event) => {
      if (event.source !== window.parent || event.origin !== this.hostOrigin) return
      const message = parseHostMessage(event.data)
      if (!message) return
      switch (message.type) {
        case 'token':
          if (this.pending?.nonce === message.nonce) {
            this.pending.resolve(message.accessToken)
            this.pending = undefined
          }
          break
        case 'theme':
          this.theme = message.theme
          this.themeListeners.forEach((cb) => {
            cb(message.theme)
          })
          break
        case 'locale':
          this.locale = message.locale
          this.localeListeners.forEach((cb) => {
            cb(message.locale)
          })
          break
      }
    }
    globalThis.addEventListener('message', this.listener)
    this.send({
      source: 'kpivia-embed',
      type: 'ready',
      version: PROTOCOL_VERSION,
      nonce: newNonce(),
    })
  }

  private send(message: PageMessage) {
    window.parent.postMessage(message, this.hostOrigin)
  }

  getToken(): Promise<string> {
    const nonce = newNonce()
    return new Promise<string>((resolve, reject) => {
      const timer = setTimeout(() => {
        if (this.pending?.nonce === nonce) this.pending = undefined
        reject(new HostError('token-timeout'))
      }, TOKEN_TIMEOUT_MS)
      this.pending = {
        nonce,
        resolve: (t) => {
          clearTimeout(timer)
          resolve(t)
        },
      }
      this.send({ source: 'kpivia-embed', type: 'token-request', nonce })
    })
  }

  onTheme(callback: (theme: HostTheme) => void) {
    this.themeListeners.push(callback)
    if (this.theme) callback(this.theme)
  }

  onLocale(callback: (locale: string) => void) {
    this.localeListeners.push(callback)
    if (this.locale) callback(this.locale)
  }

  resize(height: number) {
    this.send({ source: 'kpivia-embed', type: 'resize', height })
  }

  fail(code: EmbedErrorCode) {
    this.send({ source: 'kpivia-embed', type: 'error', code })
  }

  dispose() {
    globalThis.removeEventListener('message', this.listener)
  }
}

/**
 * Microsoft Teams, through the Teams JavaScript SDK (loaded only here, so the
 * SDK is not part of the main bundle). Teams validates the origin of its own
 * messages; single sign-on uses the app manifest's webApplicationInfo.
 */
export async function connectTeamsHost(): Promise<EmbedHost> {
  const teams = await import('@microsoft/teams-js')
  try {
    await teams.app.initialize()
  } catch {
    throw new HostError('no-host')
  }
  const context = await teams.app.getContext()
  const themeOf = (t: string | undefined): HostTheme =>
    t === 'dark' ? 'dark' : t === 'contrast' ? 'contrast' : 'light'
  const themeListeners: ((t: HostTheme) => void)[] = []
  teams.app.registerOnThemeChangeHandler((t) => {
    themeListeners.forEach((cb) => {
      cb(themeOf(t))
    })
  })
  return {
    getToken: async () => {
      try {
        return await teams.authentication.getAuthToken()
      } catch {
        throw new HostError('token-rejected')
      }
    },
    onTheme: (cb) => {
      themeListeners.push(cb)
      cb(themeOf(context.app.theme))
    },
    onLocale: (cb) => {
      cb(context.app.locale)
    },
    loaded: () => {
      void teams.app.notifySuccess()
    },
    fail: (code) => {
      teams.app.notifyFailure({
        reason:
          code === 'token-rejected'
            ? teams.app.FailedReason.AuthFailed
            : teams.app.FailedReason.Other,
        message: code,
      })
    },
    dispose: () => {
      themeListeners.length = 0
    },
  }
}
