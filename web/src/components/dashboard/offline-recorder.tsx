// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { type ReactNode, useEffect, useMemo, useRef } from 'react'

import { sessionQueryOptions } from '@/api/auth'
import { type Dashboard, type QuestionRun, dashboardOfflineOptions } from '@/api/dashboards'
import { type DashboardSnapshot, openSnapshotStore, sessionBinding } from '@/lib/offline/service'
import type { SnapshotStore } from '@/lib/offline/snapshot-store'

import { type Recorder, RecorderContext } from './offline-context'

const FLUSH_MS = 1500

/**
 * Keeps an encrypted copy of the results a dashboard shows, but only when the
 * server says this device may (instance switch, administrator opt-in, and for
 * policy-restricted data the extra opt-in; ADR-0030). When it does not say so
 * an existing copy of this dashboard is removed.
 */
export function OfflineRecorderProvider({
  dashboard,
  children,
}: {
  dashboard: Dashboard
  children: ReactNode
}) {
  const session = useQuery(sessionQueryOptions)
  const decision = useQuery(dashboardOfflineOptions(dashboard.id))
  const binding = session.data ? sessionBinding(session.data) : undefined
  const allowed = decision.data?.allowed === true
  const retentionMs = (decision.data?.retentionSeconds ?? 0) * 1000

  const store = useRef<Promise<SnapshotStore | undefined>>(undefined)
  const pending = useRef<Record<string, QuestionRun>>({})
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined)
  const latest = useRef({ dashboard, retentionMs })
  useEffect(() => {
    latest.current = { dashboard, retentionMs }
  })

  useEffect(() => {
    if (!binding || !decision.isSuccess) return
    store.current = openSnapshotStore(binding)
    if (!allowed) {
      // An administrator turned it off, or this viewer is restricted now.
      void store.current.then((s) => s?.remove(dashboard.id))
    }
  }, [binding, allowed, decision.isSuccess, dashboard.id])

  useEffect(
    () => () => {
      clearTimeout(timer.current)
    },
    [],
  )

  const recorder = useMemo<Recorder | undefined>(() => {
    if (!allowed || retentionMs <= 0) return undefined
    return {
      record: (cardId, run) => {
        pending.current[cardId] = run
        clearTimeout(timer.current)
        timer.current = setTimeout(() => {
          const batch = pending.current
          pending.current = {}
          void (store.current ?? Promise.resolve(undefined)).then(async (s) => {
            if (!s) return
            const { dashboard: d, retentionMs: keep } = latest.current
            const before = await s.load<DashboardSnapshot>(d.id)
            await s.save(
              d.id,
              { dashboard: d, cards: { ...before?.payload.cards, ...batch } },
              keep,
            )
          })
        }, FLUSH_MS)
      },
    }
  }, [allowed, retentionMs])

  return <RecorderContext.Provider value={recorder}>{children}</RecorderContext.Provider>
}
