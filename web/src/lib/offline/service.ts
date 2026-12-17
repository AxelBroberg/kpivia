// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Dashboard, QuestionRun } from '@/api/dashboards'

import { indexedDbKeyValue, offlineSupported } from './idb'
import { SnapshotStore } from './snapshot-store'

/** What is saved for one dashboard: its definition and the result of each card. */
export interface DashboardSnapshot {
  dashboard: Dashboard
  cards: Record<string, QuestionRun>
}

let kv: ReturnType<typeof indexedDbKeyValue> | undefined
const keyValue = () => (kv ??= indexedDbKeyValue())

/** The store for one sign-in, or undefined where the browser cannot keep one safely. */
export async function openSnapshotStore(binding: string): Promise<SnapshotStore | undefined> {
  if (!offlineSupported()) return undefined
  try {
    const store = await SnapshotStore.open(keyValue(), binding)
    await store.purgeExpired()
    return store
  } catch {
    return undefined
  }
}

/** The store with the key already on the device, for reading offline. */
export async function openExistingSnapshotStore(): Promise<SnapshotStore | undefined> {
  if (!offlineSupported()) return undefined
  try {
    const store = await SnapshotStore.openExisting(keyValue())
    await store?.purgeExpired()
    return store
  } catch {
    return undefined
  }
}

/** The identity of one sign-in; the key of the store is bound to it. */
export function sessionBinding(session: { user: { id: string }; authenticatedAt: string }): string {
  return `${session.user.id}:${session.authenticatedAt}`
}
