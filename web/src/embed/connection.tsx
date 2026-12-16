// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQueryClient } from '@tanstack/react-query'
import { createContext, use, useCallback, useEffect, useRef, useState } from 'react'

import { UNAUTHENTICATED_EVENT } from '@/api/auth'
import { changeLanguage, isLanguage } from '@/i18n'
import { useTheme } from '@/lib/theme'

import { connectTeamsHost, type EmbedHost, HostError, PostMessageHost } from './hosts'
import type { EmbedErrorCode } from './protocol'
import { exchangeMicrosoftToken, fetchEmbedConfig, renewDelay, setEmbedToken } from './session'

export type EmbedStatus =
  | { state: 'connecting' }
  | { state: 'ready'; displayName: string; host: 'teams' | 'postmessage' }
  | { state: 'error'; code: EmbedErrorCode }

export interface EmbedSearch {
  /** `teams` when the page runs as a Teams tab; anything else is a postMessage host. */
  host?: string
  /** The origin of the postMessage host (must be on the server's allow-list). */
  hostOrigin?: string
}

const EmbedContext = createContext<{ status: EmbedStatus; host?: EmbedHost } | null>(null)

// eslint-disable-next-line react-refresh/only-export-components -- hook belongs with its provider
export function useEmbed() {
  const value = use(EmbedContext)
  if (!value) throw new Error('useEmbed must be used within EmbedProvider')
  return value
}

function errorCode(error: unknown): EmbedErrorCode {
  if (error instanceof HostError) return error.code
  return 'token-rejected'
}

/**
 * Connects the page to its host, signs in with the host's Microsoft token,
 * keeps the session fresh, and follows the host's theme and locale. Children
 * render only once a session exists, so no request is sent without one.
 */
export function EmbedProvider({
  search,
  children,
}: {
  search: EmbedSearch
  children: React.ReactNode
}) {
  const queryClient = useQueryClient()
  const { setTheme } = useTheme()
  const [status, setStatus] = useState<EmbedStatus>({ state: 'connecting' })
  const [host, setHost] = useState<EmbedHost>()
  const hostRef = useRef<EmbedHost>(undefined)

  const signIn = useCallback(async (h: EmbedHost) => {
    const session = await exchangeMicrosoftToken(await h.getToken())
    setEmbedToken(session.token)
    return session
  }, [])

  useEffect(() => {
    const flag: { cancelled: boolean } = { cancelled: false }
    const isCancelled = () => flag.cancelled
    let timer: ReturnType<typeof setTimeout> | undefined
    let last = 0

    const fail = (code: EmbedErrorCode) => {
      setEmbedToken(undefined)
      hostRef.current?.fail?.(code)
      if (!flag.cancelled) setStatus({ state: 'error', code })
    }

    const schedule = (h: EmbedHost, expiresAt: Date) => {
      clearTimeout(timer)
      timer = setTimeout(() => {
        void signIn(h).then(
          (s) => {
            if (!flag.cancelled) schedule(h, s.expiresAt)
          },
          (e: unknown) => {
            fail(errorCode(e))
          },
        )
      }, renewDelay(expiresAt))
    }

    // An API call answered 401 (the session ended early): sign in again once.
    const onUnauthenticated = () => {
      const h = hostRef.current
      if (!h || Date.now() - last < 5000) return
      last = Date.now()
      void signIn(h).then(
        (s) => {
          schedule(h, s.expiresAt)
          void queryClient.invalidateQueries()
        },
        (e: unknown) => {
          fail(errorCode(e))
        },
      )
    }

    void (async () => {
      try {
        const config = await fetchEmbedConfig()
        if (!config.microsoft) throw new HostError('not-configured')
        const isTeams = search.host === 'teams'
        const h: EmbedHost = isTeams
          ? await connectTeamsHost()
          : new PostMessageHost(search.hostOrigin ?? '', config.hostOrigins)
        if (isCancelled()) {
          h.dispose()
          return
        }
        hostRef.current = h
        setHost(h)
        h.onTheme((t) => {
          setTheme(t === 'light' ? 'light' : 'dark')
        })
        h.onLocale((locale) => {
          const language = [locale, locale.split('-')[0] ?? ''].find(isLanguage)
          if (language) void changeLanguage(language, false)
        })
        const session = await signIn(h)
        if (isCancelled()) return
        schedule(h, session.expiresAt)
        h.loaded?.()
        setStatus({
          state: 'ready',
          displayName: session.displayName,
          host: isTeams ? 'teams' : 'postmessage',
        })
      } catch (e) {
        fail(errorCode(e))
      }
    })()

    globalThis.addEventListener(UNAUTHENTICATED_EVENT, onUnauthenticated)
    return () => {
      flag.cancelled = true
      clearTimeout(timer)
      globalThis.removeEventListener(UNAUTHENTICATED_EVENT, onUnauthenticated)
      hostRef.current?.dispose()
      hostRef.current = undefined
      setEmbedToken(undefined)
    }
  }, [search.host, search.hostOrigin, signIn, queryClient, setTheme])

  // Hosts that size the frame are told how tall the page is.
  useEffect(() => {
    if (status.state !== 'ready' || !host?.resize) return
    const report = () => {
      host.resize?.(Math.ceil(document.documentElement.scrollHeight))
    }
    const observer = new ResizeObserver(report)
    observer.observe(document.body)
    report()
    return () => {
      observer.disconnect()
    }
  }, [status.state, host])

  return <EmbedContext value={{ status, host }}>{children}</EmbedContext>
}
